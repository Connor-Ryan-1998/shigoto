import { beforeEach, describe, expect, it } from 'vitest';
import { render, screen, within } from '@testing-library/svelte';
import { setPage } from '../../../../lib/test/app.svelte';
import { mockApi } from '../../../../lib/test/mock-api';
import { signIn } from '../../../../lib/test/session';
import { session } from '../../../../lib/session.svelte';
import Page from './+page.svelte';

const whole = {
	fy: 2027, from: '2026-07-01', to: '2027-06-30', days: 365, claim_bp: 10000, estimate: false,
	segments: [{ from: '2026-07-01', to: '2027-06-30', days: 365, state: 'rented', owner_bp: 0, claim_bp: 10000 }]
};
const summary = {
	property_id: 3, name: 'Cottage', gross_rent: 2600000, other_income: 0,
	deductions: { council_rates: 240000, sundry: 3000, capital_works: 750000 }, total_deductions: 993000, net: 1607000,
	totals: { council_rates: 240000, sundry: 3000, capital_works: 750000 }, private_total: 0, use: whole,
	warnings: ['Category "Travel" has no Item 21 label; counted as Sundry']
};

// Leased all year with the owner in half of it for 184 days; water is
// wholly private to prove a zero claim still shows.
const shared = {
	...summary, warnings: [], gross_rent: 2600000,
	totals: { interest: 2400000, agent_fees: 200000, water: 10000 },
	deductions: { interest: 1795068, agent_fees: 200000, water: 0 },
	total_deductions: 1995068, private_total: 614932, net: 604932,
	use: { ...whole, claim_bp: 7479, segments: [
		{ from: '2026-07-01', to: '2026-12-31', days: 184, state: 'shared', owner_bp: 5000, claim_bp: 5000 },
		{ from: '2027-01-01', to: '2027-06-30', days: 181, state: 'rented', owner_bp: 0, claim_bp: 10000 }
	] }
};
const cells = (row: HTMLElement) => within(row).getAllByRole('cell').map((c) => c.textContent?.trim());

beforeEach(() => {
	signIn();
	session.setModules(['property', 'reconciliation']);
});

