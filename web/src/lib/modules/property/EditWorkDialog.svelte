<script lang="ts">
	// Edits a work item other than a repair. Status only moves while the
	// item is open; a closed one can still be corrected or hidden.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../api';
	import Dialog from '../../components/Dialog.svelte';
	import Field from '../../components/Field.svelte';
	import Button from '../../components/Button.svelte';
	import { STRATA_HINT, URGENCY_LABEL, WORK_TYPE_LABEL, isOpen, type WorkItem } from './maintenance';

	let { open = $bindable(false), org, item, inStrata = false, onsaved }: { open?: boolean; org: string; item: WorkItem; inStrata?: boolean; onsaved: () => void } = $props();

	const types = Object.entries(WORK_TYPE_LABEL).filter(([v]) => v !== 'repair');
	let form = $state({ work_type: 'planned', title: '', description: '', urgency: 'routine', status: 'open', strata: false });
	// The scheme the item was shared with when the editor opened: the server
	// refuses the save if that has changed since.
	let seen: number | null = null;
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		if (open) untrack(() => {
			form = { work_type: item.work_type, title: item.title, description: item.description, urgency: item.urgency, status: item.status, strata: item.strata_scheme !== null };
			seen = item.strata_scheme?.id ?? null;
			error = '';
		});
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true; error = '';
		try {
			await api('PUT', `/api/v1/orgs/${org}/maintenance/${item.id}`, { ...form, seen_scheme_id: seen });
			open = false;
			onsaved();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}
</script>

<Dialog bind:open title="Edit work" {busy}>
	{#snippet children({ close })}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<fieldset disabled={busy} class="grid gap-3">
				<Field label="Work type" id="work-type">
					<select class="select w-full" id="work-type" bind:value={form.work_type}>
						{#each types as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
				</Field>
				<Field label="Title" id="work-title"><input class="input w-full" id="work-title" maxlength="120" bind:value={form.title} required /></Field>
				<Field label="Description" id="work-description"><textarea class="textarea w-full" id="work-description" rows="4" maxlength="4000" bind:value={form.description} required></textarea></Field>
				<Field label="Urgency" id="work-urgency">
					<select class="select w-full" id="work-urgency" bind:value={form.urgency}>
						{#each Object.entries(URGENCY_LABEL) as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
				</Field>
				{#if isOpen(item)}
					<Field label="Status" id="work-status">
						<select class="select w-full" id="work-status" bind:value={form.status}>
							<option value="open">Open</option>
							<option value="in_progress">In progress</option>
						</select>
					</Field>
				{/if}
				{#if inStrata || item.strata_scheme}
					<Field label="Share with strata residents" id="work-strata"
						hint={item.strata_scheme && !form.strata ? 'Residents will lose access, and every shared note becomes staff-only.' : STRATA_HINT}>
						<input class="checkbox" id="work-strata" type="checkbox" bind:checked={form.strata} />
					</Field>
				{/if}
			</fieldset>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Save work'}</Button>
			</div>
		</form>
	{/snippet}
</Dialog>
