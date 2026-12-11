import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { setPage } from '../../../../../../lib/test/app.svelte';
import { apiMock, mockApi } from '../../../../../../lib/test/mock-api';
import { signIn } from '../../../../../../lib/test/session';
import type { ForecastResponse, ForecastYear } from '../../../../../../lib/modules/property/strata/sinkingFund';
import Page from './+page.svelte';

const scheme = { id: 3, name: 'Garden Terrace', cts_number: '54321', is_chairperson: false, is_secretary: false,
	is_treasurer: true, properties: [{ id: 1, name: 'Unit 4' }] };
const assets = [
	{ id: 11, location: 'Roof', work_type: 'Repair', description: 'Roof tiles', life_years: 25, next_due_fy: 2027,
		replacement_cost: 1000000, cost_updated_on: '2026-01-29', notes: '', overdue: false }
];
const base = '/api/v1/orgs/acme/strata-schemes/3';

function years(closings: number[]): ForecastYear[] {
	return closings.map((closing, i) => ({
		n: i + 1, fy: 2025 + i, label: `FY${2025 + i}–${String(26 + i).padStart(2, '0')}`, opening: 100000,
		levy: i === 0 ? 310000 : 500000 + i, expenditure: i === 2 ? 1071225 : 0, recorded_works: 0, interest: 0, tax: 0, closing,
		levy_overridden: i === 0, below_floor: closing < 0, in_window: i < 10
	}));
}

const settings = { fy_start_month: 7, opening_balance: 3029000, opening_as_at: '2025-09-30', inflation_bp: 350,
	interest_bp: 200, tax_bp: 3000, horizon_years: 12, floor: 0, levy_method: 'smooth' as const,
	overrides: [{ fy: 2025, amount: 310000 }] };

function response(closings: number[], over: Partial<ForecastResponse['forecast']> = {}): ForecastResponse {
	const ys = years(closings);
	const window = ys.filter((y) => y.in_window && y.below_floor).map((y) => y.fy);
	const later = ys.filter((y) => !y.in_window && y.below_floor).map((y) => y.fy);
	return {
		settings,
		forecast: {
			years: ys,
			items: [{ asset_id: 11, overdue: false, expenditure: ys.map((y) => y.expenditure), accrual: null }],
			compliance: { pass: window.length === 0, first_failing_fy: window[0] ?? 0, window_failures: window, later_failures: later },
			smooth_base: 500000,
			...over
		},
		assets
	};
}

const passing = response(Array(12).fill(100000));

function route(forecast: ForecastResponse, extra = {}) {
	mockApi({
		'GET /api/v1/orgs/acme/properties/1': { id: 1, strata_scheme: scheme },
		[`GET ${base}/forecast`]: forecast,
		...extra
	});
}

beforeEach(() => {
	setPage({ params: { org: 'acme', id: '1' }, url: '/acme/properties/1/strata/forecast' });
	signIn();
	route(passing);
});

