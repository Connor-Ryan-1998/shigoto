import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { apiError, deferred, mockApi } from '../../../test/mock-api';
import { signIn } from '../../../test/session';
import ComplianceCard from './ComplianceCard.svelte';
import type { ComplianceReport, StrataCompliance, StrataScheme } from '../types';

const scheme: StrataScheme = {
	id: 3, name: 'Harbour View CTS', cts_number: '', is_chairperson: true, is_secretary: false, is_treasurer: false, properties: []
};
const path = '/api/v1/orgs/acme/strata-schemes/3/compliance';
const report = (over: Partial<ComplianceReport>): ComplianceReport => ({
	doc_type: 'pool_safety_certificate', document_id: 2, title: 'Pool cert 2026', document_date: '2026-02-01',
	valid_until: '2027-02-01', status: 'before_agm', ...over
});
const summary = (over: Partial<StrataCompliance> = {}): StrataCompliance => ({
	today: '2026-12-12', next_agm: { date: '2027-03-14', source: 'set' }, lapsed_agm_date: null,
	reports: [
		report({ doc_type: 'insurance_valuation', document_id: 1, title: 'Valuation 2021', document_date: '2021-06-02', valid_until: '2026-06-02', status: 'expired' }),
		report({}),
		report({ doc_type: 'fire_safety_statement', document_id: 3, title: 'Occupier statement', valid_until: '2027-01-20' }),
		report({ doc_type: 'sinking_fund_forecast', document_id: 4, title: '10-year forecast', document_date: '2024-08-10', valid_until: '2029-08-10', status: 'current' })
	],
	...over
});

function mount(canWrite = true, refresh = 0) {
	return render(ComplianceCard, { props: { org: 'acme', scheme, canWrite, refresh } });
}
const rows = () => screen.getAllByRole('row').slice(1);

beforeEach(() => signIn());

describe('strata compliance card', () => {
	it('lists reports in API order with status and counts', async () => {
		mockApi({ [`GET ${path}`]: summary() });
		mount();
		expect(await screen.findByText('Valuation 2021')).toBeTruthy();
		const [first, second] = rows();
		expect(within(first).getByText('Expired')).toBeTruthy();
		expect(within(second).getByText('Before AGM')).toBeTruthy();
		expect(within(rows()[3]).getByText('Current')).toBeTruthy();
		const link = within(first).getByRole('link', { name: 'Insurance valuation' }) as HTMLAnchorElement;
		expect(link.getAttribute('href')).toBe('/api/v1/orgs/acme/strata-schemes/3/documents/1/file');
		expect(link.hasAttribute('data-sveltekit-reload')).toBe(true);
		expect(screen.getByText('1 expired')).toBeTruthy();
		expect(screen.getByText('2 before AGM')).toBeTruthy();
		expect(screen.getByText('1 current')).toBeTruthy();
		expect(screen.getByText('Next AGM')).toBeTruthy();
		expect(screen.getByText('14 Mar 2027')).toBeTruthy();
	});

	it('notes an estimated AGM', async () => {
		mockApi({ [`GET ${path}`]: summary({ next_agm: { date: '2027-03-14', source: 'estimated' } }) });
		mount();
		expect(await screen.findByText('(estimated from last AGM minutes)')).toBeTruthy();
	});

	it('says when no AGM is set', async () => {
		mockApi({ [`GET ${path}`]: summary({ next_agm: null }) });
		mount();
		expect(await screen.findByText('Next AGM not set')).toBeTruthy();
	});

	it('says when the set AGM has passed', async () => {
		mockApi({ [`GET ${path}`]: summary({ next_agm: null, lapsed_agm_date: '2026-11-30' }) });
		mount();
		const note = await screen.findByText(/has passed — set the next one\./);
		expect(note.textContent).toBe('Last set AGM 30 Nov 2026 has passed — set the next one.');
	});

	it('shows an empty state', async () => {
		mockApi({ [`GET ${path}`]: summary({ reports: [] }) });
		mount();
		expect(await screen.findByText('No compliance reports yet')).toBeTruthy();
		expect(screen.getByText('Upload an insurance valuation, pool safety certificate, fire safety or other report from the Documents card.')).toBeTruthy();
	});

	it('hides Edit without property_write', async () => {
		mockApi({ [`GET ${path}`]: summary() });
		mount(false);
		await screen.findByText('Valuation 2021');
		expect(screen.queryByRole('button', { name: 'Edit next AGM date' })).toBeNull();
	});

	it('offers Edit to writers', async () => {
		mockApi({ [`GET ${path}`]: summary() });
		mount();
		expect(await screen.findByRole('button', { name: 'Edit next AGM date' })).toBeTruthy();
	});

	it('keeps rows and offers retry when a background refresh fails', async () => {
		let calls = 0;
		mockApi({ [`GET ${path}`]: () => (++calls === 2 ? apiError(500, 'Unavailable') : summary()) });
		const { rerender } = mount();
		await screen.findByText('Valuation 2021');
		await rerender({ org: 'acme', scheme, canWrite: true, refresh: 1 });
		expect((await screen.findByRole('alert')).textContent).toContain('Unavailable');
		expect(screen.getByText('Valuation 2021')).toBeTruthy();
		await fireEvent.click(screen.getByRole('button', { name: 'Retry compliance' }));
		await waitFor(() => expect(screen.queryByRole('alert')).toBeNull());
		expect(calls).toBe(3);
	});

	it('shows fresh data after an AGM save that raced a refresh', async () => {
		const put = deferred<StrataCompliance>();
		let gets = 0;
		mockApi({
			[`GET ${path}`]: () => (++gets === 1 ? summary() : summary({ reports: [report({ title: 'Fresh pool' })] })),
			['PUT /api/v1/orgs/acme/strata-schemes/3/next-agm']: put.promise
		});
		const { rerender } = mount();
		await fireEvent.click(await screen.findByRole('button', { name: 'Edit next AGM date' }));
		await fireEvent.input(screen.getByLabelText('Next AGM'), { target: { value: '2027-04-01' } });
		await fireEvent.submit(screen.getByLabelText('Next AGM').closest('form')!);
		// Only refresh changes, as on the strata page when documents change.
		await rerender({ refresh: 1 });
		await screen.findByText('Fresh pool');
		put.resolve(summary({ reports: [report({ title: 'Snapshot pool' })] }));
		await waitFor(() => expect(gets).toBe(3));
		expect(await screen.findByText('Fresh pool')).toBeTruthy();
		expect(screen.queryByText('Snapshot pool')).toBeNull();
	});

	it('reloads on refresh and ignores the stale response', async () => {
		const slow = deferred<StrataCompliance>();
		let calls = 0;
		mockApi({ [`GET ${path}`]: () => (++calls === 1 ? slow.promise : summary({ reports: [report({ title: 'Fresh pool' })] })) });
		const { rerender } = mount();
		await rerender({ org: 'acme', scheme, canWrite: true, refresh: 1 });
		expect(await screen.findByText('Fresh pool')).toBeTruthy();
		slow.resolve(summary({ reports: [report({ title: 'Stale pool' })] }));
		await new Promise((r) => setTimeout(r, 0));
		expect(screen.queryByText('Stale pool')).toBeNull();
	});
});
