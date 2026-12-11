<script lang="ts">
	// ForecastTables renders the server's forecast as the three schedules of a
	// sinking fund report: the cash flow summary, expenditure by item by year,
	// and the levy forecast (per item for accrual; the levy schedule for
	// smooth). Shared by the forecast page and its print view, which passes
	// `band` so the year columns split into tables that fit a printed page.
	import type { Snippet } from 'svelte';
	import { money } from '../../../format';
	import type { ForecastResponse, ForecastYear } from './sinkingFund';

	// afterCashflow renders between the cash flow summary and the
	// expenditure forecast (the report's asset summary goes there).
	let { response, band, afterCashflow }: { response: ForecastResponse; band?: number; afterCashflow?: Snippet } = $props();

	const forecast = $derived(response.forecast!);
	const years = $derived(forecast.years);
	const byId = $derived(new Map(response.assets.map((a, i) => [a.id, { asset: a, no: i + 1 }])));
	const items = $derived(forecast.items.filter((it) => it.expenditure.some((e) => e !== 0)));
	const accrual = $derived(forecast.items.some((it) => it.accrual) ? forecast.items : null);
	const recorded = $derived(years.some((y) => y.recorded_works !== 0));
	const cell = (c: number) => (c === 0 ? '' : money(c));

	type Band = { from: number; years: ForecastYear[] };
	const bands = $derived.by((): Band[] => {
		const size = band && band > 0 ? band : years.length;
		const out: Band[] = [];
		for (let from = 0; from < years.length; from += size) out.push({ from, years: years.slice(from, from + size) });
		return out;
	});
	const caption = (name: string, b: Band) =>
		bands.length === 1 ? name : `${name}, ${b.years[0].label} to ${b.years.at(-1)!.label}`;
</script>

