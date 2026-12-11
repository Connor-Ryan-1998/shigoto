<script lang="ts">
	// The scheme's sinking fund asset register: every capital item the fund
	// saves for, with its life, next due year and today's replacement cost.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../../lib/api';
	import { date, money, todayLocal } from '../../../../../../lib/format';
	import { session } from '../../../../../../lib/session.svelte';
	import Button from '../../../../../../lib/components/Button.svelte';
	import LoadState from '../../../../../../lib/components/LoadState.svelte';
	import StatusBadge from '../../../../../../lib/components/StatusBadge.svelte';
	import StrataAssetDialog from '../../../../../../lib/modules/property/strata/StrataAssetDialog.svelte';
	import StrataWorksDialog from '../../../../../../lib/modules/property/strata/StrataWorksDialog.svelte';
	import {
		DEFAULT_FY_START_MONTH, fyLabel, yearOne, type ForecastResponse, type StrataAsset
	} from '../../../../../../lib/modules/property/strata/sinkingFund';
	import type { StrataScheme } from '../../../../../../lib/modules/property/types';

	const org = $derived(page.params.org ?? '');
	const id = $derived(page.params.id ?? '');
	const scope = $derived(`${org}/${id}`);
	const member = $derived(session.currentOrg?.slug === org ? session.currentOrg : null);
	const canRead = $derived(member?.perms.includes('property_read') ?? false);
	const canWrite = $derived(member?.perms.includes('property_write') ?? false);
	const strataHref = $derived(`/${org}/properties/${id}/strata`);

	let scheme = $state<StrataScheme | null>(null);
	let assets = $state<StrataAsset[]>([]);
	let month = $state(DEFAULT_FY_START_MONTH);
	let firstYear = $state(0);
	let loaded = $state('');
	let error = $state('');
	let actionError = $state('');
	let busy = $state(false);
	let editorOpen = $state(false);
	let editing = $state<StrataAsset | null>(null);
	let worksOpen = $state(false);
	let worksAsset = $state<StrataAsset | null>(null);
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
				month = f.settings?.fy_start_month ?? DEFAULT_FY_START_MONTH;
				firstYear = yearOne(f.settings?.opening_as_at ?? todayLocal(), month);
			}
			scheme = sc;
			loaded = s;
		} catch (e) {
			if (token === seq && s === scope) error = e instanceof ApiError ? e.message : 'Could not load the asset register.';
		}
	}
	$effect(() => {
		scope; canRead;
		untrack(() => {
			loaded = ''; scheme = null; assets = []; actionError = ''; busy = false; editorOpen = false; worksOpen = false;
			if (canRead) load();
		});
		return () => { seq++; };
	});

	const total = $derived(assets.reduce((sum, a) => sum + a.replacement_cost, 0));

	function add() { editing = null; editorOpen = true; }
	function edit(a: StrataAsset) { editing = a; editorOpen = true; }
	function works(a: StrataAsset) { worksAsset = a; worksOpen = true; }

	async function remove(a: StrataAsset) {
		if (!scheme || busy || !window.confirm(`Delete ${a.description} and its works history?`)) return;
		const token = seq;
		busy = true; actionError = '';
		let deleted = false;
		try {
			await api('DELETE', `/api/v1/orgs/${org}/strata-schemes/${scheme.id}/assets/${a.id}`);
			deleted = true;
		} catch (e) {
			if (token === seq) actionError = e instanceof ApiError ? e.message : `Could not delete ${a.description}.`;
		} finally {
			// Clear before refreshing: load() starts a new view token.
			if (token === seq) busy = false;
		}
		if (deleted && token === seq) load();
	}
</script>

