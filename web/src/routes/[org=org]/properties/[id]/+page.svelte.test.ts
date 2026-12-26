import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { setPage } from '../../../../lib/test/app.svelte';
import { apiError, apiMock, deferred, mockApi } from '../../../../lib/test/mock-api';
import { signIn } from '../../../../lib/test/session';
import { propertyHeader } from '../../../../lib/modules/property/header.svelte';
import Page from './+page.svelte';

const base = '/api/v1/orgs/acme/properties/1';
const cottage = {
	id: 1, name: 'Cottage', address: '1 Main St, Brisbane QLD', kind: 'house', residential: true,
	contract_date: '2020-02-01', settlement_date: '2020-03-15', purchase_price: 65000000, stamp_duty: null,
	purchase_legal_costs: null, year_built: 1995, lot_plan: '', land_area_m2: 607.5, council_account_ref: '',
	water_account_ref: '', notes: '',
	current_tenancy: { lease_id: 7, rent: 55000, frequency: 'weekly', primary_tenant_id: 3, primary_tenant_name: 'Tina' }
};
const use = {
	fy: 2027, from: '2026-07-01', to: '2027-06-30', days: 365, claim_bp: 10000, estimate: true,
	segments: [{ from: '2026-07-01', to: '2027-06-30', days: 365, state: 'rented', owner_bp: 0, claim_bp: 10000 }]
};
// The Use section loads its own data.
const useRoutes = { [`GET ${base}/owner-stays`]: [], [`GET ${base}/use?fy=2027`]: use, [`GET ${base}/use?fy=2026`]: use };
const policy = {
	id: 5, property_id: 1, insurer: 'Acme Mutual', type: 'landlord', policy_number: 'LL-1',
	start_date: '2025-12-01', renewal_date: '2026-12-01', sum_insured: 50000000, premium: 120000, excess: null,
	file_id: 9, file_name: 'policy.pdf'
};

beforeEach(() => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-11-14T10:00:00'));
	setPage({ params: { org: 'acme', id: '1' } });
	signIn();
	mockApi({ ...useRoutes, [`GET ${base}`]: cottage, [`GET ${base}/insurance`]: [policy] });
});

