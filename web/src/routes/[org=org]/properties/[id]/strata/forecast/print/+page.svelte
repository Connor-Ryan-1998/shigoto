<script lang="ts">
	// Printable sinking fund forecast report for a scheme: basis, compliance,
	// the cash flow, asset, expenditure and levy schedules, a chart, and the
	// assumptions it rests on. Print from the browser; A4 landscape fits the
	// year columns.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../../../lib/api';
	import { date, money, percent, todayLocal } from '../../../../../../../lib/format';
	import { session } from '../../../../../../../lib/session.svelte';
	import Button from '../../../../../../../lib/components/Button.svelte';
	import LoadState from '../../../../../../../lib/components/LoadState.svelte';
	import CompliancePanel from '../../../../../../../lib/modules/property/strata/CompliancePanel.svelte';
	import ForecastChart from '../../../../../../../lib/modules/property/strata/ForecastChart.svelte';
	import ForecastTables from '../../../../../../../lib/modules/property/strata/ForecastTables.svelte';
	import { fyLabel, MONTHS, type ForecastResponse, type StrataAsset } from '../../../../../../../lib/modules/property/strata/sinkingFund';
	import type { StrataScheme } from '../../../../../../../lib/modules/property/types';

	const org = $derived(page.params.org ?? '');
	const id = $derived(page.params.id ?? '');
	const scope = $derived(`${org}/${id}`);
	const member = $derived(session.currentOrg?.slug === org ? session.currentOrg : null);
	const canRead = $derived(member?.perms.includes('property_read') ?? false);
	const forecastHref = $derived(`/${org}/properties/${id}/strata/forecast`);
	const prepared = todayLocal();

	let scheme = $state<StrataScheme | null>(null);
	let assets = $state<StrataAsset[]>([]);
	let response = $state<ForecastResponse | null>(null);
	let loaded = $state('');
	let error = $state('');
	let seq = 0;

	async function load() {
		const token = ++seq;
		const s = scope;
		error = '';
		try {
			const p = await api<{ strata_scheme: StrataScheme | null }>('GET', `/api/v1/orgs/${org}/properties/${id}`);
			if (token !== seq || s !== scope || !canRead) return;
			const sc = p.strata_scheme;
			if (sc?.is_treasurer) {
				const base = `/api/v1/orgs/${org}/strata-schemes/${sc.id}`;
				const [list, f] = await Promise.all([
					api<StrataAsset[]>('GET', `${base}/assets`),
					api<ForecastResponse>('GET', `${base}/forecast`)
				]);
				if (token !== seq || s !== scope) return;
				assets = list;
				response = f;
			}
			scheme = sc;
			loaded = s;
		} catch (e) {
			if (token === seq && s === scope) error = e instanceof ApiError ? e.message : 'Could not load the report.';
		}
	}
	$effect(() => {
		scope; canRead;
		untrack(() => { loaded = ''; scheme = null; assets = []; response = null; if (canRead) load(); });
		return () => { seq++; };
	});

	const settings = $derived(response?.settings ?? null);
	const forecast = $derived(response?.forecast ?? null);
	const total = $derived(assets.reduce((sum, a) => sum + a.replacement_cost, 0));
	const basis = $derived(settings && forecast && scheme ? [
		['Scheme', scheme.name],
		['CTS', scheme.cts_number || '—'],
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
	] : []);
</script>

<svelte:head>
	<title>{scheme ? `${scheme.name} sinking fund forecast` : 'Sinking fund forecast'}</title>
	<!-- Landscape only while this report is open; the year columns need it. -->
	{@html '<style>@page { size: A4 landscape; margin: 12mm; }</style>'}
</svelte:head>

{#if !canRead}
	<p role="alert">You do not have permission to view properties.</p>
{:else}
	<LoadState loading={loaded !== scope} {error} empty={false} loadingLabel="Loading the report…" onretry={load}>
		{#if !scheme?.is_treasurer}
			<p class="text-base-content/70">The sinking fund forecast is only available where the organisation is treasurer.</p>
		{:else if !settings || !forecast}
			<a class="link link-primary" href={forecastHref}>Set up the forecast first</a>
		{:else}
			<article class="grid gap-6 print:text-sm">
				<header class="flex flex-wrap items-end justify-between gap-3">
					<div>
						<a class="link link-hover text-sm print:hidden" href={forecastHref}>Back to forecast</a>
						<h2 class="text-2xl font-bold">{scheme.name} sinking fund forecast</h2>
						<p class="text-base-content/70">Prepared {date(prepared)}{scheme.cts_number ? ` · CTS ${scheme.cts_number}` : ''}</p>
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

				<ForecastTables {assets} response={{ settings, forecast }}>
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
		{/if}
	</LoadState>
{/if}
