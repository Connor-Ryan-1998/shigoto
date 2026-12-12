<script lang="ts">
	// ForecastView is a sinking fund forecast on screen: the compliance
	// check, summary cards, the cash flow chart and the forecast tables.
	// Presentation only; the staff and strata member portal pages load it.
	import { date, money, percent } from '../../../format';
	import CompliancePanel from './CompliancePanel.svelte';
	import ForecastChart from './ForecastChart.svelte';
	import ForecastTables from './ForecastTables.svelte';
	import type { ForecastResult, ForecastSettings, StrataAsset } from './sinkingFund';

	let { settings, forecast, assets }: { settings: ForecastSettings; forecast: ForecastResult; assets: StrataAsset[] } = $props();

	const lowest = $derived(forecast.years.reduce((lo, y) => (y.closing < lo.closing ? y : lo), forecast.years[0]));
</script>

	<CompliancePanel compliance={forecast.compliance} years={forecast.years} floor={settings.floor} />

	<section aria-label="Forecast summary" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
		<div class="card card-border bg-base-100 p-4">
			<p class="text-sm text-base-content/70">Opening balance</p>
			<p class="text-xl font-semibold tabular-nums">{money(settings.opening_balance)}</p>
			<p class="text-xs text-base-content/60">as at {date(settings.opening_as_at)}</p>
		</div>
		<div class="card card-border bg-base-100 p-4">
			<p class="text-sm text-base-content/70">Suggested year-1 levy</p>
			<p class="text-xl font-semibold tabular-nums">{money(settings.levy_method === 'smooth' ? forecast.smooth_base : forecast.years[0].levy)}</p>
			<p class="text-xs text-base-content/60">{settings.levy_method === 'smooth' ? 'Smooth, inflation-linked' : 'Per-item accrual'}</p>
		</div>
		<div class="card card-border bg-base-100 p-4">
			<p class="text-sm text-base-content/70">Lowest closing balance</p>
			<p class={['text-xl font-semibold tabular-nums', lowest?.below_floor && 'text-error']}>{money(lowest?.closing ?? 0)}</p>
			<p class="text-xs text-base-content/60">{lowest?.label}</p>
		</div>
		<div class="card card-border bg-base-100 p-4">
			<p class="text-sm text-base-content/70">Assumptions</p>
			<p class="text-sm">Inflation {percent(settings.inflation_bp)} · Interest {percent(settings.interest_bp)} · Tax {percent(settings.tax_bp)}</p>
			<p class="text-xs text-base-content/60">{settings.horizon_years} years · minimum {money(settings.floor)}</p>
		</div>
	</section>

	<section aria-labelledby="fc-chart" class="card card-border bg-base-100 p-4">
		<h3 id="fc-chart" class="mb-2 text-lg font-semibold">Cash flow chart</h3>
		<ForecastChart years={forecast.years} />
	</section>

	<ForecastTables response={{ settings, forecast, assets }} />
