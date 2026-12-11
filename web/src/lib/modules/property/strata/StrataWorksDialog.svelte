<script lang="ts">
	// StrataWorksDialog records a completed replacement or major repair of a
	// register item; the server rolls the item's next due year forward by its
	// life. It also lists earlier works, which can be deleted (the next due
	// year is then left for the treasurer to correct).
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import { date, money, parseCents } from '../../../format';
	import Dialog from '../../../components/Dialog.svelte';
	import Field from '../../../components/Field.svelte';
	import Button from '../../../components/Button.svelte';
	import type { StrataAsset, StrataAssetWork } from './sinkingFund';

	let {
		open = $bindable(false),
		org,
		schemeId,
		asset,
		onsaved
	}: {
		open?: boolean;
		org: string;
		schemeId: number;
		asset: StrataAsset;
		onsaved: () => void;
	} = $props();

	let completedOn = $state('');
	let actualCost = $state('');
	let note = $state('');
	let works = $state<StrataAssetWork[] | null>(null);
	let error = $state('');
	let busy = $state(false);
	let seq = 0;
	const base = $derived(`/api/v1/orgs/${org}/strata-schemes/${schemeId}/assets/${asset.id}/works`);
	$effect(() => { org; schemeId; asset.id; open; return () => { seq++; }; });

	$effect(() => {
		if (open) untrack(() => { completedOn = ''; actualCost = ''; note = ''; error = ''; busy = false; works = null; loadWorks(); });
	});

	async function loadWorks() {
		const token = seq;
		try {
			const result = await api<StrataAssetWork[]>('GET', base);
			if (token === seq) works = result;
		} catch (e) {
			if (token === seq) error = e instanceof ApiError ? e.message : 'Could not load earlier works.';
		}
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy || !open) return;
		const cents = actualCost.trim() === '' ? 0 : parseCents(actualCost);
		if (cents === null) {
			error = 'Enter the actual cost in dollars, with up to two decimal places.';
			return;
		}
		const token = seq;
		busy = true; error = '';
		try {
			await api('POST', base, { completed_on: completedOn, actual_cost: cents, note });
			if (token !== seq || !open) return;
			open = false;
			onsaved();
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not record the works.';
		} finally {
			if (token === seq) busy = false;
		}
	}

	async function remove(w: StrataAssetWork) {
		if (busy || !window.confirm(`Delete the works completed ${date(w.completed_on)}? The next due year is not changed.`)) return;
		const token = seq;
		busy = true; error = '';
		try {
			await api('DELETE', `${base}/${w.id}`);
			if (token !== seq) return;
			works = works?.filter((x) => x.id !== w.id) ?? null;
			onsaved();
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not delete the works.';
		} finally {
			if (token === seq) busy = false;
		}
	}
</script>

<Dialog bind:open title={`Record works: ${asset.description}`} {busy}>
	{#snippet children({ close })}
	{#if open}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<p class="text-sm text-base-content/70">Recording works moves the next due year to the completion's financial year plus {asset.life_years} years.</p>
			<fieldset disabled={busy} class="grid gap-3 sm:grid-cols-2">
				<Field label="Completed on" id="works-date">
					<input class="input w-full" id="works-date" type="date" bind:value={completedOn} required />
				</Field>
				<Field label="Actual cost ($)" id="works-cost">
					<input class="input w-full" id="works-cost" inputmode="decimal" bind:value={actualCost} />
				</Field>
				<div class="sm:col-span-2">
					<Field label="Note" id="works-note"><input class="input w-full" id="works-note" bind:value={note} /></Field>
				</div>
			</fieldset>
			<section aria-labelledby="works-history" class="rounded-box border border-base-300 p-3">
				<h3 id="works-history" class="mb-2 font-semibold">Earlier works</h3>
				{#if works === null}
					<p role="status" class="text-sm">Loading earlier works…</p>
				{:else}
					{#each works as w (w.id)}
						<div class="flex flex-wrap items-center gap-2 py-1">
							<span>{date(w.completed_on)}</span>
							<span class="tabular-nums">{money(w.actual_cost)}</span>
							{#if w.note}<span class="text-base-content/70">{w.note}</span>{/if}
							<Button variant="secondary" size="sm" disabled={busy} onclick={() => remove(w)}>Delete works {date(w.completed_on)}</Button>
						</div>
					{:else}
						<p class="text-sm text-base-content/70">No works recorded yet.</p>
					{/each}
				{/if}
			</section>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Record works'}</Button>
			</div>
		</form>
	{/if}
	{/snippet}
</Dialog>
