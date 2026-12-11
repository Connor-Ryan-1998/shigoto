<script lang="ts">
	// StrataAssetDialog adds an item to a scheme's sinking fund register, or
	// edits one when `asset` is set. Costs are today's replacement cost
	// including GST; the server inflates them in the forecast.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import { parseCents } from '../../../format';
	import Dialog from '../../../components/Dialog.svelte';
	import Field from '../../../components/Field.svelte';
	import Button from '../../../components/Button.svelte';
	import { centsInput } from '../types';
	import { fyLabel, LOCATIONS, WORK_TYPES, type StrataAsset } from './sinkingFund';

	let {
		open = $bindable(false),
		org,
		schemeId,
		asset = null,
		fyStartMonth,
		yearOne,
		onsaved
	}: {
		open?: boolean;
		org: string;
		schemeId: number;
		asset?: StrataAsset | null;
		fyStartMonth: number;
		yearOne: number;
		onsaved: () => void;
	} = $props();

	let location = $state('');
	let workType = $state('');
	let description = $state('');
	let life = $state('');
	let nextDue = $state('');
	let cost = $state('');
	let notes = $state('');
	let error = $state('');
	let busy = $state(false);
	let seq = 0;
	$effect(() => { org; schemeId; open; return () => { seq++; }; });

	$effect(() => {
		if (open) untrack(seed);
	});
	function seed() {
		error = ''; busy = false;
		location = asset?.location ?? '';
		workType = asset?.work_type ?? '';
		description = asset?.description ?? '';
		life = asset ? String(asset.life_years) : '';
		nextDue = String(asset?.next_due_fy ?? yearOne);
		cost = centsInput(asset?.replacement_cost);
		notes = asset?.notes ?? '';
	}

	// Ten years back covers overdue items; forty ahead covers long lives.
	const years = $derived.by(() => {
		const from = Math.min(yearOne - 10, asset?.next_due_fy ?? yearOne);
		const to = Math.max(yearOne + 40, asset?.next_due_fy ?? yearOne);
		return Array.from({ length: to - from + 1 }, (_, i) => from + i);
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy || !open) return;
		const lifeYears = Number(life);
		if (!Number.isInteger(lifeYears) || lifeYears < 1 || lifeYears > 100) {
			error = 'Life must be a whole number of years from 1 to 100.';
			return;
		}
		const costCents = parseCents(cost);
		if (costCents === null) {
			error = 'Enter the replacement cost in dollars, with up to two decimal places.';
			return;
		}
		const body = { location, work_type: workType, description, life_years: lifeYears, next_due_fy: Number(nextDue),
			replacement_cost: costCents, notes };
		const base = `/api/v1/orgs/${org}/strata-schemes/${schemeId}/assets`;
		const token = seq;
		busy = true; error = '';
		try {
			if (asset) await api('PUT', `${base}/${asset.id}`, body);
			else await api('POST', base, body);
			if (token !== seq || !open) return;
			open = false;
			onsaved();
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not save the asset.';
		} finally {
			if (token === seq) busy = false;
		}
	}
</script>

<Dialog bind:open title={asset ? `Edit ${asset.description}` : 'Add asset'} {busy}>
	{#snippet children({ close })}
	{#if open}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<fieldset disabled={busy} class="grid gap-3 sm:grid-cols-2">
				<Field label="Location" id="asset-location">
					<input class="input w-full" id="asset-location" list="asset-locations" bind:value={location} required maxlength="200" />
				</Field>
				<Field label="Work type" id="asset-work-type">
					<input class="input w-full" id="asset-work-type" list="asset-work-types" bind:value={workType} required maxlength="200" />
				</Field>
				<div class="sm:col-span-2">
					<Field label="Description" id="asset-description">
						<input class="input w-full" id="asset-description" bind:value={description} required maxlength="200" />
					</Field>
				</div>
				<Field label="Life (years)" id="asset-life" hint="How often it needs replacing or major work.">
					<input class="input w-full" id="asset-life" inputmode="numeric" bind:value={life} required />
				</Field>
				<Field label="Next due" id="asset-next-due">
					<select class="select w-full" id="asset-next-due" bind:value={nextDue}>
						{#each years as y (y)}<option value={String(y)}>{fyLabel(y, fyStartMonth)}</option>{/each}
					</select>
				</Field>
				<Field label="Replacement cost ($)" id="asset-cost" hint="Today's cost including GST.">
					<input class="input w-full" id="asset-cost" inputmode="decimal" bind:value={cost} required />
				</Field>
				<div class="sm:col-span-2">
					<Field label="Notes" id="asset-notes"><textarea class="textarea w-full" id="asset-notes" bind:value={notes}></textarea></Field>
				</div>
			</fieldset>
			<datalist id="asset-locations">{#each LOCATIONS as l (l)}<option value={l}></option>{/each}</datalist>
			<datalist id="asset-work-types">{#each WORK_TYPES as w (w)}<option value={w}></option>{/each}</datalist>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Save asset'}</Button>
			</div>
		</form>
	{/if}
	{/snippet}
</Dialog>
