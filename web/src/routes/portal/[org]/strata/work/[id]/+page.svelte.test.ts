import { beforeEach, describe, expect, it } from 'vitest';
import { render, screen, within } from '@testing-library/svelte';
import { setPage } from '../../../../../../lib/test/app.svelte';
import { apiError, mockApi } from '../../../../../../lib/test/mock-api';
import Page from './+page.svelte';

const url = 'GET /api/v1/portal/acme/strata/work/8';
const work = {
	id: 8, work_type: 'insurance', title: 'Insurance Remediation', status: 'in_progress', open_task_count: 1, next_due_on: '2026-11-01', overdue: true,
	description: 'Water ingress claim', notes: [{ id: 1, body: 'Broker engaged', created_at: '2026-11-19T02:00:00Z' }],
	tasks: [
		{ id: 5, title: 'Chase quotes', details: 'Three of them', due_on: '2026-11-01', status: 'todo', overdue: true, notes: [{ id: 2, body: 'One quote received', created_at: '2026-11-20T02:00:00Z' }] },
		{ id: 6, title: 'Lodge claim', details: '', due_on: null, status: 'done', overdue: false, notes: [] }
	]
};
beforeEach(() => setPage({ params: { org: 'acme', id: '8' }, url: new URL('http://localhost/portal/acme/strata/work/8') }));

describe('strata member work item', () => {
	it('shows tasks with their notes, and nothing to change', async () => {
		mockApi({ [url]: work });
		render(Page);
		expect(await screen.findByRole('heading', { name: 'Insurance Remediation' })).toBeTruthy();
		expect(screen.getByText('Water ingress claim')).toBeTruthy();
		expect(within(screen.getByRole('list', { name: 'Notes on Chase quotes' })).getByText('One quote received')).toBeTruthy();
		expect(within(screen.getByRole('list', { name: 'Notes' })).getByText('Broker engaged')).toBeTruthy();
		expect(screen.queryByRole('list', { name: 'Notes on Lodge claim' })).toBeNull();
		expect(screen.queryAllByRole('button')).toHaveLength(0);
		expect(screen.queryAllByRole('textbox')).toHaveLength(0);
	});

	it('says when there are no tasks', async () => {
		mockApi({ [url]: { ...work, tasks: [], notes: [] } });
		render(Page);
		expect(await screen.findByText('No tasks yet')).toBeTruthy();
		expect(screen.queryByRole('heading', { name: 'Notes' })).toBeNull();
	});

	it('shows a failed load', async () => {
		mockApi({ [url]: apiError(404, 'not found') });
		render(Page);
		expect(await screen.findByText('not found')).toBeTruthy();
	});
});
