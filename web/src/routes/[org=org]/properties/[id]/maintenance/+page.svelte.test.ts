import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { setPage } from '../../../../../lib/test/app.svelte';
import { mockApi } from '../../../../../lib/test/mock-api';
import { session } from '../../../../../lib/session.svelte';
import { propertyHeader } from '../../../../../lib/modules/property/header.svelte';
import Page from './+page.svelte';

const ticket = (over: Record<string, unknown> = {}) => ({
	id: 7, ref: 'R-0042', property_id: 1, property_address: '12 Banksia St', lease_id: 4, title: 'Kitchen tap leaking',
	description: 'Water under sink', category: 'plumbing', urgency: 'urgent', status: 'new', supplier: null,
	access_notes: '', raised_by_name: 'Tina', file_count: 2, cancel_reason: '', created_at: '2026-11-19T01:00:00Z',
	viewed_at: null, completed_at: null, cancelled_at: null, work_type: 'repair', strata_scheme: null,
	open_task_count: 0, next_due_on: null, overdue: false, ...over
});

function signIn(perms: string[]) {
	session.setMe({ user: { id: 1, email: 'o@example.com', name: 'Owner' }, orgs: [{ slug: 'acme', name: 'Acme', role: 'owner', perms }] });
	session.setOrg('acme');
}

beforeEach(() => {
	setPage({ params: { org: 'acme', id: '1' }, url: new URL('http://localhost/acme/properties/1/maintenance') });
	signIn(['property_read', 'property_write']);
});

describe('property maintenance tab', () => {
	it('lists open tickets with ref, urgency and status', async () => {
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=open': [ticket()] });
		render(Page);
		const link = await screen.findByRole('link', { name: /Kitchen tap leaking/ });
		expect(link.getAttribute('href')).toBe('/acme/properties/1/maintenance/7');
		const row = link.closest('tr')!;
		expect(within(row).getByText('R-0042')).toBeTruthy();
		expect(within(row).getByText('Urgent')).toBeTruthy();
		expect(within(row).getByText('New')).toBeTruthy();
	});

	it('switches to all tickets through the URL', async () => {
		setPage({ params: { org: 'acme', id: '1' }, url: new URL('http://localhost/acme/properties/1/maintenance?status=all') });
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=all': [ticket({ status: 'completed' })] });
		render(Page);
		expect(await screen.findByText('Completed')).toBeTruthy();
		expect(screen.getByRole('link', { name: 'Open' }).getAttribute('href')).toBe('/acme/properties/1/maintenance');
	});

	it('shows an empty state', async () => {
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=open': [] });
		render(Page);
		expect(await screen.findByText('No open work')).toBeTruthy();
	});

	it('offers New work only to writers', async () => {
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=open': [] });
		render(Page);
		await screen.findByText('No open work');
		await fireEvent.click(screen.getByRole('button', { name: 'New work' }));
		expect(screen.getByRole('dialog', { name: 'New work' })).toBeTruthy();
	});

	it('hides New work from readers', async () => {
		signIn(['property_read']);
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=open': [] });
		render(Page);
		await screen.findByText('No open work');
		expect(screen.queryByRole('button', { name: 'New work' })).toBeNull();
	});

	it('shows type, strata and the next overdue task, and filters by type', async () => {
		setPage({ params: { org: 'acme', id: '1' }, url: new URL('http://localhost/acme/properties/1/maintenance?type=insurance') });
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=open': [
			ticket(),
			ticket({ id: 8, ref: 'W-0043', title: 'Insurance Remediation', work_type: 'insurance', status: 'open', strata_scheme: { id: 3, name: 'Harbour View' }, open_task_count: 1, next_due_on: '2026-11-01', overdue: true })
		] });
		render(Page);
		const row = (await screen.findByRole('link', { name: 'Insurance Remediation' })).closest('tr')!;
		expect(within(row).getByText('Insurance · Strata')).toBeTruthy();
		expect(within(row).getByText('Overdue')).toBeTruthy();
		expect(screen.queryByRole('link', { name: /Kitchen tap/ })).toBeNull();
		expect(screen.getByRole('link', { name: 'All' }).getAttribute('href')).toBe('/acme/properties/1/maintenance?status=all&type=insurance');
	});

	it('offers strata sharing only for non-repairs on a strata property', async () => {
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=open': [] });
		propertyHeader.key = 'acme/1';
		propertyHeader.strata = true;
		render(Page);
		await screen.findByText('No open work');
		await fireEvent.click(screen.getByRole('button', { name: 'New work' }));
		expect(screen.queryByLabelText('Share with strata residents')).toBeNull();
		await fireEvent.change(screen.getByLabelText('Work type'), { target: { value: 'insurance' } });
		expect(screen.getByLabelText('Share with strata residents')).toBeTruthy();
		expect(screen.queryByLabelText('Category')).toBeNull();
		propertyHeader.strata = false;
		await waitFor(() => expect(screen.queryByLabelText('Share with strata residents')).toBeNull());
	});

	it('shows the open visit and entry state in the list', async () => {
		const open_visit = { id: 3, supplier: { id: 4, name: 'Fitzroy Plumbing' }, starts_at: '2026-11-24T09:00:00+10:00', ends_at: '2026-11-24T11:00:00+10:00', status: 'confirmed', tenant_confirmed_at: null, change_note: '', entry_state: 'permitted', entry_granted_at: null, entry_withdrawn_at: null };
		mockApi({ 'GET /api/v1/orgs/acme/properties/1/maintenance?status=open': [ticket({ status: 'scheduled', open_visit })] });
		render(Page);
		expect(await screen.findByText('Tue 24 Nov, 9am – 11am')).toBeTruthy();
		expect(screen.getByText('Entry permitted')).toBeTruthy();
	});
});
