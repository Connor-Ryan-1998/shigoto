import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { setPage } from '../../../../lib/test/app.svelte';
import { apiError, mockApi } from '../../../../lib/test/mock-api';
import Page from './+page.svelte';

const base = '/api/v1/portal/acme/strata';
const summary = {
	name: 'Harbour View CTS',
	cts_number: '12345',
	compliance: {
		today: '2026-12-12', next_agm: { date: '2027-03-14', source: 'estimated' }, lapsed_agm_date: null,
		reports: [{ doc_type: 'pool_safety_certificate', document_id: 2, title: 'Pool cert', document_date: '2026-02-01', valid_until: '2027-02-01', status: 'before_agm' }]
	}
};
const docs = [
	{ id: 2, doc_type: 'pool_safety_certificate', title: 'Pool cert', document_date: '2026-02-01', valid_until: '2027-02-01', page_count: 3 },
	{ id: 1, doc_type: 'levy_notice', title: 'Levy Q3', document_date: '2025-07-01', valid_until: null, page_count: 1 }
];

beforeEach(() => setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/strata') }));

describe('strata member summary', () => {
	it('shows the scheme, compliance and documents linking to the portal files', async () => {
		mockApi({ [`GET ${base}`]: summary, [`GET ${base}/documents`]: docs });
		render(Page);
		expect(await screen.findByRole('heading', { name: 'Harbour View CTS' })).toBeTruthy();
		expect(screen.getByText('CTS 12345')).toBeTruthy();
		expect(screen.getByText('(estimated from last AGM minutes)')).toBeTruthy();
		const compliance = screen.getByRole('table', { name: 'Strata compliance reports' });
		expect(within(compliance).getByRole('link', { name: 'Pool safety certificate' }).getAttribute('href')).toBe(`${base}/documents/2/file`);
		expect(within(compliance).getByText('Before AGM')).toBeTruthy();
		const table = screen.getByRole('table', { name: 'Strata documents' });
		const levy = within(table).getByRole('link', { name: 'Levy Q3' });
		expect(levy.getAttribute('href')).toBe(`${base}/documents/1/file`);
		expect(levy.hasAttribute('data-sveltekit-reload')).toBe(true);
		expect(within(table).getByText('Levy notice')).toBeTruthy();
	});

	it('offers no editing or assistant actions', async () => {
		mockApi({ [`GET ${base}`]: summary, [`GET ${base}/documents`]: docs });
		render(Page);
		await screen.findByRole('heading', { name: 'Harbour View CTS' });
		expect(screen.queryByRole('button', { name: /upload|reindex|delete|edit|ask/i })).toBeNull();
	});

	it('shows empty states', async () => {
		mockApi({ [`GET ${base}`]: { ...summary, compliance: { ...summary.compliance, next_agm: null, reports: [] } }, [`GET ${base}/documents`]: [] });
		render(Page);
		expect(await screen.findByText('No compliance reports yet')).toBeTruthy();
		expect(screen.getByText('No documents yet')).toBeTruthy();
		expect(screen.getByText('Next AGM not set')).toBeTruthy();
	});

	it('says plainly when the set AGM date has passed', async () => {
		mockApi({ [`GET ${base}`]: { ...summary, compliance: { ...summary.compliance, next_agm: null, lapsed_agm_date: '2026-11-01' } }, [`GET ${base}/documents`]: docs });
		render(Page);
		expect(await screen.findByText(/The last set AGM date .* has passed\./)).toBeTruthy();
		expect(screen.queryByText(/set the next one/)).toBeNull();
	});

	it('retries a failed load', async () => {
		let fail = true;
		mockApi({ [`GET ${base}`]: () => (fail ? apiError(500, 'Down') : summary), [`GET ${base}/documents`]: docs });
		render(Page);
		expect(await screen.findByText('Down')).toBeTruthy();
		fail = false;
		await fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
		expect(await screen.findByRole('heading', { name: 'Harbour View CTS' })).toBeTruthy();
	});
});
