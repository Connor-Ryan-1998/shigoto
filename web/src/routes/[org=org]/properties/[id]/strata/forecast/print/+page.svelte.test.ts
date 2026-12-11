import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { setPage } from '../../../../../../../lib/test/app.svelte';
import { mockApi } from '../../../../../../../lib/test/mock-api';
import { signIn } from '../../../../../../../lib/test/session';
import type { ForecastResponse } from '../../../../../../../lib/modules/property/strata/sinkingFund';
import Page from './+page.svelte';

const scheme = { id: 3, name: 'Garden Terrace', cts_number: '54321', is_chairperson: false, is_secretary: false,
	is_treasurer: true, properties: [{ id: 1, name: 'Unit 4' }] };
const assets = [
	{ id: 11, location: 'Roof', work_type: 'Repair', description: 'Roof tiles', life_years: 25, next_due_fy: 2027,
		replacement_cost: 1000000, cost_updated_on: '2026-01-29', notes: '', overdue: false },
	{ id: 12, location: 'Electrical', work_type: 'Replace / repair', description: 'Switchboard', life_years: 30, next_due_fy: 2054,
		replacement_cost: 1192000, cost_updated_on: '2026-01-29', notes: '', overdue: false }
];
const years = Array.from({ length: 15 }, (_, i) => ({
	n: i + 1, fy: 2025 + i, label: `FY${2025 + i}–${String(26 + i).padStart(2, '0')}`, opening: 100000, levy: 500000,
	expenditure: i === 2 ? 1108718 : 0, recorded_works: 0, interest: 0, tax: 0, closing: 100000, levy_overridden: false,
	below_floor: false, in_window: i < 10
}));
const forecast: ForecastResponse = {
	settings: { fy_start_month: 7, opening_balance: 3029000, opening_as_at: '2025-09-30', inflation_bp: 350, interest_bp: 200,
		tax_bp: 3000, horizon_years: 15, floor: 0, levy_method: 'smooth', overrides: [] },
	forecast: {
		years,
		items: [
			{ asset_id: 11, overdue: false, expenditure: years.map((y) => y.expenditure), accrual: null },
			{ asset_id: 12, overdue: false, expenditure: years.map(() => 0), accrual: null }
		],
		compliance: { pass: true, first_failing_fy: 0, window_failures: [], later_failures: [] },
		smooth_base: 500000
	},
	assets
};
const base = '/api/v1/orgs/acme/strata-schemes/3';

beforeEach(() => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-12-11T10:00:00'));
	setPage({ params: { org: 'acme', id: '1' }, url: '/acme/properties/1/strata/forecast/print' });
	signIn();
	mockApi({
		'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: scheme },
		[`GET ${base}/forecast`]: forecast
	});
});

describe('sinking fund forecast report', () => {
	it('lays out the report sections in order', async () => {
		render(Page);
		expect(await screen.findByRole('heading', { name: 'Garden Terrace sinking fund forecast' })).toBeTruthy();
		const sections = screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent?.trim());
		expect(sections).toEqual(['Basis of report', 'Compliance', 'Cash flow summary', 'Capital asset summary',
			'Expenditure forecast', 'Levy forecast', 'Cash flow chart', 'Assumptions and limitations']);
	});

	it('states the basis of the report', async () => {
		render(Page);
		const basis = await screen.findByRole('table', { name: 'Basis of report' });
		const value = (label: string) => within(basis).getByRole('row', { name: new RegExp(`^${label}`) }).querySelector('td')?.textContent?.trim();
		expect(value('Scheme')).toBe('Garden Terrace');
		expect(value('CTS')).toBe('54321');
		expect(value('Prepared')).toBe('11 Dec 2026');
		expect(value('Opening balance')).toBe('$30,290.00 as at 30 Sept 2025');
		expect(value('Building cost inflation')).toBe('3.5%');
		expect(value('Interest on deposits')).toBe('2%');
		expect(value('Tax on interest')).toBe('30%');
		expect(value('GST')).toBe('Included');
		expect(value('Levy method')).toBe('Smooth, inflation-linked');
		expect(value('Forecast period')).toBe('FY2025–26 to FY2039–40 (15 years)');
	});

	it('lists every register item in the asset summary with a total', async () => {
		render(Page);
		const table = await screen.findByRole('table', { name: 'Capital asset summary' });
		expect(within(table).getByText('Switchboard')).toBeTruthy();
		expect(within(table).getByText('FY2054–55')).toBeTruthy();
		expect(within(table).getByText('$21,920.00')).toBeTruthy();
	});

	it('splits the year schedules into printable bands of ten years', async () => {
		render(Page);
		await screen.findByRole('table', { name: 'Capital asset summary' });
		for (const name of ['Expenditure forecast, FY2025–26 to FY2034–35', 'Expenditure forecast, FY2035–36 to FY2039–40',
			'Levy forecast, FY2025–26 to FY2034–35', 'Levy forecast, FY2035–36 to FY2039–40']) {
			expect(screen.getByRole('table', { name })).toBeTruthy();
		}
		const later = screen.getByRole('table', { name: 'Expenditure forecast, FY2035–36 to FY2039–40' });
		expect(within(later).getAllByRole('columnheader').map((h) => h.textContent?.trim()).slice(2)).toEqual([
			'FY2035–36', 'FY2036–37', 'FY2037–38', 'FY2038–39', 'FY2039–40']);
		expect(within(later).getByRole('rowheader', { name: 'Roof tiles' })).toBeTruthy();
	});

	it('states the assumptions', async () => {
		render(Page);
		const section = await screen.findByRole('region', { name: 'Assumptions and limitations' });
		for (const text of [
			'Year 1 is treated as a full financial year from the opening balance.',
			'Replacement costs are current as at each item’s cost date and include GST.',
			'Interest is earned on the average of the opening and closing balance each year, less tax.',
			'This is a cash-adequacy check, not building, financial or legal advice.'
		]) expect(within(section).getByText(text)).toBeTruthy();
	});

	it('prints from a button hidden in print', async () => {
		const print = vi.spyOn(window, 'print').mockImplementation(() => {});
		render(Page);
		const button = await screen.findByRole('button', { name: 'Print' });
		expect(button.closest('.print\\:hidden')).toBeTruthy();
		await fireEvent.click(button);
		expect(print).toHaveBeenCalled();
	});

	it('links back to set up a forecast that has no settings', async () => {
		mockApi({
			'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: scheme },
			[`GET ${base}/forecast`]: { settings: null, forecast: null, assets: [] }
		});
		render(Page);
		const link = await screen.findByRole('link', { name: 'Set up the forecast first' });
		expect(link.getAttribute('href')).toBe('/acme/properties/1/strata/forecast');
	});
});