describe('sinking fund forecast', () => {
	it('prompts writers to set up a forecast without settings', async () => {
		route({ settings: null, forecast: null, assets: [] });
		render(Page);
		expect(await screen.findByText('Set the opening balance and assumptions to build the forecast.')).toBeTruthy();
		expect(screen.getByRole('button', { name: 'Set up forecast' })).toBeTruthy();
	});

	it('does not offer set-up to read-only users', async () => {
		signIn({ role: 'bookkeeper', perms: ['property_read'] });
		route({ settings: null, forecast: null, assets: [] });
		render(Page);
		await screen.findByText('Set the opening balance and assumptions to build the forecast.');
		expect(screen.queryByRole('button', { name: 'Set up forecast' })).toBeNull();
	});

	it('reports a passing forecast with the disclaimer', async () => {
		render(Page);
		const panel = await screen.findByRole('region', { name: 'Compliance' });
		expect(within(panel).getByText('Meets the 10-year funding test')).toBeTruthy();
		expect(within(panel).getByText('The fund stays at or above $0.00 every year from FY2025–26 to FY2034–35.')).toBeTruthy();
		expect(within(panel).getByText('Cash-adequacy check: assumes the register is complete and costs are current. Not legal advice.')).toBeTruthy();
	});

	it('names the first failing year and each failing year', async () => {
		route(response([100000, -5000, 100000, -200, ...Array(8).fill(100000)]));
		render(Page);
		const panel = await screen.findByRole('region', { name: 'Compliance' });
		expect(within(panel).getByText('Does not meet the 10-year funding test')).toBeTruthy();
		expect(within(panel).getByText('The balance first falls below $0.00 in FY2026–27.')).toBeTruthy();
		const list = within(panel).getByRole('list', { name: 'Years below the minimum balance' });
		expect(within(list).getAllByRole('listitem').map((li) => li.textContent?.trim())).toEqual([
			'FY2026–27: -$50.00', 'FY2028–29: -$2.00'
		]);
	});

	it('warns about failures after the window without failing', async () => {
		route(response([...Array(11).fill(100000), -100]));
		render(Page);
		const panel = await screen.findByRole('region', { name: 'Compliance' });
		expect(within(panel).getByText('Meets the 10-year funding test')).toBeTruthy();
		expect(within(panel).getByText('After the 10-year window the balance falls below the minimum in FY2036–37.')).toBeTruthy();
	});

	it('shows the suggested levy and marks adopted levies', async () => {
		render(Page);
		const summary = await screen.findByRole('region', { name: 'Forecast summary' });
		expect(within(summary).getByText('Suggested year-1 levy')).toBeTruthy();
		expect(within(summary).getByText('$5,000.00')).toBeTruthy();
		const table = screen.getByRole('table', { name: 'Cash flow summary' });
		const first = within(table).getAllByRole('row')[1];
		expect(within(first).getByText('$3,100.00')).toBeTruthy();
		expect(within(first).getByText('adopted')).toBeTruthy();
		expect(screen.getByRole('table', { name: 'Expenditure forecast' })).toBeTruthy();
		expect(screen.getByRole('link', { name: 'Print report' }).getAttribute('href')).toBe('/acme/properties/1/strata/forecast/print');
	});

	it('names the assets from the forecast and shows recorded works', async () => {
		const r = response(Array(12).fill(100000));
		r.forecast!.years[0].recorded_works = 800000;
		r.forecast!.years[0].expenditure = 800000;
		route(r);
		render(Page);
		const table = await screen.findByRole('table', { name: 'Expenditure forecast' });
		expect(within(table).getByRole('rowheader', { name: 'Roof tiles' })).toBeTruthy();
		const recorded = within(table).getByRole('row', { name: /Works recorded since the opening balance/ });
		expect(within(recorded).getByText('$8,000.00')).toBeTruthy();
		expect(apiMock).not.toHaveBeenCalledWith('GET', `${base}/assets`);
	});

	it('saves assumptions as basis points and cents', async () => {
		route(passing, { [`PUT ${base}/forecast`]: passing });
		render(Page);
		await fireEvent.click(await screen.findByRole('button', { name: 'Edit assumptions' }));
		await fireEvent.input(screen.getByLabelText('Building cost inflation (%)'), { target: { value: '4.25' } });
		await fireEvent.input(screen.getByLabelText('Minimum balance ($)'), { target: { value: '5,000' } });
		await fireEvent.click(screen.getByLabelText('Per-item accrual'));
		await fireEvent.click(screen.getByRole('button', { name: 'Save settings' }));
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalledWith('PUT', `${base}/forecast`, {
			...settings, inflation_bp: 425, floor: 500000, levy_method: 'accrual'
		}));
	});

	it('saves adopted levies, leaving blanks to the method', async () => {
		route(passing, { [`PUT ${base}/forecast`]: passing });
		render(Page);
		await fireEvent.click(await screen.findByRole('button', { name: 'Adopted levies' }));
		await fireEvent.input(screen.getByLabelText('FY2025–26 levy ($)'), { target: { value: '' } });
		await fireEvent.input(screen.getByLabelText('FY2026–27 levy ($)'), { target: { value: '7,720' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save levies' }));
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalledWith('PUT', `${base}/forecast`, {
			...settings, overrides: [{ fy: 2026, amount: 772000 }]
		}));
	});

	it('has no editing for read-only users', async () => {
		signIn({ role: 'bookkeeper', perms: ['property_read'] });
		render(Page);
		await screen.findByRole('region', { name: 'Compliance' });
		expect(screen.queryByRole('button', { name: 'Edit assumptions' })).toBeNull();
		expect(screen.queryByRole('button', { name: 'Adopted levies' })).toBeNull();
	});
});
