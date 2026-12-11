<script lang="ts">
	// ForecastChart plots expenditure, levies and closing balance per year.
	// Each line has its own dash pattern and a labelled legend swatch, so the
	// series never depend on colour alone; the cash flow table beside it is
	// the accessible equivalent.
	import { LineChart } from 'layerchart';
	import { money } from '../../../format';
	import type { ForecastYear } from './sinkingFund';

	let { years }: { years: ForecastYear[] } = $props();

	const tickLabelProps = { class: 'fill-base-content stroke-none text-xs font-normal' };
	const series = [
		{ key: 'closing', label: 'Closing balance', color: 'var(--color-primary)', dash: '', props: { strokeWidth: 2.5 } },
		{ key: 'levy', label: 'Levies', color: 'var(--color-success)', dash: '6 4', props: { strokeWidth: 2, 'stroke-dasharray': '6 4' } },
		{ key: 'expenditure', label: 'Expenditure', color: 'var(--color-error)', dash: '2 3', props: { strokeWidth: 2, 'stroke-dasharray': '2 3' } }
	];
	const data = $derived(years.map((y) => ({ label: y.label, closing: y.closing, levy: y.levy, expenditure: y.expenditure })));
</script>

<figure class="grid gap-2">
	<div class="h-72 min-w-0" aria-hidden="true">
		<LineChart
			{data}
			x="label"
			{series}
			yNice
			height={288}
			padding={{ left: 72, right: 12, top: 8, bottom: 28 }}
			props={{
				xAxis: { tickSpacing: 60, tickOcclusion: true, tickLabelProps },
				yAxis: { format: money, ticks: 4, tickLabelProps },
				tooltip: { item: { format: money }, root: { class: 'border border-base-300 bg-base-100 text-base-content shadow-sm' } }
			}}
		/>
	</div>
	<figcaption class="flex flex-wrap gap-4 text-sm">
		{#each series as s (s.key)}
			<span class="flex items-center gap-2">
				<svg width="28" height="8" aria-hidden="true"><line x1="0" y1="4" x2="28" y2="4" stroke={s.color} stroke-width="2.5" stroke-dasharray={s.dash || undefined} /></svg>
				{s.label}
			</span>
		{/each}
	</figcaption>
</figure>
