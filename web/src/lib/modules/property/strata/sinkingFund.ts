// Strata sinking fund: types mirroring the API's asset register and
// forecast responses, plus FY display helpers. Every figure is computed by
// the server; nothing here does forecast maths.
//
// A scheme FY is identified by the calendar year it starts in (fy 2025 with
// a July start runs 2025-07-01 to 2026-06-30), unlike the Reports page's
// end-year ids. Labels match the rest of the app: "FY2025–26".

export type StrataAsset = {
	id: number;
	location: string;
	work_type: string;
	description: string;
	life_years: number;
	next_due_fy: number;
	replacement_cost: number;
	cost_updated_on: string;
	notes: string;
	overdue: boolean;
};

export type StrataAssetWork = { id: number; completed_on: string; actual_cost: number; note: string };

export type LevyMethod = 'smooth' | 'accrual';

export type ForecastSettings = {
	fy_start_month: number;
	opening_balance: number;
	opening_as_at: string;
	inflation_bp: number;
	interest_bp: number;
	tax_bp: number;
	horizon_years: number;
	floor: number;
	levy_method: LevyMethod;
	overrides: { fy: number; amount: number }[];
};

export type ForecastYear = {
	n: number;
	fy: number;
	label: string;
	opening: number;
	levy: number;
	expenditure: number;
	// recorded_works is the part of expenditure that is actual works
	// completed after the opening balance date.
	recorded_works: number;
	interest: number;
	tax: number;
	closing: number;
	levy_overridden: boolean;
	below_floor: boolean;
	in_window: boolean;
};

export type ForecastItem = { asset_id: number; overdue: boolean; expenditure: number[]; accrual: number[] | null };

export type Compliance = { pass: boolean; first_failing_fy: number; window_failures: number[]; later_failures: number[] };

export type ForecastResult = { years: ForecastYear[]; items: ForecastItem[]; compliance: Compliance; smooth_base: number };

// assets is the register the forecast was computed from (same snapshot).
export type ForecastResponse = { settings: ForecastSettings | null; forecast: ForecastResult | null; assets: StrataAsset[] };

export const DEFAULT_FY_START_MONTH = 7;

// fyLabel names scheme FY `fy` (start year) as the server does.
export function fyLabel(fy: number, month: number): string {
	return month === 1 ? `FY${fy}` : `FY${fy}–${String((fy + 1) % 100).padStart(2, '0')}`;
}

// yearOne is the start year of the scheme FY containing the ISO date `iso`.
export function yearOne(iso: string, month: number): number {
	const [y, m] = iso.split('-').map(Number);
	return m >= month ? y : y - 1;
}

export const LOCATIONS = ['Roof', 'External', 'Internal', 'Balconies, accessways, stairs, entries', 'Electrical', 'Security',
	'Siteworks', 'General Allowances', 'Miscellaneous'];
export const WORK_TYPES = ['Repair', 'Replace', 'Replace / repair', 'Repaint', 'Rejuvenate', 'Maintain / repair'];

export const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October',
	'November', 'December'];
