<script lang="ts">
	// Staff add work to a property: a repair (e.g. phoned in) or any other
	// type, which can be shared with residents when the property is strata.
	import { api, ApiError } from '../../api';
	import Dialog from '../../components/Dialog.svelte';
	import Field from '../../components/Field.svelte';
	import Button from '../../components/Button.svelte';
	import { CATEGORY_OPTIONS, STRATA_HINT, URGENCY_LABEL, WORK_TYPE_LABEL, type Ticket, type WorkType } from './maintenance';

	let { open = $bindable(false), org, propertyId, inStrata = false, oncreated }: { open?: boolean; org: string; propertyId: string; inStrata?: boolean; oncreated: (t: Ticket) => void } = $props();

	let workType = $state<WorkType>('repair');
	let strata = $state(false);
	let title = $state('');
	let description = $state('');
	let category = $state('plumbing');
	let urgency = $state('routine');
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		if (open) { workType = 'repair'; strata = false; title = ''; description = ''; category = 'plumbing'; urgency = 'routine'; error = ''; }
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true; error = '';
		try {
			const t = await api<Ticket>('POST', `/api/v1/orgs/${org}/properties/${propertyId}/maintenance`, {
				work_type: workType, title, description, urgency,
				...(workType === 'repair' ? { category } : { strata: inStrata && strata })
			});
			open = false;
			oncreated(t);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Could not create the work.';
		} finally {
			busy = false;
		}
	}
</script>

<Dialog bind:open title="New work" {busy}>
	{#snippet children({ close })}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<fieldset disabled={busy} class="grid gap-3">
				<Field label="Work type" id="ticket-work-type">
					<select class="select w-full" id="ticket-work-type" bind:value={workType}>
						{#each Object.entries(WORK_TYPE_LABEL) as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
				</Field>
				<Field label="Title" id="ticket-title"><input class="input w-full" id="ticket-title" maxlength="120" bind:value={title} required /></Field>
				<Field label="Description" id="ticket-description"><textarea class="textarea w-full" id="ticket-description" rows="4" maxlength="4000" bind:value={description} required></textarea></Field>
				{#if workType === 'repair'}
					<Field label="Category" id="ticket-category">
						<select class="select w-full" id="ticket-category" bind:value={category}>
							{#each CATEGORY_OPTIONS as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
						</select>
					</Field>
				{/if}
				<Field label="Urgency" id="ticket-urgency">
					<select class="select w-full" id="ticket-urgency" bind:value={urgency}>
						{#each Object.entries(URGENCY_LABEL) as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
				</Field>
				{#if workType !== 'repair' && inStrata}
					<Field label="Share with strata residents" id="ticket-strata" hint={STRATA_HINT}>
						<input class="checkbox" id="ticket-strata" type="checkbox" bind:checked={strata} />
					</Field>
				{/if}
			</fieldset>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Create'}</Button>
			</div>
		</form>
	{/snippet}
</Dialog>
