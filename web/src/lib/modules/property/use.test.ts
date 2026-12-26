import { expect, it } from 'vitest';
import { workingText, type UseSegment, type YearUse } from './use';

const segment = (days: number, claim_bp: number): UseSegment => ({ from: '2026-07-01', to: '2026-07-01', days, state: 'shared', owner_bp: 10000 - claim_bp, claim_bp });
const use = (segments: UseSegment[]): YearUse => ({
	fy: 2027, from: '2026-07-01', to: '2027-06-30', days: segments.reduce((n, s) => n + s.days, 0), claim_bp: 0, estimate: false, segments
});

it('says how many days were claimable at each share, lowest first', () => {
	expect(workingText(use([segment(181, 10000), segment(184, 5000)]))).toBe('184 days at 50%, 181 days at 100%');
});

it('adds up separate stretches at the same share', () => {
	expect(workingText(use([segment(10, 5000), segment(354, 10000), segment(1, 5000)]))).toBe('11 days at 50%, 354 days at 100%');
});

it('counts a single day in the singular', () => {
	expect(workingText(use([segment(1, 7450), segment(364, 10000)]))).toBe('1 day at 74.5%, 364 days at 100%');
});

it('says when the property was not owned yet', () => {
	expect(workingText(use([]))).toBe('Not owned during this year');
});
