import { describe, expect, it, beforeEach } from 'vitest';
import { render, screen, fireEvent, within } from '@testing-library/svelte';
import { apiError, apiMock, deferred, mockApi } from '../../../../lib/test/mock-api';
import { page } from '../../../../lib/test/app.svelte';
import { flushSync } from 'svelte';
import { setPage } from '../../../../lib/test/app.svelte';
import { signIn } from '../../../../lib/test/session';

import Page from './+page.svelte';

const BASE = '/api/v1/orgs/acme/invoices/7';

function invoice(overrides: Record<string, unknown> = {}) {
	return {
		id: 7,
		contact_name: 'Jane Client',
		number: 3,
		number_label: 'INV-20261101-01',
		status: 'open',
		written_off: false,
		issue_date: '2026-11-01',
		due_date: '2026-11-15',
		subtotal: 10000,
		gst_total: 0,
		total: 10000,
		amount_paid: 0,
		outstanding: 10000,
		pay_options: [],
		lines: [{ id: 1, description: 'Consulting', quantity_milli: 1000, unit_amount: 10000, gst_code: 'N-T', gst_amount: 0, amount: 10000 }],
		payments: [],
		provider_url: '',
		...overrides
	};
}

function actions() {
	return within(screen.getByRole('region', { name: 'Invoice actions' }));
}

describe('invoice detail status actions', () => {
	beforeEach(() => {
		setPage({ params: { org: 'acme', id: '7' }, url: 'http://localhost/acme/invoices/7' });
		signIn({ perms: ['invoices_read', 'invoices_write', 'payments_write'] });
	});

	it('shows the reference of an imported invoice', async () => {
		mockApi({ [`GET ${BASE}`]: invoice({ external_ref: 'import:ACC-SINV-1' }) });
		render(Page);
		expect(await screen.findByText('Imported as ACC-SINV-1')).toBeTruthy();
	});

	it('shows no import reference on a normal invoice', async () => {
		mockApi({ [`GET ${BASE}`]: invoice({ external_ref: '' }) });
		render(Page);
		await screen.findByText('Jane Client');
		expect(screen.queryByText(/Imported as/)).toBeNull();
	});

	it('offers write-off, not reinstate, on an open invoice', async () => {
		mockApi({ [`GET ${BASE}`]: invoice() });
		render(Page);
		await screen.findByText('Jane Client');
		expect(actions().getByRole('button', { name: 'Mark uncollectible' })).toBeTruthy();
		expect(actions().queryByRole('button', { name: 'Reinstate' })).toBeNull();
	});

	it('offers reinstate, payment and void on an unpaid uncollectible invoice', async () => {
		mockApi({ [`GET ${BASE}`]: invoice({ status: 'uncollectible', written_off: true, outstanding: 0 }) });
		render(Page);
		await screen.findByText('Jane Client');
		expect(actions().getByRole('button', { name: 'Reinstate' })).toBeTruthy();
		expect(actions().getByRole('button', { name: 'Record payment' })).toBeTruthy();
		expect(actions().getByRole('button', { name: 'Void' })).toBeTruthy();
		expect(actions().queryByRole('button', { name: 'Mark uncollectible' })).toBeNull();
	});

	it('hides void on a part-paid uncollectible invoice', async () => {
		mockApi({ [`GET ${BASE}`]: invoice({ status: 'uncollectible', written_off: true, amount_paid: 4000, outstanding: 0 }) });
		render(Page);
		await screen.findByText('Jane Client');
		expect(actions().queryByRole('button', { name: 'Void' })).toBeNull();
	});

	it('posts the write-off reason and refetches', async () => {
		let loads = 0;
		mockApi({
			[`GET ${BASE}`]: () => {
				loads++;
				return loads === 1 ? invoice() : invoice({ status: 'uncollectible', written_off: true, outstanding: 0 });
			},
			[`POST ${BASE}/uncollectible`]: invoice({ status: 'uncollectible', written_off: true })
		});
		render(Page);
		await screen.findByText('Jane Client');
		await fireEvent.click(actions().getByRole('button', { name: 'Mark uncollectible' }));
		const dialog = screen.getByRole('dialog', { name: 'Mark uncollectible' });
		await fireEvent.input(within(dialog).getByLabelText('Reason'), { target: { value: 'Client insolvent' } });
		await fireEvent.click(within(dialog).getByRole('button', { name: 'Mark uncollectible' }));
		expect(apiMock).toHaveBeenCalledWith('POST', `${BASE}/uncollectible`, { reason: 'Client insolvent' });
		expect(await actions().findByRole('button', { name: 'Reinstate' })).toBeTruthy();
		expect(loads).toBe(2);
	});

	it('warns that the Stripe link stays active when reinstating a sent invoice', async () => {
		mockApi({ [`GET ${BASE}`]: invoice({ status: 'uncollectible', written_off: true, outstanding: 0, provider_url: 'https://pay.example/in_1' }) });
		render(Page);
		await screen.findByText('Jane Client');
		await fireEvent.click(actions().getByRole('button', { name: 'Reinstate' }));
		const dialog = screen.getByRole('dialog', { name: 'Reinstate invoice' });
		expect(within(dialog).getByText(/The Stripe payment link stays active/)).toBeTruthy();
	});

	it('seeds a payment on an uncollectible invoice with its unpaid balance', async () => {
		mockApi({ [`GET ${BASE}`]: invoice({ status: 'uncollectible', written_off: true, amount_paid: 4000, outstanding: 0 }) });
		render(Page);
		await screen.findByText('Jane Client');
		await fireEvent.click(actions().getByRole('button', { name: 'Record payment' }));
		expect((screen.getByLabelText('Amount ($)') as HTMLInputElement).value).toBe('60.00');
	});
});