describe('property details page', () => {
	it('shows the current tenancy with a link to the lease', async () => {
		render(Page);
		const tenancy = await screen.findByRole('region', { name: 'Current tenancy' });
		expect(within(tenancy).getByText(/Tina/)).toBeTruthy();
		expect(within(tenancy).getByText(/\$550\.00 weekly/)).toBeTruthy();
		expect(within(tenancy).getByRole('link', { name: 'View lease' }).getAttribute('href')).toBe('/acme/leases/7');
	});

	it('says when there is no active lease', async () => {
		mockApi({ ...useRoutes, [`GET ${base}`]: { ...cottage, current_tenancy: null }, [`GET ${base}/insurance`]: [] });
		render(Page);
		expect(await screen.findByText('No active lease.')).toBeTruthy();
	});

	it('links the address to a map search', async () => {
		render(Page);
		const link = await screen.findByRole('link', { name: 'Open in Maps' });
		expect(link.getAttribute('href')).toBe('https://www.google.com/maps/search/?api=1&query=1%20Main%20St%2C%20Brisbane%20QLD');
		expect(link.getAttribute('rel')).toContain('noopener');
	});

	it('saves every detail field as a full replacement', async () => {
		mockApi({ ...useRoutes, [`GET ${base}`]: cottage, [`GET ${base}/insurance`]: [], [`PUT ${base}`]: cottage });
		render(Page);
		await fireEvent.input(await screen.findByLabelText('Stamp duty ($)'), { target: { value: '21000' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save details' }));
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalledWith('PUT', base, expect.objectContaining({
			name: 'Cottage', purchase_price: 65000000, stamp_duty: 2100000, purchase_legal_costs: null,
			year_built: 1995, land_area_m2: 607.5, contract_date: '2020-02-01'
		})));
		expect(await screen.findByText('Details saved.')).toBeTruthy();
	});

	it('flags the current policy renewing within 30 days', async () => {
		render(Page);
		expect(await screen.findByText('Renews in 17 days')).toBeTruthy();
		const policy = screen.getByRole('link', { name: 'policy.pdf' });
		expect(policy.getAttribute('href')).toBe(`${base}/files/9`);
		expect(policy.hasAttribute('data-sveltekit-reload')).toBe(true);
	});

	it('is read-only without write permission', async () => {
		signIn({ role: 'bookkeeper', perms: ['property_read', 'reports_read'] });
		render(Page);
		await screen.findByRole('region', { name: 'Current tenancy' });
		expect(screen.queryByRole('button', { name: 'Save details' })).toBeNull();
		expect(screen.queryByRole('button', { name: 'Add policy' })).toBeNull();
		expect(screen.getByLabelText('Name').matches(':disabled')).toBe(true);
	});

	it('flags the header when the property is linked to a strata scheme', async () => {
		const scheme = { id: 3, name: 'Harbour View CTS', cts_number: '', is_chairperson: true, is_secretary: false, is_treasurer: false, properties: [{ id: 1, name: 'Cottage' }] };
		mockApi({ ...useRoutes, [`GET ${base}`]: { ...cottage, strata_scheme: null }, [`GET ${base}/insurance`]: [],
			'GET /api/v1/orgs/acme/strata-schemes': [scheme], [`PUT ${base}/strata`]: { strata_scheme: scheme } });
		render(Page);
		const strata = await screen.findByRole('region', { name: 'Strata' });
		expect(propertyHeader.strata).toBe(false);
		await fireEvent.click(within(strata).getByLabelText('Part of a strata scheme'));
		await fireEvent.change(await within(strata).findByLabelText('Scheme', { exact: true }), { target: { value: '3' } });
		await fireEvent.click(within(strata).getByRole('button', { name: 'Save strata' }));
		await vi.waitFor(() => expect(propertyHeader.strata).toBe(true));
		expect(propertyHeader.key).toBe('acme/1');
	});

	it('keeps unsaved strata edits when the details are saved', async () => {
		const scheme = { id: 3, name: 'Harbour', cts_number: '', is_chairperson: false, is_secretary: false, is_treasurer: false, properties: [{ id: 1, name: 'Cottage' }] };
		const linked = { ...cottage, strata_scheme: scheme };
		mockApi({ ...useRoutes, [`GET ${base}`]: linked, [`GET ${base}/insurance`]: [], 'GET /api/v1/orgs/acme/strata-schemes': [scheme], [`PUT ${base}`]: linked });
		render(Page);
		const name = await screen.findByLabelText('Scheme name', { exact: true });
		await fireEvent.input(name, { target: { value: 'Edited' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save details' }));
		expect(await screen.findByText('Details saved.')).toBeTruthy();
		expect((screen.getByLabelText('Scheme name', { exact: true }) as HTMLInputElement).value).toBe('Edited');
	});

	it('keeps unsaved details when the use year changes', async () => {
		render(Page);
		await fireEvent.input(await screen.findByLabelText('Name'), { target: { value: 'Edited' } });
		await fireEvent.change(await screen.findByLabelText('Financial year'), { target: { value: '2026' } });
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalledWith('GET', `${base}/use?fy=2026`));
		expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('Edited');
		expect(window.confirm).not.toHaveBeenCalled();
	});

	it('refreshes the use section when the settlement date is saved', async () => {
		render(Page);
		expect(await screen.findByText('Claimable: 100%')).toBeTruthy();
		mockApi({ ...useRoutes, [`GET ${base}/use?fy=2027`]: { ...use, claim_bp: 6000 }, [`PUT ${base}`]: { ...cottage, settlement_date: '2027-01-01' } });
		await fireEvent.input(screen.getByLabelText('Settlement date'), { target: { value: '2027-01-01' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save details' }));
		expect(await screen.findByText('Claimable: 60%')).toBeTruthy();
	});

	it('still shows the details when the use section fails to load', async () => {
		mockApi({ ...useRoutes, [`GET ${base}/use?fy=2027`]: apiError(500, 'Server trouble'), [`GET ${base}`]: cottage, [`GET ${base}/insurance`]: [] });
		render(Page);
		expect(await screen.findByText('Server trouble')).toBeTruthy();
		expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('Cottage');
	});

	it('ignores a stale response after switching property', async () => {
		const slow = deferred();
		mockApi({ ...useRoutes, [`GET ${base}`]: slow.promise, [`GET ${base}/insurance`]: [],
			'GET /api/v1/orgs/acme/properties/2': { ...cottage, id: 2, name: 'Flat' }, 'GET /api/v1/orgs/acme/properties/2/insurance': [],
			'GET /api/v1/orgs/acme/properties/2/owner-stays': [], 'GET /api/v1/orgs/acme/properties/2/use?fy=2027': use });
		render(Page);
		setPage({ params: { org: 'acme', id: '2' } });
		expect(((await screen.findByLabelText('Name')) as HTMLInputElement).value).toBe('Flat');
		slow.resolve(cottage);
		await vi.waitFor(() => expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('Flat'));
	});
});
