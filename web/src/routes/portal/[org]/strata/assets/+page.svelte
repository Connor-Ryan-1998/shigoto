<script lang="ts">
	// A strata member's read-only view of their scheme's asset register.
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../lib/api';
	import LoadState from '../../../../../lib/components/LoadState.svelte';
	import PageHeader from '../../../../../lib/components/PageHeader.svelte';
	import AssetRegisterTable from '../../../../../lib/modules/property/strata/AssetRegisterTable.svelte';
	import { DEFAULT_FY_START_MONTH, type ForecastResponse, type StrataAsset } from '../../../../../lib/modules/property/strata/sinkingFund';
	import { portalStrataBase, type PortalStrata } from '../../../../../lib/modules/property/portalStrata';

	const org = $derived(page.params.org ?? '');
	let name = $state('');
	let assets = $state<StrataAsset[] | null>(null);
	let month = $state(DEFAULT_FY_START_MONTH);
	let error = $state('');
	let seq = 0;
	onDestroy(() => { seq++; });

	async function load() {
		const s = ++seq;
		error = '';
		try {
			const base = portalStrataBase(org);
			const [summary, list, f] = await Promise.all([
				api<PortalStrata>('GET', base),
				api<StrataAsset[]>('GET', `${base}/assets`),
				api<ForecastResponse>('GET', `${base}/forecast`)
			]);
			if (s !== seq) return;
			name = summary.name;
			month = f.settings?.fy_start_month ?? DEFAULT_FY_START_MONTH;
			assets = list;
		} catch (e) {
			if (s === seq) error = e instanceof ApiError ? e.message : 'Something went wrong.';
		}
	}
	$effect(() => { if (org) load(); });
</script>

<PageHeader title="Asset register" />
<LoadState loading={assets === null} {error} empty={assets?.length === 0} loadingLabel="Loading the asset register…"
	emptyTitle="No assets in the register yet." onretry={load}>
	<p class="mb-1 text-base-content/70">{name}</p>
	<p class="mb-3 text-sm text-base-content/70">Replacement costs are today's prices including GST. The forecast inflates them to each due year.</p>
	<AssetRegisterTable assets={assets ?? []} caption={`${name} asset register`} fyStartMonth={month} />
</LoadState>
