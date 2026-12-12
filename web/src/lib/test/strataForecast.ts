// A small, passing sinking fund forecast response for page tests.
import type { ForecastResponse, ForecastYear } from '../modules/property/strata/sinkingFund';

const years: ForecastYear[] = Array.from({ length: 12 }, (_, i) => ({
	n: i + 1, fy: 2025 + i, label: `FY${2025 + i}–${String(26 + i).padStart(2, '0')}`, opening: 100000,
	levy: 500000, expenditure: 0, recorded_works: 0, interest: 0, tax: 0, closing: 100000,
	levy_overridden: false, below_floor: false, in_window: i < 10
}));

export const forecastFixture: ForecastResponse = {
	settings: {
		fy_start_month: 7, opening_balance: 3029000, opening_as_at: '2025-09-30', inflation_bp: 350,
		interest_bp: 200, tax_bp: 3000, horizon_years: 12, floor: 0, levy_method: 'smooth', overrides: []
	},
	forecast: {
		years,
		items: [{ asset_id: 11, overdue: false, expenditure: years.map(() => 0), accrual: null }],
		compliance: { pass: true, first_failing_fy: 0, window_failures: [], later_failures: [] },
		smooth_base: 500000
	},
	assets: [
		{ id: 11, location: 'Roof', work_type: 'Repair', description: 'Roof tiles', life_years: 25, next_due_fy: 2027,
			replacement_cost: 1000000, cost_updated_on: '2026-01-29', notes: '', overdue: false }
	]
};
