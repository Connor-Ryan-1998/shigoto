<script lang="ts">
	// OwnerStayDialog records when the owner lived in a property, or
	// edits/deletes a stay when `stay` is set (a full PUT). onsaved gets the
	// saved stay, or null after a delete.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../api';
	import { parseBasisPoints, percent } from '../../format';
	import Dialog from '../../components/Dialog.svelte';
	import Field from '../../components/Field.svelte';
	import Button from '../../components/Button.svelte';
	import type { OwnerStay } from './use';

	let {
		open = $bindable(false),
		org,
		propertyId,
		stay = null,
		onsaved
	}: {
		open?: boolean;
		org: string;
		propertyId: number;
		stay?: OwnerStay | null;
		onsaved: (saved: OwnerStay | null) => void;
	} = $props();

	let start = $state('');
	let end = $state('');
	let share = $state('');
	let notes = $state('');
	let error = $state('');
	let busy = $state(false);
	let seq = 0;
	$effect(() => { org; propertyId; open; return () => { seq++; }; });

	$effect(() => {
		if (open) untrack(seed);
	});
	function seed() {
		error = ''; busy = false;
		start = stay?.start_date ?? '';
		end = stay?.end_date ?? '';
		share = stay ? percent(stay.use_bp).replace('%', '') : '';
		notes = stay?.notes ?? '';
	}

	const base = $derived(`/api/v1/orgs/${org}/properties/${propertyId}/owner-stays`);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy || !open) return;
		const useBP = parseBasisPoints(share);
		if (!useBP) {
			error = 'Enter the share you used as a percentage above 0, up to 100.';
			return;
		}
		if (start && end && end < start) {
			error = 'The date you moved out must not be before the date you moved in.';
			return;
		}
		const body = { start_date: start, end_date: end || null, use_bp: useBP, notes };
		const token = seq;
		busy = true; error = '';
		try {
			const saved = stay
				? await api<OwnerStay>('PUT', `${base}/${stay.id}`, body)
				: await api<OwnerStay>('POST', base, body);
			if (token !== seq || !open) return;
			open = false;
			onsaved(saved);
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not save the stay.';
		} finally {
			if (token === seq) busy = false;
		}
	}

	async function remove() {
		if (!stay || busy || !window.confirm('Delete this stay?')) return;
		const token = seq;
		busy = true; error = '';
		try {
			await api('DELETE', `${base}/${stay.id}`);
			if (token !== seq) return;
			open = false;
			onsaved(null);
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not delete the stay.';
		} finally {
			if (token === seq) busy = false;
		}
	}
</script>

<Dialog bind:open title={stay ? 'Edit owner stay' : 'New owner stay'} {busy}>
	{#snippet children({ close })}
	{#if open}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<fieldset disabled={busy} class="grid gap-3 sm:grid-cols-2">
				<Field label="Moved in" id="stay-start"><input class="input w-full" id="stay-start" type="date" bind:value={start} required /></Field>
				<Field label="Moved out (blank if still living there)" id="stay-end"><input class="input w-full" id="stay-end" type="date" bind:value={end} /></Field>
				<div class="sm:col-span-2">
					<Field label="Share of the home you used (%)" id="stay-share" hint="Usually based on floor area, plus your part of shared rooms. Check with your accountant.">
						<input class="input w-full" id="stay-share" inputmode="decimal" bind:value={share} required />
					</Field>
				</div>
				<div class="sm:col-span-2">
					<Field label="How you worked out the share" id="stay-notes"><textarea class="textarea w-full" id="stay-notes" rows="3" bind:value={notes}></textarea></Field>
				</div>
			</fieldset>
			<div class="modal-action">
				{#if stay}<Button variant="danger" disabled={busy} onclick={remove}>Delete stay</Button>{/if}
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Save stay'}</Button>
			</div>
		</form>
	{/if}
	{/snippet}
</Dialog>