<div class="grid gap-6">
	<section aria-labelledby="fc-cashflow">
		<h3 id="fc-cashflow" class="mb-2 text-lg font-semibold">Cash flow summary</h3>
		<div class="overflow-x-auto rounded-box border border-base-300 bg-base-100">
			<table class="table table-sm">
				<caption class="sr-only">Cash flow summary</caption>
				<thead>
					<tr>
						<th class="text-right">Year</th><th>Financial year</th><th class="text-right">Opening balance</th>
						<th class="text-right">Levies</th><th class="text-right">Expenditure</th><th class="text-right">Interest</th>
						<th class="text-right">Tax on interest</th><th class="text-right">Closing balance</th>
					</tr>
				</thead>
				<tbody>
					{#each years as y (y.fy)}
						<tr class={['break-inside-avoid', !y.in_window && 'text-base-content/80']}>
							<td class="text-right tabular-nums">{y.n}</td>
							<th scope="row" class="whitespace-nowrap font-normal">{y.label}</th>
							<td class="text-right tabular-nums">{money(y.opening)}</td>
							<td class="text-right tabular-nums">
								{money(y.levy)}
								{#if y.levy_overridden}<span class="badge badge-ghost badge-sm ml-1">adopted</span>{/if}
							</td>
							<td class="text-right tabular-nums">{y.expenditure ? `(${money(y.expenditure)})` : money(0)}</td>
							<td class="text-right tabular-nums">{money(y.interest)}</td>
							<td class="text-right tabular-nums">{y.tax ? `(${money(y.tax)})` : money(0)}</td>
							<td class={['text-right tabular-nums font-semibold', y.below_floor && 'text-error']}>
								{money(y.closing)}{#if y.below_floor}<span class="sr-only"> (below minimum)</span>{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>

	{@render afterCashflow?.()}

	<section aria-labelledby="fc-expenditure">
		<h3 id="fc-expenditure" class="mb-2 text-lg font-semibold">Expenditure forecast</h3>
		<p class="mb-2 text-sm text-base-content/70">Each item's cost inflated to the year it falls due. Items not due within the forecast are omitted.{#if recorded} Works recorded since the opening balance are their actual cost.{/if}</p>
		{#each bands as b (b.from)}
			<div class="mb-4 overflow-x-auto rounded-box border border-base-300 bg-base-100 break-inside-avoid">
				<table class="table table-xs">
					<caption class="sr-only">{caption('Expenditure forecast', b)}</caption>
					<thead>
						<tr><th class="text-right">No.</th><th>Item</th>{#each b.years as y (y.fy)}<th class="text-right whitespace-nowrap">{y.label}</th>{/each}</tr>
					</thead>
					<tbody>
						{#if recorded}
							<tr class="break-inside-avoid">
								<td></td><th scope="row" class="font-normal italic">Works recorded since the opening balance</th>
								{#each b.years as y (y.fy)}<td class="text-right tabular-nums">{cell(y.recorded_works)}</td>{/each}
							</tr>
						{/if}
						{#each items as it (it.asset_id)}
							<tr class="break-inside-avoid">
								<td class="text-right tabular-nums">{byId.get(it.asset_id)?.no}</td>
								<th scope="row" class="font-normal">
									{byId.get(it.asset_id)?.asset.description}{#if it.overdue}<span class="badge badge-warning badge-soft badge-sm ml-1">overdue</span>{/if}
								</th>
								{#each b.years as y, i (y.fy)}<td class="text-right tabular-nums">{cell(it.expenditure[b.from + i])}</td>{/each}
							</tr>
						{:else}
							{#if !recorded}<tr><td colspan={b.years.length + 2}>Nothing falls due within the forecast.</td></tr>{/if}
						{/each}
					</tbody>
					<tfoot>
						<tr>
							<td></td><th scope="row">Total</th>
							{#each b.years as y (y.fy)}<td class="text-right tabular-nums font-semibold">{money(y.expenditure)}</td>{/each}
						</tr>
					</tfoot>
				</table>
			</div>
		{/each}
	</section>

	<section aria-labelledby="fc-levies">
		<h3 id="fc-levies" class="mb-2 text-lg font-semibold">Levy forecast</h3>
		{#if accrual}
			<p class="mb-2 text-sm text-base-content/70">Per-item accrual: each item's next inflated cost divided by its life, less expected net interest. Adopted levies replace the calculated levy for their year.</p>
		{:else}
			<p class="mb-2 text-sm text-base-content/70">Smooth levy: {money(forecast.smooth_base)} in the first year, rising with building cost inflation. Adopted levies replace it for their year.</p>
		{/if}
		{#each bands as b (b.from)}
			<div class="mb-4 overflow-x-auto rounded-box border border-base-300 bg-base-100 break-inside-avoid">
				<table class="table table-xs">
					<caption class="sr-only">{caption('Levy forecast', b)}</caption>
					<thead>
						<tr><th class="text-right">No.</th><th>Item</th>{#each b.years as y (y.fy)}<th class="text-right whitespace-nowrap">{y.label}</th>{/each}</tr>
					</thead>
					{#if accrual}
						<tbody>
							{#each accrual as it (it.asset_id)}
								<tr class="break-inside-avoid">
									<td class="text-right tabular-nums">{byId.get(it.asset_id)?.no}</td>
									<th scope="row" class="font-normal">{byId.get(it.asset_id)?.asset.description}</th>
									{#each b.years as y, i (y.fy)}<td class="text-right tabular-nums">{money(it.accrual?.[b.from + i] ?? 0)}</td>{/each}
								</tr>
							{/each}
						</tbody>
					{/if}
					<tfoot>
						<tr>
							<td></td><th scope="row">Sinking fund levy</th>
							{#each b.years as y (y.fy)}
								<td class="text-right tabular-nums font-semibold">{money(y.levy)}{#if y.levy_overridden}<span class="sr-only"> (adopted)</span>*{/if}</td>
							{/each}
						</tr>
					</tfoot>
				</table>
			</div>
		{/each}
		<p class="mt-1 text-xs text-base-content/70">* Adopted at a general meeting. All amounts include GST.</p>
	</section>
</div>
