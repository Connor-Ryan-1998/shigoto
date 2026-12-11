import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { setPage } from '../../../../../../lib/test/app.svelte';
import { apiMock, deferred, mockApi } from '../../../../../../lib/test/mock-api';
import { signIn } from '../../../../../../lib/test/session';
import Page from './+page.svelte';

const scheme = { id: 3, name: 'Garden Terrace', cts_number: '54321', is_chairperson: false, is_secretary: false,
	is_treasurer: true, properties: [{ id: 1, name: 'Unit 4' }] };
const assets = [
	{ id: 11, location: 'Roof', work_type: 'Repair', description: 'Roof tiles', life_years: 25, next_due_fy: 2033,
		replacement_cost: 2326700, cost_updated_on: '2026-01-29', notes: 're-point', overdue: false },
	{ id: 12, location: 'Security', work_type: 'Replace / repair', description: 'Intercom system', life_years: 15,
		next_due_fy: 2024, replacement_cost: 280000, cost_updated_on: '2026-01-29', notes: '', overdue: true }
];
const forecast = { settings: { fy_start_month: 7 }, forecast: null };
const base = '/api/v1/orgs/acme/strata-schemes/3';

beforeEach(() => {
	setPage({ params: { org: 'acme', id: '1' }, url: '/acme/properties/1/strata/assets' });
	signIn();
	mockApi({
		'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: scheme },
		[`GET ${base}/assets`]: assets,
		[`GET ${base}/forecast`]: forecast
	});
});

describe('strata asset register', () => {
	it('lists the register with totals and overdue items', async () => {
		render(Page);
		const table = await screen.findByRole('table', { name: 'Garden Terrace asset register' });
		const rows = within(table).getAllByRole('row');
		expect(within(rows[1]).getAllByRole('cell')[3].textContent).toContain('Roof tiles');
		expect(within(rows[1]).getByText('FY2033–34')).toBeTruthy();
		expect(within(rows[1]).getByText('$23,267.00')).toBeTruthy();
		expect(within(rows[2]).getByText('Overdue')).toBeTruthy();
		expect(within(table).getByText('$26,067.00')).toBeTruthy();
		expect(screen.getByRole('link', { name: 'Back to strata' }).getAttribute('href')).toBe('/acme/properties/1/strata');
	});

	it('explains when the organisation is not treasurer', async () => {
		mockApi({ 'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: { ...scheme, is_treasurer: false } } });
		render(Page);
		expect(await screen.findByText('The asset register is only available where the organisation is treasurer.')).toBeTruthy();
		expect(apiMock).not.toHaveBeenCalledWith('GET', `${base}/assets`);
	});

	it('has no editing for read-only users', async () => {
		signIn({ role: 'bookkeeper', perms: ['property_read'] });
		render(Page);
		await screen.findByRole('table', { name: 'Garden Terrace asset register' });
		expect(screen.queryByRole('button', { name: 'Add asset' })).toBeNull();
		expect(screen.queryByRole('button', { name: /^Edit/ })).toBeNull();
		expect(screen.queryByRole('button', { name: /^Record works/ })).toBeNull();
		expect(screen.queryByRole('button', { name: /^Delete/ })).toBeNull();
	});

	it('deletes an asset after confirmation, reloads and stays usable', async () => {
		let deleted = false;
		mockApi({
			'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: scheme },
			[`GET ${base}/assets`]: () => (deleted ? [assets[0]] : assets),
			[`GET ${base}/forecast`]: forecast,
			[`DELETE ${base}/assets/12`]: () => { deleted = true; return null; }
		});
		const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
		render(Page);
		await fireEvent.click(await screen.findByRole('button', { name: 'Delete Intercom system' }));
		expect(confirm).toHaveBeenCalledWith('Delete Intercom system and its works history?');
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalledWith('DELETE', `${base}/assets/12`));
		await vi.waitFor(() => expect(screen.queryByText('Intercom system', { selector: 'td' })).toBeNull());
		await vi.waitFor(() => expect((screen.getByRole('button', { name: 'Edit Roof tiles' }) as HTMLButtonElement).disabled).toBe(false));
		expect((screen.getByRole('button', { name: 'Add asset' }) as HTMLButtonElement).disabled).toBe(false);
	});

	it('keeps the asset when deletion is refused', async () => {
		vi.spyOn(window, 'confirm').mockReturnValue(false);
		render(Page);
		await fireEvent.click(await screen.findByRole('button', { name: 'Delete Intercom system' }));
		expect(apiMock).not.toHaveBeenCalledWith('DELETE', expect.anything());
	});

	it('saves a new asset in cents with the scheme FY', async () => {
		mockApi({
			'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: scheme },
			[`GET ${base}/assets`]: assets,
			[`GET ${base}/forecast`]: forecast,
			[`POST ${base}/assets`]: { ...assets[0], id: 13 }
		});
		render(Page);
		await fireEvent.click(await screen.findByRole('button', { name: 'Add asset' }));
		await fireEvent.input(screen.getByLabelText('Location'), { target: { value: 'Roof' } });
		await fireEvent.input(screen.getByLabelText('Work type'), { target: { value: 'Replace' } });
		await fireEvent.input(screen.getByLabelText('Description'), { target: { value: 'Gutters' } });
		await fireEvent.input(screen.getByLabelText('Life (years)'), { target: { value: '25' } });
		await fireEvent.change(screen.getByLabelText('Next due'), { target: { value: '2033' } });
		await fireEvent.input(screen.getByLabelText('Replacement cost ($)'), { target: { value: '5,268' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save asset' }));
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalledWith('POST', `${base}/assets`, {
			location: 'Roof', work_type: 'Replace', description: 'Gutters', life_years: 25, next_due_fy: 2033,
			replacement_cost: 526800, notes: ''
		}));
	});

	it('ignores a register that arrives after switching property', async () => {
		const slow = deferred<typeof assets>();
		mockApi({
			'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: scheme },
			'GET /api/v1/orgs/acme/properties/2': { id: 2, strata_scheme: { ...scheme, id: 4, name: 'Other CTS' } },
			[`GET ${base}/assets`]: slow.promise,
			[`GET ${base}/forecast`]: forecast,
			'GET /api/v1/orgs/acme/strata-schemes/4/assets': [],
			'GET /api/v1/orgs/acme/strata-schemes/4/forecast': forecast
		});
		render(Page);
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalledWith('GET', `${base}/assets`));
		setPage({ params: { org: 'acme', id: '2' }, url: '/acme/properties/2/strata/assets' });
		expect(await screen.findByText('No assets in the register yet.')).toBeTruthy();
		slow.resolve(assets);
		await Promise.resolve();
		expect(screen.queryByText('Roof tiles')).toBeNull();
	});
});
