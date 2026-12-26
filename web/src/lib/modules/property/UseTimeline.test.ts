import { describe, expect, it } from 'vitest';
import { render, screen, within } from '@testing-library/svelte';
import type { YearUse } from './use';
import UseTimeline from './UseTimeline.svelte';

const use: YearUse = {
	fy: 2027, from: '2026-07-01', to: '2027-06-30', days: 365, claim_bp: 7479, estimate: false,
	segments: [
		{ from: '2026-07-01', to: '2026-12-31', days: 184, state: 'shared', owner_bp: 5000, claim_bp: 5000 },
		{ from: '2027-01-01', to: '2027-06-30', days: 181, state: 'rented', owner_bp: 0, claim_bp: 10000 }
	]
};

describe('use timeline', () => {
	it('states the claimable share and the working', () => {
		render(UseTimeline, { use });
		expect(screen.getByText('Claimable: 74.79%')).toBeTruthy();
		expect(screen.getByText('184 days at 50%, 181 days at 100%')).toBeTruthy();
		expect(screen.queryByText('Estimate')).toBeNull();
	});

	it('draws lease and owner rows sized by days, labelling the owner share', () => {
		const { container } = render(UseTimeline, { use });
		const widths = (row: string) => [...container.querySelectorAll<HTMLElement>(`[data-row="${row}"] > span`)].map((el) => el.style.flexGrow);
		expect(widths('lease')).toEqual(['184', '181']);
		expect(widths('owner')).toEqual(['184', '181']);
		const blocks = [...container.querySelectorAll('[data-row="owner"] > span')].map((el) => el.textContent?.trim());
		expect(blocks).toEqual(['50%', '']);
	});

	it('lists the same periods in a table', () => {
		render(UseTimeline, { use });
		const table = screen.getByRole('table', { name: 'Use through FY2026–27' });
		const shared = within(table).getByRole('row', { name: /1 July? 2026/ });
		expect(shared.textContent).toContain('31 Dec 2026');
		expect(shared.textContent).toContain('Leased, you used 50%');
		expect(within(shared).getByText('50%')).toBeTruthy();
		expect(within(table).getByRole('row', { name: /30 June? 2027/ }).textContent).toContain('100%');
	});

	it('names owner-only and unexplained periods', () => {
		render(UseTimeline, { use: { ...use, segments: [
			{ ...use.segments[0], state: 'owner', claim_bp: 0 }, { ...use.segments[1], state: 'vacant' }
		] } });
		expect(screen.getByText('You lived here and used 50%, no lease')).toBeTruthy();
		expect(screen.getByText('No lease or stay recorded')).toBeTruthy();
	});

	it('marks an unfinished year as an estimate', () => {
		render(UseTimeline, { use: { ...use, estimate: true } });
		expect(screen.getByText('Estimate')).toBeTruthy();
	});

	it('shows only a sentence before the property was owned', () => {
		render(UseTimeline, { use: { ...use, days: 0, claim_bp: 10000, segments: [] } });
		expect(screen.getByText('Not owned during this year')).toBeTruthy();
		expect(screen.queryByRole('table')).toBeNull();
	});
});
