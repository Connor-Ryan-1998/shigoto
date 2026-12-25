import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/svelte';
import { setPage } from '../../../../../lib/test/app.svelte';
import { apiError, mockApi } from '../../../../../lib/test/mock-api';
import Page from './+page.svelte';

const url = 'GET /api/v1/portal/acme/strata/work';
beforeEach(() => setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/strata/work') }));

describe('strata member work list', () => {
	it('lists work with its status and next due date, read-only', async () => {
		mockApi({ [url]: [{ id: 8, work_type: 'insurance', title: 'Insurance Remediation', status: 'open', open_task_count: 2, next_due_on: '2026-11-01', overdue: true }] });
		render(Page);
		expect((await screen.findByRole('link', { name: 'Insurance Remediation' })).getAttribute('href')).toBe('/portal/acme/strata/work/8');
		expect(screen.getByText('Overdue')).toBeTruthy();
		expect(screen.queryAllByRole('button')).toHaveLength(0);
	});

	it('shows an empty state and retries a failed load', async () => {
		let fail = true;
		mockApi({ [url]: () => (fail ? apiError(500, 'Down') : []) });
		render(Page);
		expect(await screen.findByText('Down')).toBeTruthy();
		fail = false;
		await fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
		expect(await screen.findByText('No work to show yet')).toBeTruthy();
	});
});