{#if !canRead}
	<p role="alert">You do not have permission to view properties.</p>
{:else}
	<div class="mb-4 flex flex-wrap items-center gap-3">
		<div>
			<a class="link link-hover text-sm" href={strataHref}>Back to strata</a>
			<h2 class="text-xl font-bold">Asset register</h2>
			{#if scheme}<p class="text-base-content/70">{scheme.name}{scheme.cts_number ? ` · CTS ${scheme.cts_number}` : ''}</p>{/if}
		</div>
		{#if canWrite && scheme?.is_treasurer}
			<div class="ml-auto flex flex-wrap gap-2">
				<a class="btn btn-outline" href={`${strataHref}/forecast`}>Sinking fund forecast</a>
				<Button disabled={loaded !== scope || busy} onclick={add}>Add asset</Button>
			</div>
		{:else if scheme?.is_treasurer}
			<a class="btn btn-outline ml-auto" href={`${strataHref}/forecast`}>Sinking fund forecast</a>
		{/if}
	</div>
	<LoadState loading={loaded !== scope} {error} empty={false} loadingLabel="Loading the asset register…" onretry={load}>
		{#if !scheme}
			<p class="text-base-content/70">This property is not part of a strata scheme.</p>
		{:else if !scheme.is_treasurer}
			<p class="text-base-content/70">The asset register is only available where the organisation is treasurer.</p>
		{:else if assets.length === 0}
			<p class="text-base-content/70">No assets in the register yet.</p>
		{:else}
			{#if actionError}<p role="alert" class="alert alert-error alert-soft mb-3">{actionError}</p>{/if}
			<p class="mb-3 text-sm text-base-content/70">Replacement costs are today's prices including GST. The forecast inflates them to each due year.</p>
			<div class="overflow-x-auto rounded-box border border-base-300 bg-base-100">
				<table class="table">
					<caption class="sr-only">{scheme.name} asset register</caption>
					<thead>
						<tr>
							<th class="text-right">No.</th><th>Location</th><th>Work type</th><th>Description</th>
							<th class="text-right">Life</th><th>Next due</th><th class="text-right">Replacement cost</th>
							{#if canWrite}<th><span class="sr-only">Actions</span></th>{/if}
						</tr>
					</thead>
					<tbody>
						{#each assets as a, i (a.id)}
							<tr>
								<td class="text-right tabular-nums">{i + 1}</td>
								<td>{a.location}</td>
								<td>{a.work_type}</td>
								<td>
									{a.description}
									{#if a.notes}<p class="text-sm text-base-content/70 whitespace-pre-wrap">{a.notes}</p>{/if}
								</td>
								<td class="text-right tabular-nums">{a.life_years} yrs</td>
								<td>
									<span class="whitespace-nowrap">{fyLabel(a.next_due_fy, month)}</span>
									{#if a.overdue}<StatusBadge status="Overdue" tone="warning" />{/if}
								</td>
								<td class="text-right tabular-nums">
									{money(a.replacement_cost)}
									<p class="text-xs text-base-content/60">as at {date(a.cost_updated_on)}</p>
								</td>
								{#if canWrite}
									<td>
										<div class="flex flex-wrap justify-end gap-1">
											<Button variant="secondary" size="sm" disabled={busy} onclick={() => edit(a)}>Edit{' '}<span class="sr-only">{a.description}</span></Button>
											<Button variant="secondary" size="sm" disabled={busy} onclick={() => works(a)}>Record works{' '}<span class="sr-only">{a.description}</span></Button>
											<Button variant="danger" size="sm" disabled={busy} onclick={() => remove(a)}>Delete{' '}<span class="sr-only">{a.description}</span></Button>
										</div>
									</td>
								{/if}
							</tr>
						{/each}
					</tbody>
					<tfoot>
						<tr>
							<th colspan="6" scope="row" class="text-right">Total replacement cost</th>
							<td class="text-right font-semibold tabular-nums">{money(total)}</td>
							{#if canWrite}<td></td>{/if}
						</tr>
					</tfoot>
				</table>
			</div>
		{/if}
	</LoadState>
	{#if canWrite && scheme?.is_treasurer}
		<StrataAssetDialog bind:open={editorOpen} {org} schemeId={scheme.id} asset={editing} fyStartMonth={month} yearOne={firstYear} onsaved={load} />
		{#if worksAsset}
			<StrataWorksDialog bind:open={worksOpen} {org} schemeId={scheme.id} asset={worksAsset} onsaved={load} />
		{/if}
	{/if}
{/if}
