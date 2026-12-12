<script lang="ts">
	// NextAgmDialog sets or clears a strata scheme's next AGM date, which the
	// compliance card measures report expiry against.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import Dialog from '../../../components/Dialog.svelte';
	import Field from '../../../components/Field.svelte';
	import Button from '../../../components/Button.svelte';
	import type { StrataCompliance } from '../types';

	let {
		open = $bindable(false),
		org,
		schemeId,
		current,
		onsaved
	}: {
		open?: boolean;
		org: string;
		schemeId: number;
		current: string | null;
		onsaved: (c: StrataCompliance) => void;
	} = $props();

	let date = $state('');
	let error = $state('');
	let busy = $state(false);
	// seq invalidates an in-flight save when the scheme or open state really
	// changes, or the dialog goes away; a re-run with the same values (the
	// card refreshing around it) must not drop the save's response.
	let seq = 0;
	let scope = '';
	$effect(() => {
		const next = `${org}/${schemeId}/${open}`;
		if (next !== scope) { scope = next; seq++; }
	});
	$effect(() => () => { seq++; });

	$effect(() => {
		if (open) untrack(() => { error = ''; busy = false; date = current ?? ''; });
	});

	const dirty = $derived(date !== (current ?? ''));

	async function save(value: string | null) {
		if (busy || !open) return;
		const token = seq;
		busy = true; error = '';
		try {
			const saved = await api<StrataCompliance>('PUT', `/api/v1/orgs/${org}/strata-schemes/${schemeId}/next-agm`, { next_agm_date: value });
			if (token !== seq || !open) return;
			open = false;
			onsaved(saved);
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not save the AGM date.';
		} finally {
			if (token === seq) busy = false;
		}
	}

	function submit(e: SubmitEvent) {
		e.preventDefault();
		save(date);
	}
</script>

<Dialog bind:open title="Next AGM date" {busy} {dirty}>
	{#snippet children({ close })}
	{#if open}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<fieldset disabled={busy} class="grid gap-3">
				<Field label="Next AGM" id="strata-next-agm" hint="Reports expiring on or before this date are flagged for the agenda.">
					<input class="input w-full" id="strata-next-agm" type="date" bind:value={date} required />
				</Field>
			</fieldset>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				{#if current}<Button variant="secondary" disabled={busy} onclick={() => save(null)}>Clear date</Button>{/if}
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Save'}</Button>
			</div>
		</form>
	{/if}
	{/snippet}
</Dialog>
