<script lang="ts">
	// A strata member's read-only view of their scheme's sinking fund
	// forecast.
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../lib/api';
	import LoadState from '../../../../../lib/components/LoadState.svelte';
	import PageHeader from '../../../../../lib/components/PageHeader.svelte';
	import ForecastView from '../../../../../lib/modules/property/strata/ForecastView.svelte';
	import type { ForecastResponse } from '../../../../../lib/modules/property/strata/sinkingFund';
	import { portalStrataBase, type PortalStrata } from '../../../../../lib/modules/property/portalStrata';

	const org = $derived(page.params.org ?? '');
	let name = $state('');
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
			name = summary.name;
			response = f;
		} catch (e) {
			if (s === seq) error = e instanceof ApiError ? e.message : 'Something went wrong.';
		}
	}
	$effect(() => { if (org) load(); });

	const settings = $derived(response?.settings ?? null);
	const forecast = $derived(response?.forecast ?? null);
</script>

<PageHeader title="Sinking fund forecast">
	{#snippet actions()}
		{#if settings && forecast}<a class="btn btn-outline" href={`/portal/${org}/strata/forecast/print`}>Print report</a>{/if}
	{/snippet}
</PageHeader>
<LoadState loading={response === null} {error} loadingLabel="Loading the forecast…" onretry={load}>
	<p class="mb-4 text-base-content/70">{name}</p>
	{#if settings && forecast}
		<ForecastView {settings} {forecast} assets={response?.assets ?? []} />
	{:else}
		<p class="text-base-content/70">No forecast has been prepared yet.</p>
	{/if}
</LoadState>
