<script lang="ts">
	// Printable sinking fund forecast report for a scheme: basis, compliance,
	// the cash flow, asset, expenditure and levy schedules, a chart, and the
	// assumptions it rests on. Print from the browser; A4 landscape fits the
	// year columns.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../../../lib/api';
	import { session } from '../../../../../../../lib/session.svelte';
	import LoadState from '../../../../../../../lib/components/LoadState.svelte';
	import ForecastReport from '../../../../../../../lib/modules/property/strata/ForecastReport.svelte';
	import type { ForecastResponse } from '../../../../../../../lib/modules/property/strata/sinkingFund';
	import type { StrataScheme } from '../../../../../../../lib/modules/property/types';

	const org = $derived(page.params.org ?? '');
	const id = $derived(page.params.id ?? '');
	const scope = $derived(`${org}/${id}`);
	const member = $derived(session.currentOrg?.slug === org ? session.currentOrg : null);
	const canRead = $derived(member?.perms.includes('property_read') ?? false);
	const forecastHref = $derived(`/${org}/properties/${id}/strata/forecast`);

	let scheme = $state<StrataScheme | null>(null);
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
				// The forecast carries the register it was computed from.
				const f = await api<ForecastResponse>('GET', `/api/v1/orgs/${org}/strata-schemes/${sc.id}/forecast`);
				if (token !== seq || s !== scope) return;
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
		untrack(() => { loaded = ''; scheme = null; response = null; if (canRead) load(); });
		return () => { seq++; };
	});

	const settings = $derived(response?.settings ?? null);
	const assets = $derived(response?.assets ?? []);
	const forecast = $derived(response?.forecast ?? null);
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
			<ForecastReport schemeName={scheme.name} ctsNumber={scheme.cts_number} response={{ settings, forecast, assets }} backHref={forecastHref} />
		{/if}
	</LoadState>
{/if}