describe('rental report view', () => {
	it('lays out the Item 21 schedule with warnings first', async () => {
		setPage({ params: { org: 'acme' }, url: '/acme/reports/rental?kind=item21&fy=2027&property_id=3' });
		mockApi({ 'GET /api/v1/orgs/acme/rental-reports/item21?fy=2027&property_id=3': { fy: 2027, properties: [summary] } });
		render(Page);
		expect(await screen.findByRole('heading', { name: 'Item 21 rental schedule FY2026–27' })).toBeTruthy();
		expect(screen.getByText('Category "Travel" has no Item 21 label; counted as Sundry')).toBeTruthy();
		const table = screen.getByRole('table', { name: 'Cottage' });
		const row = within(table).getByRole('row', { name: /Council rates/ });
		expect(within(row).getByText('$2,400.00')).toBeTruthy();
		expect(within(table).getByRole('row', { name: /Capital works deductions/ })).toBeTruthy();
		expect(within(table).getByRole('row', { name: /Net rent/ }).textContent).toContain('$16,070.00');
		expect(screen.getByRole('button', { name: 'Print' })).toBeTruthy();
		expect(screen.getByRole('link', { name: 'Download CSV' }).getAttribute('href')).toBe('/api/v1/orgs/acme/rental-reports/item21?fy=2027&property_id=3&format=csv');
		expect(screen.getByRole('link', { name: 'Pre-lodgement checklist' }).getAttribute('href')).toBe('/acme/reports?fy=2027#lodgement-checklist');
	});

	it('lists the accountant detail sections', async () => {
		setPage({ params: { org: 'acme' }, url: '/acme/reports/rental?kind=accountant&fy=2027' });
		mockApi({ 'GET /api/v1/orgs/acme/rental-reports/accountant?fy=2027': { fy: 2027, properties: [{
			...summary, warnings: [],
			income: [{ paid_on: '2026-07-03', invoice_id: 1, invoice_number: 42, invoice_label: 'INV-20260703-01', category: 'Rent', incl_gst: 50000, gst: 0, ex_gst: 50000 }],
			expenses: [{ expense_id: 5, line_id: 6, spent_on: '2026-08-01', supplier: 'BCC', description: 'Rates', category: 'Council rates', capital: false, item21_label: 'council_rates', incl_gst: 240000, gst: 0, ex_gst: 240000, receipt_file_id: null, receipt_name: '' }],
			capital: [{ expense_id: 7, line_id: 8, spent_on: '2026-08-10', supplier: '', description: 'Aircon', category: 'Equipment', capital: true, item21_label: null, incl_gst: 320000, gst: 29091, ex_gst: 290909, receipt_file_id: null, receipt_name: '' }],
			depreciation: [{ item_id: 1, name: 'Building', type: 'capital_works', amount: 750000 }]
		}] } });
		render(Page);
		expect(await screen.findByRole('heading', { name: 'Accountant report FY2026–27' })).toBeTruthy();
		expect(screen.getByRole('table', { name: 'Cottage income' }).textContent).toContain('Invoice INV-20260703-01');
		expect(screen.getByRole('table', { name: 'Cottage expenses' }).textContent).toContain('Rates');
		expect(screen.getByRole('table', { name: 'Cottage capital purchases' }).textContent).toContain('Aircon');
		expect(screen.getByRole('table', { name: 'Cottage depreciation' }).textContent).toContain('$7,500.00');
	});

	it('keeps the two-column table when nothing is private', async () => {
		setPage({ params: { org: 'acme' }, url: '/acme/reports/rental?kind=item21&fy=2027' });
		mockApi({ 'GET /api/v1/orgs/acme/rental-reports/item21?fy=2027': { fy: 2027, properties: [summary] } });
		render(Page);
		const table = await screen.findByRole('table', { name: 'Cottage' });
		expect(within(table).queryByRole('columnheader', { name: 'Private' })).toBeNull();
		expect(cells(within(table).getByRole('row', { name: /Council rates/ }))).toEqual(['$2,400.00']);
		expect(screen.getByText('Claimable: 100%')).toBeTruthy();
	});

	it('shows total, private and claimable when the owner used the property', async () => {
		setPage({ params: { org: 'acme' }, url: '/acme/reports/rental?kind=item21&fy=2027' });
		mockApi({ 'GET /api/v1/orgs/acme/rental-reports/item21?fy=2027': { fy: 2027, properties: [shared] } });
		render(Page);
		const table = await screen.findByRole('table', { name: 'Cottage' });
		for (const name of ['Total', 'Private', 'Claimable']) expect(within(table).getByRole('columnheader', { name })).toBeTruthy();
		const row = (name: RegExp) => cells(within(table).getByRole('row', { name })).slice(0, 3);
		expect(row(/Interest on loans/)).toEqual(['$24,000.00', '$6,049.32', '$17,950.68']);
		expect(row(/agent fees/)).toEqual(['$2,000.00', '$0.00', '$2,000.00']);
		expect(row(/Water charges/)).toEqual(['$100.00', '$100.00', '$0.00']);
		expect(row(/Total deductions/)).toEqual(['$26,100.00', '$6,149.32', '$19,950.68']);
		expect(row(/Net rent/)).toEqual(['', '', '$6,049.32']);
		expect(row(/Gross rent/)).toEqual(['$26,000.00', '', '']);
		expect(within(table).getByText('75% claimable')).toBeTruthy();
		// The property is named first, then the working, then its figures.
		const working = screen.getByText('184 days at 50%, 181 days at 100%');
		const heading = screen.getByRole('heading', { name: 'Cottage' });
		expect(heading.compareDocumentPosition(working) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
		expect(working.compareDocumentPosition(table) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
	});

	it('adds claimable amounts to the accountant lines only when some cost is private', async () => {
		const detail = {
			income: [],
			expenses: [{ expense_id: 5, line_id: 6, spent_on: '2026-08-01', supplier: '', description: 'Interest', category: 'Loan interest', item21_label: 'interest', incl_gst: 2400000, gst: 0, ex_gst: 2400000, claimable: 1795068, receipt_name: '' }],
			capital: [{ expense_id: 7, line_id: 8, spent_on: '2026-08-10', supplier: '', description: 'Aircon', category: 'Equipment', item21_label: null, incl_gst: 320000, gst: 0, ex_gst: 320000, receipt_name: '' }],
			depreciation: [{ item_id: 1, name: 'Building', type: 'capital_works', amount: 750000, claimable: 560959 }]
		};
		setPage({ params: { org: 'acme' }, url: '/acme/reports/rental?kind=accountant&fy=2027' });
		mockApi({ 'GET /api/v1/orgs/acme/rental-reports/accountant?fy=2027': { fy: 2027, properties: [
			{ ...shared, ...detail }, { ...summary, ...detail, warnings: [], property_id: 4, name: 'Whole' }
		] } });
		render(Page);
		expect((await screen.findByRole('table', { name: 'Cottage expenses' })).textContent).toContain('$17,950.68');
		expect(screen.getByRole('table', { name: 'Cottage depreciation' }).textContent).toContain('$5,609.59');
		expect(within(screen.getByRole('table', { name: 'Cottage capital purchases' })).queryByRole('columnheader', { name: 'Claimable' })).toBeNull();
		for (const name of ['Whole expenses', 'Whole depreciation']) {
			expect(within(screen.getByRole('table', { name })).queryByRole('columnheader', { name: 'Claimable' })).toBeNull();
		}
	});
});
