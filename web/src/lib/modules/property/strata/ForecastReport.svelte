<script lang="ts">
	// ForecastReport is the printable sinking fund forecast report: basis,
	// compliance, the cash flow, asset, expenditure and levy schedules, a
	// chart, and the assumptions it rests on. Presentation only; the staff
	// and strata member portal print pages load it.
	import { date, money, percent, todayLocal } from '../../../format';
	import Button from '../../../components/Button.svelte';
	import CompliancePanel from './CompliancePanel.svelte';
	import ForecastChart from './ForecastChart.svelte';
	import ForecastTables from './ForecastTables.svelte';
	import { fyLabel, MONTHS, type ForecastResult, type ForecastSettings, type StrataAsset } from './sinkingFund';

	let { schemeName, ctsNumber, response, backHref }: {
		schemeName: string; ctsNumber: string;
		response: { settings: ForecastSettings; forecast: ForecastResult; assets: StrataAsset[] };
		backHref: string;
	} = $props();

	const prepared = todayLocal();
	const settings = $derived(response.settings);
	const forecast = $derived(response.forecast);
	const assets = $derived(response.assets);
	const total = $derived(assets.reduce((sum, a) => sum + a.replacement_cost, 0));
	const basis = $derived([
		['Scheme', schemeName],
		['CTS', ctsNumber || '—'],
		['Prepared', date(prepared)],
		['Opening balance', `${money(settings.opening_balance)} as at ${date(settings.opening_as_at)}`],
		['Financial year starts', MONTHS[settings.fy_start_month - 1]],
		['Forecast period', `${forecast.years[0].label} to ${forecast.years.at(-1)!.label} (${settings.horizon_years} years)`],
		['Building cost inflation', percent(settings.inflation_bp)],
		['Interest on deposits', percent(settings.interest_bp)],
		['Tax on interest', percent(settings.tax_bp)],
		['Minimum balance', money(settings.floor)],
		['Levy method', settings.levy_method === 'smooth' ? 'Smooth, inflation-linked' : 'Per-item accrual'],
		['GST', 'Included']
	]);
</script>

<article class="grid gap-6 print:text-sm">
	<header class="flex flex-wrap items-end justify-between gap-3">
		<div>
			<a class="link link-hover text-sm print:hidden" href={backHref}>Back to forecast</a>
			<h2 class="text-2xl font-bold">{schemeName} sinking fund forecast</h2>
			<p class="text-base-content/70">Prepared {date(prepared)}{ctsNumber ? ` · CTS ${ctsNumber}` : ''}</p>
		</div>
		<div class="print:hidden"><Button onclick={() => window.print()}>Print</Button></div>
	</header>

	<section aria-labelledby="rp-basis" class="break-inside-avoid">
		<h3 id="rp-basis" class="mb-2 text-lg font-semibold">Basis of report</h3>
		<table class="table table-sm max-w-2xl">
			<caption class="sr-only">Basis of report</caption>
			<tbody>
				{#each basis as [label, value] (label)}
					<tr><th scope="row" class="w-1/2">{label}</th><td>{value}</td></tr>
				{/each}
			</tbody>
		</table>
	</section>

	<CompliancePanel compliance={forecast.compliance} years={forecast.years} floor={settings.floor} />

	<ForecastTables response={{ settings, forecast, assets }} band={10}>
		{#snippet afterCashflow()}
			<section aria-labelledby="rp-assets" class="break-inside-avoid">
				<h3 id="rp-assets" class="mb-2 text-lg font-semibold">Capital asset summary</h3>
				<div class="overflow-x-auto rounded-box border border-base-300 bg-base-100">
					<table class="table table-sm">
						<caption class="sr-only">Capital asset summary</caption>
						<thead>
							<tr>
								<th class="text-right">No.</th><th>Location</th><th>Work type</th><th>Description</th>
								<th class="text-right">Life</th><th>Next due</th><th class="text-right">Replacement cost</th>
							</tr>
						</thead>
						<tbody>
							{#each assets as a, i (a.id)}
								<tr>
									<td class="text-right tabular-nums">{i + 1}</td><td>{a.location}</td><td>{a.work_type}</td>
									<th scope="row" class="font-normal">{a.description}{#if a.overdue}<span class="badge badge-warning badge-soft badge-sm ml-1">overdue</span>{/if}</th>
									<td class="text-right tabular-nums">{a.life_years} yrs</td>
									<td class="whitespace-nowrap">{fyLabel(a.next_due_fy, settings.fy_start_month)}</td>
									<td class="text-right tabular-nums">{money(a.replacement_cost)}</td>
								</tr>
							{/each}
						</tbody>
						<tfoot>
							<tr><th colspan="6" scope="row" class="text-right">Total replacement cost</th><td class="text-right font-semibold tabular-nums">{money(total)}</td></tr>
						</tfoot>
					</table>
				</div>
			</section>
		{/snippet}
	</ForecastTables>

	<section aria-labelledby="rp-chart" class="break-inside-avoid">
		<h3 id="rp-chart" class="mb-2 text-lg font-semibold">Cash flow chart</h3>
		<ForecastChart years={forecast.years} />
	</section>

	<section aria-labelledby="rp-assumptions" class="break-inside-avoid">
		<h3 id="rp-assumptions" class="mb-2 text-lg font-semibold">Assumptions and limitations</h3>
		<ul class="list-disc space-y-1 pl-5">
			<li>Year 1 is treated as a full financial year from the opening balance.</li>
			<li>Replacement costs are current as at each item’s cost date and include GST.</li>
			<li>Costs are inflated at {percent(settings.inflation_bp)} a year to the year each item falls due, and items recur at the end of each life.</li>
			<li>Interest is earned on the average of the opening and closing balance each year, less tax.</li>
			<li>The compliance check covers the current financial year and the nine after it, and assumes the register is complete.</li>
			<li>Prepared by the committee from its own asset register; not a quantity surveyor’s or building inspection report.</li>
			<li>This is a cash-adequacy check, not building, financial or legal advice.</li>
		</ul>
	</section>
</article>
