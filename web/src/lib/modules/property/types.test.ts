import { describe, expect, it } from 'vitest';
import { addYears, STRATA_DOC_TYPES, STRATA_VALIDITY_YEARS } from './types';

describe('strata compliance validity', () => {
	it('mirrors the server default periods', () => {
		// Keep in step with validityYears in internal/property/strata_documents.go.
		expect(STRATA_VALIDITY_YEARS).toEqual({
			insurance_valuation: 5,
			pool_safety_certificate: 1,
			fire_safety_statement: 1,
			fire_evacuation_plan: 1,
			asbestos_register: 5,
			whs_audit: 2,
			lift_inspection: 1,
			sinking_fund_forecast: 5
		});
	});

	it('labels every compliance type', () => {
		const labels = Object.fromEntries(STRATA_DOC_TYPES.map((t) => [t.value, t.label]));
		expect(labels).toMatchObject({
			insurance_valuation: 'Insurance valuation',
			pool_safety_certificate: 'Pool safety certificate',
			fire_safety_statement: 'Fire safety occupier statement',
			fire_evacuation_plan: 'Fire evacuation plan',
			asbestos_register: 'Asbestos register',
			whs_audit: 'WHS / safety audit',
			lift_inspection: 'Lift registration / inspection'
		});
	});

	it('adds whole years to an ISO date', () => {
		expect(addYears('2026-02-01', 5)).toBe('2031-02-01');
		expect(addYears('2026-12-31', 1)).toBe('2027-12-31');
	});

	it('clamps 29 February to 28 February in a non-leap year', () => {
		expect(addYears('2024-02-29', 1)).toBe('2025-02-28');
		expect(addYears('2024-02-29', 4)).toBe('2028-02-29');
	});
});
