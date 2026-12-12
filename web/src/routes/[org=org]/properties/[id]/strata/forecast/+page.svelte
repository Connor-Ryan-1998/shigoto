<script lang="ts">
	// The scheme's sinking fund forecast: the server's cash flow, compliance
	// check and suggested levies from the asset register and assumptions.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../../lib/api';
	import { session } from '../../../../../../lib/session.svelte';
	import Button from '../../../../../../lib/components/Button.svelte';
	import LoadState from '../../../../../../lib/components/LoadState.svelte';
	import ForecastView from '../../../../../../lib/modules/property/strata/ForecastView.svelte';
	import ForecastSettingsDialog from '../../../../../../lib/modules/property/strata/ForecastSettingsDialog.svelte';
	import LevyOverridesDialog from '../../../../../../lib/modules/property/strata/LevyOverridesDialog.svelte';
	import type { ForecastResponse } from '../../../../../../lib/modules/property/strata/sinkingFund';
	import type { StrataScheme } from '../../../../../../lib/modules/property/types';

	const org = $derived(page.params.org ?? '');
	const id = $derived(page.params.id ?? '');
	const scope = $derived(`${org}/${id}`);
	const member = $derived(session.currentOrg?.slug === org ? session.currentOrg : null);
	const canRead = $derived(member?.perms.includes('property_read') ?? false);
	const canWrite = $derived(member?.perms.includes('property_write') ?? false);
	const strataHref = $derived(`/${org}/properties/${id}/strata`);

	let scheme = $state<StrataScheme | null>(null);
	let response = $state<ForecastResponse | null>(null);
	let loaded = $state('');
	let error = $state('');
	let notice = $state('');
	let settingsOpen = $state(false);
	let leviesOpen = $state(false);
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
			if (token === seq && s === scope) error = e instanceof ApiError ? e.message : 'Could not load the forecast.';
		}
	}
	$effect(() => {
		scope; canRead;
		untrack(() => {
			loaded = ''; scheme = null; response = null; notice = ''; settingsOpen = false; leviesOpen = false;
			if (canRead) load();
		});
		return () => { seq++; };
	});

	// A save returns the recomputed forecast; show it straight away.
	function saved(r: ForecastResponse) {
		response = r;
		notice = 'Forecast updated.';
	}

	const settings = $derived(response?.settings ?? null);
	const assets = $derived(response?.assets ?? []);
	const forecast = $derived(response?.forecast ?? null);
</script>

{#if !canRead}
	<p role="alert">You do not have permission to view properties.</p>
{:else}
	<div class="mb-4 flex flex-wrap items-center gap-3 print:hidden">
		<div>
			<a class="link link-hover text-sm" href={strataHref}>Back to strata</a>
			<h2 class="text-xl font-bold">Sinking fund forecast</h2>
			{#if scheme}<p class="text-base-content/70">{scheme.name}{scheme.cts_number ? ` · CTS ${scheme.cts_number}` : ''}</p>{/if}
		</div>
		{#if scheme?.is_treasurer && loaded === scope}
			<div class="ml-auto flex flex-wrap gap-2">
				<a class="btn btn-outline" href={`${strataHref}/assets`}>Asset register</a>
				{#if forecast}<a class="btn btn-outline" href={`${strataHref}/forecast/print`}>Print report</a>{/if}
				{#if canWrite && settings}
					<Button variant="secondary" onclick={() => (leviesOpen = true)}>Adopted levies</Button>
					<Button onclick={() => (settingsOpen = true)}>Edit assumptions</Button>
				{/if}
			</div>
		{/if}
	</div>
	<LoadState loading={loaded !== scope} {error} empty={false} loadingLabel="Loading the forecast…" onretry={load}>
		{#if !scheme}
			<p class="text-base-content/70">This property is not part of a strata scheme.</p>
		{:else if !scheme.is_treasurer}
			<p class="text-base-content/70">The sinking fund forecast is only available where the organisation is treasurer.</p>
		{:else if !settings || !forecast}
			<div class="card card-border bg-base-100 p-6">
				<p class="mb-3">Set the opening balance and assumptions to build the forecast.</p>
				{#if assets.length === 0}<p class="mb-3 text-base-content/70">Add the scheme's capital items to the <a class="link link-primary" href={`${strataHref}/assets`}>asset register</a> too.</p>{/if}
				{#if canWrite}<div><Button onclick={() => (settingsOpen = true)}>Set up forecast</Button></div>{/if}
			</div>
		{:else}
			<div class="grid gap-6">
				{#if notice}<p role="status" class="alert alert-success alert-soft">{notice}</p>{/if}
				<ForecastView {settings} {forecast} {assets} />
			</div>
		{/if}
	</LoadState>
	{#if canWrite && scheme?.is_treasurer}
		<ForecastSettingsDialog bind:open={settingsOpen} {org} schemeId={scheme.id} {settings} onsaved={saved} />
		{#if settings}
			<LevyOverridesDialog bind:open={leviesOpen} {org} schemeId={scheme.id} {settings} onsaved={saved} />
		{/if}
	{/if}
{/if}
