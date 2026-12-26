// How a property was used through a financial year and the owner's stays in
// it (internal/property/routes_owner_stays.go).
import { percent } from '../../format';

export type UseState = 'rented' | 'shared' | 'owner' | 'vacant';

export type UseSegment = { from: string; to: string; days: number; state: UseState; owner_bp: number; claim_bp: number };

// claim_bp is rounded for display; the server splits costs exactly.
export type YearUse = {
	fy: number;
	from: string;
	to: string;
	days: number;
	claim_bp: number;
	estimate: boolean;
	segments: UseSegment[];
};

export type OwnerStay = {
	id: number;
	property_id: number;
	start_date: string;
	end_date: string | null;
	use_bp: number;
	notes: string;
};

export const dayCount = (n: number) => `${n} day${n === 1 ? '' : 's'}`;

// workingText explains claim_bp: how many days counted at each share,
// lowest share first.
export function workingText(use: YearUse): string {
	const days = new Map<number, number>();
	for (const s of use.segments) days.set(s.claim_bp, (days.get(s.claim_bp) ?? 0) + s.days);
	if (days.size === 0) return 'Not owned during this year';
	return [...days].sort(([a], [b]) => a - b).map(([bp, n]) => `${dayCount(n)} at ${percent(bp)}`).join(', ');
}

// segmentText names how a stretch of days was used.
export function segmentText(s: UseSegment): string {
	switch (s.state) {
		case 'rented': return 'Leased';
		case 'shared': return `Leased, you used ${percent(s.owner_bp)}`;
		case 'owner': return `You lived here and used ${percent(s.owner_bp)}, no lease`;
		case 'vacant': return 'No lease or stay recorded';
	}
}
