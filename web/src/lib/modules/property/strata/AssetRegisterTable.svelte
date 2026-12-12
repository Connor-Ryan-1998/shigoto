<script lang="ts">
	// AssetRegisterTable is a scheme's sinking fund register: every capital
	// item with its life, next due year (overdue flagged) and today's
	// replacement cost, with a total. `actions`, when given, adds a column
	// of per-row controls (staff editing); without it the table is read-only.
	import type { Snippet } from 'svelte';
	import { date, money } from '../../../format';
	import StatusBadge from '../../../components/StatusBadge.svelte';
	import { fyLabel, type StrataAsset } from './sinkingFund';

	let { assets, caption, fyStartMonth, actions }: {
		assets: StrataAsset[]; caption: string; fyStartMonth: number; actions?: Snippet<[StrataAsset]>;
	} = $props();

	const total = $derived(assets.reduce((sum, a) => sum + a.replacement_cost, 0));
</script>

<div class="overflow-x-auto rounded-box border border-base-300 bg-base-100">
	<table class="table">
		<caption class="sr-only">{caption}</caption>
		<thead>
			<tr>
				<th class="text-right">No.</th><th>Location</th><th>Work type</th><th>Description</th>
				<th class="text-right">Life</th><th>Next due</th><th class="text-right">Replacement cost</th>
				{#if actions}<th><span class="sr-only">Actions</span></th>{/if}
			</tr>
		</thead>
		<tbody>
			{#each assets as a, i (a.id)}
				<tr>
					<td class="text-right tabular-nums">{i + 1}</td>
					<td>{a.location}</td>
					<td>{a.work_type}</td>
					<td>
						{a.description}
						{#if a.notes}<p class="text-sm text-base-content/70 whitespace-pre-wrap">{a.notes}</p>{/if}
					</td>
					<td class="text-right tabular-nums">{a.life_years} yrs</td>
					<td>
						<span class="whitespace-nowrap">{fyLabel(a.next_due_fy, fyStartMonth)}</span>
						{#if a.overdue}<StatusBadge status="Overdue" tone="warning" />{/if}
					</td>
					<td class="text-right tabular-nums">
						{money(a.replacement_cost)}
						<p class="text-xs text-base-content/60">as at {date(a.cost_updated_on)}</p>
					</td>
					{#if actions}<td>{@render actions(a)}</td>{/if}
				</tr>
			{/each}
		</tbody>
		<tfoot>
			<tr>
				<th colspan="6" scope="row" class="text-right">Total replacement cost</th>
				<td class="text-right font-semibold tabular-nums">{money(total)}</td>
				{#if actions}<td></td>{/if}
			</tr>
		</tfoot>
	</table>
</div>
