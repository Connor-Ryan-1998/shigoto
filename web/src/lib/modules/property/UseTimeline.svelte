<script lang="ts">
	// UseTimeline shows how a property was used through a financial year and
	// the claimable share that gives. The bars are decorative: the table
	// below them says the same, and owner days are striped as well as
	// coloured. It prints with the rental reports.
	import { date, percent } from '../../format';
	import StatusBadge from '../../components/StatusBadge.svelte';
	import { fyLabel } from './fy';
	import { segmentText, workingText, type YearUse } from './use';

	let { use }: { use: YearUse } = $props();

	const leased = (state: string) => state === 'rented' || state === 'shared';
	const owner = (state: string) => state === 'owner' || state === 'shared';
</script>

{#if use.days === 0}
	<p class="text-base-content/70">{workingText(use)}</p>
{:else}
	<div class="grid gap-3">
		<div class="grid grid-cols-[3rem_1fr] items-center gap-x-3 gap-y-1 text-sm" aria-hidden="true">
			<span>Lease</span>
			<div data-row="lease" class="flex h-6 overflow-hidden rounded-field bg-base-200">
				{#each use.segments as s (s.from)}
					<span class={['min-w-0', leased(s.state) && 'bar bg-primary']} style:flex-grow={s.days} style:flex-basis="0"></span>
				{/each}
			</div>
			<span>You</span>
			<div data-row="owner" class="flex h-6 overflow-hidden rounded-field bg-base-200">
				{#each use.segments as s (s.from)}
					<span class={['flex min-w-0 items-center justify-center overflow-hidden', owner(s.state) && 'bar stripes bg-warning text-warning-content']} style:flex-grow={s.days} style:flex-basis="0">
						{#if owner(s.state)}<span class="rounded-field bg-warning px-1 text-xs font-medium">{percent(s.owner_bp)}</span>{/if}
					</span>
				{/each}
			</div>
			<span></span>
			<div class="flex justify-between text-xs text-base-content/70"><span>{date(use.from)}</span><span>{date(use.to)}</span></div>
		</div>
		<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
			<strong class="tabular-nums">Claimable: {percent(use.claim_bp)}</strong>
			<span class="text-sm text-base-content/70">{workingText(use)}</span>
			{#if use.estimate}<StatusBadge status="Estimate" tone="info" />{/if}
		</div>
		<div class="overflow-x-auto">
			<table class="table table-sm max-w-2xl">
				<caption class="sr-only">Use through {fyLabel(use.fy)}</caption>
				<thead><tr><th scope="col">From</th><th scope="col">To</th><th scope="col">Use</th><th scope="col" class="text-right">Claimable</th></tr></thead>
				<tbody>
					{#each use.segments as s (s.from)}
						<tr><td>{date(s.from)}</td><td>{date(s.to)}</td><td>{segmentText(s)}</td><td class="text-right tabular-nums">{percent(s.claim_bp)}</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	</div>
{/if}

<style>
	.bar {
		print-color-adjust: exact;
		-webkit-print-color-adjust: exact;
	}
	.stripes {
		background-image: repeating-linear-gradient(45deg, transparent 0 6px, rgb(0 0 0 / 0.18) 6px 9px);
	}
</style>
