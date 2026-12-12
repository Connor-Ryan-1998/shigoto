import { beforeEach, describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import { setPage } from '../../../../../lib/test/app.svelte';
import { mockApi } from '../../../../../lib/test/mock-api';
import Page from './+page.svelte';

const base = '/api/v1/portal/acme/strata';
const asset = { id: 1, location: 'General', work_type: 'Repair', description: 'Roof tiles', life_years: 25, next_due_fy: 2033, replacement_cost: 2326700, cost_updated_on: '2025-09-30', notes: '', overdue: false };
const settings = { fy_start_month: 1, opening_balance: 0, opening_as_at: '2025-09-30', inflation_bp: 350, interest_bp: 200, tax_bp: 3000, horizon_years: 15, floor: 0, levy_method: 'smooth', overrides: [] };

beforeEach(() => setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/strata/assets') }));

describe('strata member asset register', () => {
	it('shows the register read-only with FY labels from the forecast settings', async () => {
		mockApi({ [`GET ${base}`]: { name: 'Harbour View CTS', cts_number: '', compliance: { reports: [] } }, [`GET ${base}/assets`]: [asset], [`GET ${base}/forecast`]: { settings, forecast: null, assets: [] } });
		render(Page);
		expect(await screen.findByText('Roof tiles')).toBeTruthy();
		expect(screen.getByText('FY2033')).toBeTruthy();
		expect(screen.getByText('Harbour View CTS')).toBeTruthy();
		expect(screen.queryByRole('button')).toBeNull();
		expect(screen.queryByText('Actions')).toBeNull();
	});

	it('falls back to a July year without settings', async () => {
		mockApi({ [`GET ${base}`]: { name: 'S', cts_number: '', compliance: { reports: [] } }, [`GET ${base}/assets`]: [asset], [`GET ${base}/forecast`]: { settings: null, forecast: null, assets: [] } });
		render(Page);
		expect(await screen.findByText('FY2033–34')).toBeTruthy();
	});

	it('says when the register is empty', async () => {
		mockApi({ [`GET ${base}`]: { name: 'S', cts_number: '', compliance: { reports: [] } }, [`GET ${base}/assets`]: [], [`GET ${base}/forecast`]: { settings: null, forecast: null, assets: [] } });
		render(Page);
		expect(await screen.findByText('No assets in the register yet.')).toBeTruthy();
	});
});
