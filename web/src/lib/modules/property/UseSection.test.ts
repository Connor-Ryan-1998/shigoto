import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { goto } from '$app/navigation';
import { setPage } from '../../test/app.svelte';
import { apiError, apiMock, deferred, mockApi, pending } from '../../test/mock-api';
import type { OwnerStay, YearUse } from './use';
import UseSection from './UseSection.svelte';

const base = '/api/v1/orgs/acme/properties/1';
const stay: OwnerStay = { id: 8, property_id: 1, start_date: '2026-07-01', end_date: '2026-12-31', use_bp: 5000, notes: 'Two of four rooms' };
const yearUse = (fy: number, claim_bp: number): YearUse => ({
	fy, from: `${fy - 1}-07-01`, to: `${fy}-06-30`, days: 365, claim_bp, estimate: false,
	segments: [{ from: `${fy - 1}-07-01`, to: `${fy}-06-30`, days: 365, state: 'shared', owner_bp: 10000 - claim_bp, claim_bp }]
});
const props = { org: 'acme', propertyId: 1, canWrite: true, settlementDate: null };

beforeEach(() => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-11-14T10:00:00'));
	setPage({ params: { org: 'acme', id: '1' }, url: '/acme/properties/1' });
	mockApi({
		[`GET ${base}/owner-stays`]: [stay],
		[`GET ${base}/use?fy=2027`]: yearUse(2027, 7000),
		[`GET ${base}/use?fy=2026`]: yearUse(2026, 6000)
	});
});