describe('invoice detail PDF and email', () => {
	beforeEach(() => {
		setPage({ params: { org: 'acme', id: '7' }, url: 'http://localhost/acme/invoices/7' });
		signIn({ perms: ['invoices_read', 'invoices_write', 'payments_write'] });
	});

	it('links the PDF download', async () => {
		mockApi({ [`GET ${BASE}`]: invoice() });
		render(Page);
		const link = (await screen.findByRole('link', { name: 'Download PDF' })) as HTMLAnchorElement;
		expect(link.getAttribute('href')).toBe(`${BASE}/pdf`);
		expect(link.hasAttribute('download')).toBe(true);
	});

	it('offers Send email on an issued invoice only', async () => {
		mockApi({ [`GET ${BASE}`]: invoice() });
		const { unmount } = render(Page);
		await screen.findByText('Jane Client');
		expect(actions().getByRole('button', { name: 'Send email' })).toBeTruthy();
		unmount();

		for (const status of ['draft', 'void']) {
			mockApi({ [`GET ${BASE}`]: invoice({ status, number: status === 'draft' ? null : 3, number_label: status === 'draft' ? '' : 'INV-20261101-01' }) });
			const r = render(Page);
			await screen.findByText('Jane Client');
			expect(actions().queryByRole('button', { name: 'Send email' })).toBeNull();
			r.unmount();
		}
	});

	it('labels the Stripe retry as Resend to Stripe', async () => {
		mockApi({ [`GET ${BASE}`]: invoice({ pay_options: ['stripe'] }) });
		render(Page);
		await screen.findByText('Jane Client');
		expect(actions().getByRole('button', { name: 'Resend to Stripe' })).toBeTruthy();
		expect(actions().queryByRole('button', { name: 'Send' })).toBeNull();
	});

	it('shows when the invoice was last emailed', async () => {
		mockApi({
			[`GET ${BASE}`]: invoice({ last_emailed: { to: 'jo@client.test', sent_at: '2026-12-01T09:14:00Z', sent_by_name: 'Connor' } })
		});
		render(Page);
		expect(await screen.findByText(/Emailed .* to jo@client\.test by Connor/)).toBeTruthy();
	});

	it('opens the email dialog with the server defaults and sends', async () => {
		const defaults = { to: 'jo@client.test', subject: 'Acme: invoice INV-20261101-01 for $100.00', message: 'Hi Jo', attachment: 'INV-20261101-01.pdf', last_emailed: null };
		mockApi({
			[`GET ${BASE}`]: invoice(),
			[`GET ${BASE}/email`]: defaults,
			[`POST ${BASE}/email`]: invoice({ last_emailed: { to: 'jo@client.test', sent_at: '2026-12-01T09:14:00Z', sent_by_name: 'Connor' } })
		});
		render(Page);
		await screen.findByText('Jane Client');
		expect(screen.getByRole('heading', { name: 'Invoice INV-20261101-01' })).toBeTruthy();
		await fireEvent.click(actions().getByRole('button', { name: 'Send email' }));
		expect(((await screen.findByLabelText('To')) as HTMLInputElement).value).toBe('jo@client.test');
		expect(within(screen.getByRole('dialog')).getByText('Email invoice INV-20261101-01')).toBeTruthy();
		expect(screen.getByText('INV-20261101-01.pdf')).toBeTruthy();
		await fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Send email' }));
		expect(await screen.findByText('Invoice emailed')).toBeTruthy();
		expect(apiMock).toHaveBeenCalledWith('POST', `${BASE}/email`, { to: 'jo@client.test', subject: defaults.subject, message: 'Hi Jo' });
	});

	it('treats a send as done even when the refresh afterwards fails', async () => {
		let gets = 0;
		mockApi({
			[`GET ${BASE}`]: () => (gets++ === 0 ? invoice() : apiError(500, 'internal error')),
			[`GET ${BASE}/email`]: { to: 'jo@client.test', subject: 's', message: 'm', attachment: 'Invoice-3.pdf', last_emailed: null },
			[`POST ${BASE}/email`]: { id: 7 }
		});
		render(Page);
		await screen.findByText('Jane Client');
		await fireEvent.click(actions().getByRole('button', { name: 'Send email' }));
		await screen.findByLabelText('To');
		await fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Send email' }));
		expect(await screen.findByText('Invoice emailed')).toBeTruthy();
		expect(screen.queryByRole('dialog')).toBeNull();
		expect(apiMock.mock.calls.filter((c) => c[0] === 'POST')).toHaveLength(1);
	});

	it('never opens one invoice\'s email defaults on another invoice', async () => {
		const slow = deferred();
		mockApi({
			[`GET ${BASE}`]: invoice(),
			[`GET ${BASE}/email`]: slow.promise,
			['GET /api/v1/orgs/acme/invoices/8']: invoice({ id: 8, contact_name: 'Other Client' })
		});
		render(Page);
		await screen.findByText('Jane Client');
		await fireEvent.click(actions().getByRole('button', { name: 'Send email' }));
		page.params = { org: 'acme', id: '8' };
		flushSync();
		await screen.findByText('Other Client');
		slow.resolve({ to: 'jane@client.test', subject: 's', message: 'm', attachment: 'Invoice-3.pdf', last_emailed: null });
		await new Promise((r) => setTimeout(r, 20));
		flushSync();
		expect(screen.queryByDisplayValue('jane@client.test')).toBeNull();
	});

	it('hides Send email from users who can only read invoices', async () => {
		signIn({ role: 'bookkeeper', perms: ['invoices_read'] });
		mockApi({ [`GET ${BASE}`]: invoice() });
		render(Page);
		await screen.findByText('Jane Client');
		expect(actions().queryByRole('button', { name: 'Send email' })).toBeNull();
		expect(screen.getByRole('link', { name: 'Download PDF' })).toBeTruthy();
	});
});
