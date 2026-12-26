<script lang="ts">
	// UseSection shows how a property was used through a financial year and
	// manages the owner's stays in it. It loads on its own, so the details
	// form above it keeps unsaved edits when the year changes. A newly saved
	// settlement date changes the days owned, so it reloads then too.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../api';
	import { date, percent, todayLocal } from '../../format';
	import Field from '../../components/Field.svelte';
	import Button from '../../components/Button.svelte';
	import LoadState from '../../components/LoadState.svelte';
	import { currentFY, fyFromURL, fyLabel, fyOptions } from './fy';
	import OwnerStayDialog from './OwnerStayDialog.svelte';
	import UseTimeline from './UseTimeline.svelte';
	import type { OwnerStay, YearUse } from './use';

	let { org, propertyId, settlementDate, canWrite }: { org: string; propertyId: number; settlementDate: string | null; canWrite: boolean } = $props();

	const today = todayLocal();
	let fy = $state(untrack(() => String(fyFromURL(page.url, today))));
	// The checklist can link to a year older than the usual choices.
	const options = $derived.by(() => {
		const list = fyOptions(currentFY(today));
		return list.some((o) => o.value === fy) ? list : [...list, { value: fy, label: fyLabel(Number(fy)) }];
	});
	const base = $derived(`/api/v1/orgs/${org}/properties/${propertyId}`);
	const scope = $derived(`${org}/${propertyId}/${fy}`);
	const inputs = $derived(`${scope}/${settlementDate ?? ''}`);

	let use = $state<YearUse | null>(null);
	let stays = $state<OwnerStay[]>([]);
	let loaded = $state('');
	let error = $state('');
	let open = $state(false);
	let editing = $state<OwnerStay | null>(null);
	let seq = 0;

	async function load() {
		const token = ++seq;
		const s = scope;
		error = '';
		try {
			const [u, list] = await Promise.all([api<YearUse>('GET', `${base}/use?fy=${fy}`), api<OwnerStay[]>('GET', `${base}/owner-stays`)]);
			if (token !== seq || s !== scope) return;
			use = u; stays = list; loaded = s;
		} catch (e) {
			if (token === seq && s === scope) error = e instanceof ApiError ? e.message : 'Could not load how the property was used.';
		}
	}
	$effect(() => {
		inputs;
		untrack(load);
		return () => { seq++; };
	});

	// The list takes the change at once, so reopening a stay before the
	// refresh finishes can't start from, and save back, its old values.
	function changed(saved: OwnerStay | null) {
		const id = editing?.id;
		stays = saved && !id ? [saved, ...stays] : stays.flatMap((s) => (s.id !== id ? [s] : saved ? [saved] : []));
		load();
	}

	const period = (s: OwnerStay) => `${date(s.start_date)} – ${s.end_date ? date(s.end_date) : 'ongoing'}`;
</script>

<section class="mt-6" aria-labelledby="use-heading">
	<div class="mb-3 flex flex-wrap items-end gap-3">
		<h2 id="use-heading" class="text-lg font-bold">Use through the year</h2>
		<div class="ml-auto">
			<Field label="Financial year" id="use-fy">
				<select class="select" id="use-fy" bind:value={fy}>
					{#each options as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
				</select>
			</Field>
		</div>
	</div>
	<LoadState loading={loaded !== scope} {error} loadingLabel="Loading use…" onretry={load}>
		{#if use}
			<div class="rounded-box border border-base-300 bg-base-100 p-4"><UseTimeline {use} /></div>
			<div class="mt-4 mb-3 flex flex-wrap items-center gap-3">
				<h3 class="font-semibold">Owner stays</h3>
				{#if canWrite}<div class="ml-auto"><Button onclick={() => { editing = null; open = true; }}>Add stay</Button></div>{/if}
			</div>
			{#if stays.length === 0}
				<p class="text-base-content/70">No owner stays recorded. Add one for any time you lived here, so the tax reports claim only the rental share of costs.</p>
			{:else}
				<div class="overflow-x-auto rounded-box border border-base-300 bg-base-100">
					<table class="table">
						<caption class="sr-only">Owner stays</caption>
						<thead><tr><th scope="col">Period</th><th scope="col" class="text-right">Share used</th><th scope="col">How it was worked out</th><th scope="col"><span class="sr-only">Actions</span></th></tr></thead>
						<tbody>
							{#each stays as s (s.id)}
								<tr>
									<td>{period(s)}</td>
									<td class="text-right tabular-nums">{percent(s.use_bp)}</td>
									<td class="whitespace-pre-line">{s.notes || '—'}</td>
									<td>{#if canWrite}<Button variant="secondary" size="sm" onclick={() => { editing = s; open = true; }}>Edit <span class="sr-only">stay {period(s)}</span></Button>{/if}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		{/if}
	</LoadState>
	{#if canWrite}<OwnerStayDialog bind:open {org} {propertyId} stay={editing} onsaved={changed} />{/if}
</section>
