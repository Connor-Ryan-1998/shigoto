import { test, expect } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { signIn, startStack, type Stack } from './stack';

// Strata work end to end: staff add an insurance item to a strata lot,
// give it a task and two notes and share one; a resident signs in and
// reads the item, its task and the shared note, but never the other note
// or which property holds it.

const ownerEmail = 'owner-work@example.com';
const password = 'e2e-password';
const mailpitBase = 'http://127.0.0.1:8025';
const runID = randomUUID().slice(0, 8);
const residentEmail = `work-resident-${runID}@example.com`;

let stack: Stack;
let base = '';

async function waitForMagicLink(to: string): Promise<string> {
	const deadline = Date.now() + 15_000;
	while (Date.now() < deadline) {
		const list = (await (await fetch(`${mailpitBase}/api/v1/messages`)).json()) as { messages: { ID: string; To: { Address: string }[] }[] };
		const msg = list.messages.find((m) => m.To.some((t) => t.Address === to));
		if (msg) {
			const full = (await (await fetch(`${mailpitBase}/api/v1/message/${msg.ID}`)).json()) as { Text: string };
			const match = full.Text.match(/(https?:\/\/\S*\/auth\/magic\?token=\S+)/);
			if (match) return match[1];
		}
		await new Promise((r) => setTimeout(r, 300));
	}
	throw new Error(`no magic-link email arrived for ${to}`);
}

test.beforeAll(async () => {
	stack = await startStack({
		db: 'shigoto_e2e_work',
		owner: { email: ownerEmail, password },
		orgs: [{ slug: 'work', name: 'Work Pty Ltd' }],
		services: ['db', 'mailpit'],
		env: { SHIGOTO_SMTP_HOST: '127.0.0.1', SHIGOTO_SMTP_PORT: '1025', SHIGOTO_SMTP_FROM: 'noreply@shigoto.local', SHIGOTO_SMTP_TLS: 'none' }
	});
	base = stack.base;
});

test.afterAll(() => stack?.stop());

test('staff share strata work with a resident', async ({ page, browser }) => {
	const cookie = await stack.login(ownerEmail, password);
	const scheme = await stack.api<{ id: number }>(cookie, 'POST', '/api/v1/orgs/work/strata-schemes', { name: 'Harbour View CTS', cts_number: '', is_chairperson: false, is_secretary: true, is_treasurer: false });
	const property = await stack.api<{ id: number }>(cookie, 'POST', '/api/v1/orgs/work/properties', { name: 'SENTINEL lot', address: '4/10 Harbour St' });
	await stack.api(cookie, 'PUT', `/api/v1/orgs/work/properties/${property.id}/strata`, { strata_scheme_id: scheme.id });
	const contact = await stack.api<{ id: number }>(cookie, 'POST', '/api/v1/orgs/work/contacts', { kind: 'strata_member', name: 'Rae Resident', email: residentEmail, strata_scheme_id: scheme.id });
	await stack.api(cookie, 'POST', `/api/v1/orgs/work/contacts/${contact.id}/portal-invite`);

	const staffContext = await browser.newContext();
	const staff = await staffContext.newPage();
	await signIn(staff, base, ownerEmail, password, '/work');
	await staff.goto(`${base}/work/properties/${property.id}`);
	await staff.getByRole('navigation', { name: 'Property sections' }).getByRole('link', { name: 'Work' }).click();
	await staff.getByRole('button', { name: 'New work' }).click();
	const create = staff.getByRole('dialog', { name: 'New work' });
	await create.getByLabel('Work type').selectOption('insurance');
	await create.getByLabel('Title').fill('Insurance Remediation');
	await create.getByLabel('Description').fill('Water ingress claim.');
	await create.getByLabel('Share with strata residents').check();
	await create.getByRole('button', { name: 'Create' }).click();
	await expect(staff.getByText('Shared with residents of Harbour View CTS')).toBeVisible();

	await staff.getByRole('button', { name: 'Add task' }).click();
	const task = staff.getByRole('dialog', { name: 'Add task' });
	await task.getByLabel('Title').fill('Chase quotes');
	await task.getByLabel('Due date (optional)').fill('2020-01-31');
	await task.getByRole('button', { name: 'Save task' }).click();
	await expect(staff.getByText('Overdue')).toBeVisible();

	for (const body of ['One quote received', 'SENTINEL insurer is stalling']) {
		await staff.getByRole('button', { name: 'Add note to Chase quotes' }).click();
		await staff.getByLabel('Note', { exact: true }).fill(body);
		await staff.getByRole('button', { name: 'Save note' }).click();
		await expect(staff.getByText(body)).toBeVisible();
	}
	await staff.getByRole('listitem').filter({ hasText: 'One quote received' }).getByRole('button', { name: 'Share with residents' }).click();
	await expect(staff.getByRole('button', { name: 'Make staff-only' })).toBeVisible();

	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto(await waitForMagicLink(residentEmail));
	await expect(page).toHaveURL(new RegExp(`${base}/portal/work`));
	await page.getByRole('link', { name: 'Work', exact: true }).click();
	await page.getByRole('link', { name: 'Insurance Remediation' }).click();
	await expect(page.getByRole('heading', { name: 'Chase quotes' })).toBeVisible();
	await expect(page.getByText('One quote received')).toBeVisible();
	await expect(page.getByText(/SENTINEL/)).toHaveCount(0);
	await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	await staffContext.close();
});
