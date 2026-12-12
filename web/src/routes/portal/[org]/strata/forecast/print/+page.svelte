<script lang="ts">
	// A strata member's printable copy of their scheme's sinking fund
	// forecast report. A4 landscape fits the year columns.
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../../lib/api';
	import LoadState from '../../../../../../lib/components/LoadState.svelte';
	import ForecastReport from '../../../../../../lib/modules/property/strata/ForecastReport.svelte';
	import type { ForecastResponse } from '../../../../../../lib/modules/property/strata/sinkingFund';
	import { portalStrataBase, type PortalStrata } from '../../../../../../lib/modules/property/portalStrata';

	const org = $derived(page.params.org ?? '');
	let strata = $state<PortalStrata | null>(null);
	let response = $state<ForecastResponse | null>(null);
	let error = $state('');
	let seq = 0;
	onDestroy(() => { seq++; });

	async function load() {
		const s = ++seq;
		error = '';
		try {
			const base = portalStrataBase(org);
			const [summary, f] = await Promise.all([api<PortalStrata>('GET', base), api<ForecastResponse>('GET', `${base}/forecast`)]);
			if (s !== seq) return;
			strata = summary;
			response = f;
		} catch (e) {
			if (s === seq) error = e instanceof ApiError ? e.message : 'Something went wrong.';
		}
	}
	$effect(() => { if (org) load(); });

	const settings = $derived(response?.settings ?? null);
	const forecast = $derived(response?.forecast ?? null);
</script>

<svelte:head>
	<title>{strata ? `${strata.name} sinking fund forecast` : 'Sinking fund forecast'}</title>
	<!-- Landscape only while this report is open; the year columns need it. -->
	{@html '<style>@page { size: A4 landscape; margin: 12mm; }</style>'}
</svelte:head>

<LoadState loading={response === null} {error} loadingLabel="Loading the report…" onretry={load}>
	{#if strata && settings && forecast}
		<ForecastReport schemeName={strata.name} ctsNumber={strata.cts_number}
			response={{ settings, forecast, assets: response?.assets ?? [] }} backHref={`/portal/${org}/strata/forecast`} />
	{:else}
		<p class="text-base-content/70">No forecast has been prepared yet.</p>
		<a class="link link-primary" href={`/portal/${org}/strata/forecast`}>Back to forecast</a>
	{/if}
</LoadState>
