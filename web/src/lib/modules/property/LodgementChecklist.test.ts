import { expect, it, vi } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { apiMock, deferred, mockApi } from '../../test/mock-api';
import { ApiError } from '../../api';
import { signIn } from '../../test/session';
import LodgementChecklist from './LodgementChecklist.svelte';

const pass = (check: string, title: string, severity = 'warning') => ({ check, title, severity, status: 'pass', count: 0, items: [] });
function report(fy: number, overrides: Record<string, object> = {}) {
	const checks = [
		pass('unmatched_bank_lines', 'Bank lines not reconciled', 'blocker'),
		pass('unissued_rent_drafts', 'Rent periods never invoiced', 'blocker'),
		pass('rent_owing', 'Rent still owing'),
		pass('missing_receipts', 'Property expenses without a receipt'),
		pass('unmapped_categories', 'Categories with no Item 21 label (counted as Sundry)'),
		pass('no_rent_received', 'Leased properties with no rent received'),
		pass('capital_lines_review', 'Capital items to confirm (not deducted)'),
		pass('missing_depreciation', 'Depreciation not entered for the year'),
		pass('borrowing_costs_over_100', 'Borrowing costs over $100 (usually spread over 5 years)')
	].map((c) => ({ ...c, ...(overrides[c.check] ?? {}) }));
	return { fy, from: `${fy - 1}-07-01`, to: `${fy}-06-30`, checks };
}

it('summarises failing checks, links fixes, and marks unavailable checks', async () => {
	signIn();
	mockApi({
		'GET /api/v1/orgs/acme/rental-reports/checklist?fy=2027': report(2027, {
			unmatched_bank_lines: { status: 'fail', count: 3, link: '/reconciliation?status=unmatched&from=2026-07-01&to=2027-06-30', items: [{ id: 5, label: 'PLUMBER', date: '2026-08-01', amount: -12000 }] },
			unissued_rent_drafts: { status: 'fail', count: 1, items: [{ id: 9, label: 'Cottage', date: '2026-09-01', amount: 50000, property_id: 3, link: '/leases/4' }] },
			rent_owing: { status: 'fail', count: 1, link: '/invoices?status=open', items: [] },
			missing_receipts: { status: 'unavailable' }
		})
	});
	render(LodgementChecklist, { org: 'acme', fy: '2027' });

	expect(await screen.findByText('2 blockers, 1 warning to resolve')).toBeTruthy();
	const bank = screen.getByRole('row', { name: /Bank lines not reconciled/ });
	expect(within(bank).getByText('3')).toBeTruthy();
	expect(within(bank).getByRole('link', { name: 'Review 3' }).getAttribute('href')).toBe('/acme/reconciliation?status=unmatched&from=2026-07-01&to=2027-06-30');
	const drafts = screen.getByRole('row', { name: /Rent periods never invoiced/ });
	expect(within(drafts).getByRole('link', { name: 'Cottage 2026-09-01' }).getAttribute('href')).toBe('/acme/leases/4');
	const receipts = screen.getByRole('row', { name: /Property expenses without a receipt/ });
	expect(within(receipts).getByText('Not available (reconciliation off)')).toBeTruthy();
	expect(within(receipts).queryByRole('link')).toBeNull();
	expect(within(screen.getByRole('row', { name: /Rent still owing/ })).getByText('Warning')).toBeTruthy();
	expect(within(screen.getByRole('row', { name: /Depreciation not entered/ })).getByText('Done')).toBeTruthy();
});

it('says when everything is resolved', async () => {
	signIn();
	mockApi({ 'GET /api/v1/orgs/acme/rental-reports/checklist?fy=2027': report(2027) });
	render(LodgementChecklist, { org: 'acme', fy: '2027' });
	expect(await screen.findByText('Nothing left to resolve for FY2027.')).toBeTruthy();
});

it('shows only the latest year when responses arrive out of order', async () => {
	signIn();
	const slow = deferred();
	apiMock.mockImplementation((_m: string, p: string) =>
		p.endsWith('fy=2026') ? slow.promise : Promise.resolve(report(2027, { rent_owing: { status: 'fail', count: 2, items: [] } }))
	);
	const view = render(LodgementChecklist, { org: 'acme', fy: '2026' });
	await view.rerender({ org: 'acme', fy: '2027' });
	expect(await screen.findByText('0 blockers, 1 warning to resolve')).toBeTruthy();
	slow.resolve(report(2026));
	await Promise.resolve();
	await vi.waitFor(() => expect(screen.getByText('0 blockers, 1 warning to resolve')).toBeTruthy());
	expect(screen.queryByText('Nothing left to resolve for FY2026.')).toBeNull();
});

it('reports a failed load and retries', async () => {
	signIn();
	let calls = 0;
	apiMock.mockImplementation(() => (++calls === 1 ? Promise.reject(new ApiError(500, 'Database unavailable')) : Promise.resolve(report(2027))));
	render(LodgementChecklist, { org: 'acme', fy: '2027' });
	expect(await screen.findByText('Database unavailable')).toBeTruthy();
	await fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
	expect(await screen.findByText('Nothing left to resolve for FY2027.')).toBeTruthy();
});

it('does not claim clearance when checks could not run', async () => {
	signIn();
	const off = { status: 'unavailable' };
	mockApi({ 'GET /api/v1/orgs/acme/rental-reports/checklist?fy=2027': report(2027, {
		unmatched_bank_lines: off, missing_receipts: off, unmapped_categories: off, capital_lines_review: off, borrowing_costs_over_100: off
	}) });
	render(LodgementChecklist, { org: 'acme', fy: '2027' });
	expect(await screen.findByText('The checks that ran found nothing for FY2027; 5 checks need reconciliation switched on.')).toBeTruthy();
	expect(screen.queryByText(/Nothing left to resolve/)).toBeNull();
});

it('lists every returned record and says how many more exist when there is no full list', async () => {
	signIn();
	const items = Array.from({ length: 20 }, (_, i) => ({ id: i + 1, label: `Capital ${i + 1}`, link: `/expenses/${i + 1}` }));
	mockApi({ 'GET /api/v1/orgs/acme/rental-reports/checklist?fy=2027': report(2027, { capital_lines_review: { status: 'fail', count: 25, items } }) });
	render(LodgementChecklist, { org: 'acme', fy: '2027' });
	const row = await screen.findByRole('row', { name: /Capital items to confirm/ });
	expect(within(row).getAllByRole('link')).toHaveLength(20);
	expect(within(row).getByText('and 5 more')).toBeTruthy();
});

it('explains how days with no lease or stay are claimed', async () => {
	signIn();
	const base = report(2027);
	const days = { check: 'unexplained_days', title: 'Days with no lease or owner stay', severity: 'warning', status: 'fail', count: 1,
		items: [{ id: 3, label: 'Unit: 12 days', date: '2026-07-01', property_id: 3, link: '/properties/3?fy=2027' }] };
	mockApi({ 'GET /api/v1/orgs/acme/rental-reports/checklist?fy=2027': { ...base, checks: [...base.checks, days] } });
	render(LodgementChecklist, { org: 'acme', fy: '2027' });
	const row = await screen.findByRole('row', { name: /Days with no lease/ });
	expect(row.textContent).toContain('claimed in full');
	expect(row.textContent).toContain('owner stay at 100%');
});