describe('property use section', () => {
	it('shows this year and the recorded stays', async () => {
		render(UseSection, props);
		expect(await screen.findByText('Claimable: 70%')).toBeTruthy();
		const row = within(screen.getByRole('table', { name: 'Owner stays' })).getByRole('row', { name: /31 Dec 2026/ });
		expect(row.textContent).toContain('50%');
		expect(row.textContent).toContain('Two of four rooms');
	});

	it('says when a stay is ongoing and when there are none', async () => {
		mockApi({ [`GET ${base}/owner-stays`]: [{ ...stay, end_date: null }], [`GET ${base}/use?fy=2027`]: yearUse(2027, 7000) });
		const { unmount } = render(UseSection, props);
		expect(within(await screen.findByRole('table', { name: 'Owner stays' })).getByRole('row', { name: /ongoing/ })).toBeTruthy();
		unmount();
		mockApi({ [`GET ${base}/owner-stays`]: [], [`GET ${base}/use?fy=2027`]: yearUse(2027, 10000) });
		render(UseSection, props);
		expect(await screen.findByText(/No owner stays recorded/)).toBeTruthy();
	});

	it('starts on the year in the link, even an old one', async () => {
		setPage({ params: { org: 'acme', id: '1' }, url: '/acme/properties/1?fy=2015' });
		mockApi({ [`GET ${base}/owner-stays`]: [], [`GET ${base}/use?fy=2015`]: yearUse(2015, 8000) });
		render(UseSection, props);
		expect(await screen.findByText('Claimable: 80%')).toBeTruthy();
		expect((screen.getByLabelText('Financial year') as HTMLSelectElement).value).toBe('2015');
	});

	it('changes year without navigating', async () => {
		render(UseSection, props);
		await screen.findByText('Claimable: 70%');
		await fireEvent.change(screen.getByLabelText('Financial year'), { target: { value: '2026' } });
		expect(await screen.findByText('Claimable: 60%')).toBeTruthy();
		expect(goto).not.toHaveBeenCalled();
	});

	it('ignores a late response for the previous year', async () => {
		const slow = deferred();
		mockApi({ [`GET ${base}/owner-stays`]: [], [`GET ${base}/use?fy=2027`]: slow.promise, [`GET ${base}/use?fy=2026`]: yearUse(2026, 6000) });
		render(UseSection, props);
		await fireEvent.change(screen.getByLabelText('Financial year'), { target: { value: '2026' } });
		await screen.findByText('Claimable: 60%');
		slow.resolve(yearUse(2027, 7000));
		await new Promise((done) => setTimeout(done));
		expect(screen.getByText('Claimable: 60%')).toBeTruthy();
		expect(screen.queryByText('Claimable: 70%')).toBeNull();
	});

	it('refreshes the timeline and the list after a save', async () => {
		render(UseSection, props);
		await screen.findByText('Claimable: 70%');
		mockApi({
			[`PUT ${base}/owner-stays/8`]: { ...stay, use_bp: 2500 },
			[`GET ${base}/owner-stays`]: [{ ...stay, use_bp: 2500 }],
			[`GET ${base}/use?fy=2027`]: yearUse(2027, 9000)
		});
		await fireEvent.click(screen.getByRole('button', { name: /^Edit stay/ }));
		const share = screen.getByLabelText('Share of the home you used (%)') as HTMLInputElement;
		expect(share.value).toBe('50');
		await fireEvent.input(share, { target: { value: '25' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save stay' }));
		expect(await screen.findByText('Claimable: 90%')).toBeTruthy();
		expect(within(screen.getByRole('table', { name: 'Owner stays' })).getByText('25%')).toBeTruthy();
	});

	it('deletes a stay after confirmation', async () => {
		render(UseSection, props);
		await screen.findByText('Claimable: 70%');
		mockApi({ [`DELETE ${base}/owner-stays/8`]: undefined, [`GET ${base}/owner-stays`]: [], [`GET ${base}/use?fy=2027`]: yearUse(2027, 10000) });
		await fireEvent.click(screen.getByRole('button', { name: /^Edit stay/ }));
		await fireEvent.click(screen.getByRole('button', { name: 'Delete stay' }));
		expect(await screen.findByText(/No owner stays recorded/)).toBeTruthy();
		expect(window.confirm).toHaveBeenCalled();
	});

	it('rejects a share of zero before sending', async () => {
		render(UseSection, props);
		await screen.findByText('Claimable: 70%');
		await fireEvent.click(screen.getByRole('button', { name: 'Add stay' }));
		await fireEvent.input(screen.getByLabelText('Moved in'), { target: { value: '2027-01-01' } });
		await fireEvent.input(screen.getByLabelText('Share of the home you used (%)'), { target: { value: '0' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save stay' }));
		expect(screen.getByRole('alert').textContent).toContain('above 0');
		expect(apiMock.mock.calls.some(([method]) => method === 'POST')).toBe(false);
	});

	it('offers a retry when loading fails', async () => {
		mockApi({ [`GET ${base}/owner-stays`]: [], [`GET ${base}/use?fy=2027`]: apiError(500, 'Server trouble') });
		render(UseSection, props);
		expect(await screen.findByText('Server trouble')).toBeTruthy();
		mockApi({ [`GET ${base}/owner-stays`]: [], [`GET ${base}/use?fy=2027`]: yearUse(2027, 7000) });
		await fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
		expect(await screen.findByText('Claimable: 70%')).toBeTruthy();
	});

	it('refreshes when a new settlement date is saved, keeping the chosen year', async () => {
		const { rerender } = render(UseSection, props);
		await fireEvent.change(await screen.findByLabelText('Financial year'), { target: { value: '2026' } });
		await screen.findByText('Claimable: 60%');
		mockApi({ [`GET ${base}/owner-stays`]: [stay], [`GET ${base}/use?fy=2026`]: yearUse(2026, 9500) });
		await rerender({ ...props, settlementDate: '2026-01-01' });
		expect(await screen.findByText('Claimable: 95%')).toBeTruthy();
	});

	it('edits the saved values even while the refresh is still running', async () => {
		render(UseSection, props);
		await screen.findByText('Claimable: 70%');
		mockApi({
			[`PUT ${base}/owner-stays/8`]: { ...stay, use_bp: 2500 },
			[`GET ${base}/owner-stays`]: pending(), [`GET ${base}/use?fy=2027`]: pending()
		});
		await fireEvent.click(screen.getByRole('button', { name: /^Edit stay/ }));
		await fireEvent.input(screen.getByLabelText('Share of the home you used (%)'), { target: { value: '25' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save stay' }));
		await vi.waitFor(() => expect(screen.queryByRole('button', { name: 'Save stay' })).toBeNull());
		await fireEvent.click(screen.getByRole('button', { name: /^Edit stay/ }));
		expect((screen.getByLabelText('Share of the home you used (%)') as HTMLInputElement).value).toBe('25');
	});

	it('is read-only without write permission', async () => {
		render(UseSection, { ...props, canWrite: false });
		await screen.findByText('Claimable: 70%');
		expect(screen.queryByRole('button', { name: 'Add stay' })).toBeNull();
		expect(screen.queryByRole('button', { name: /^Edit stay/ })).toBeNull();
	});
});
