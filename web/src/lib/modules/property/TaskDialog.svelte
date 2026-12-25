<script lang="ts">
	// Adds a task to a work item, or edits one.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../api';
	import Dialog from '../../components/Dialog.svelte';
	import Field from '../../components/Field.svelte';
	import Button from '../../components/Button.svelte';
	import { TASK_STATUS_LABEL, type TaskStatus, type WorkTask } from './maintenance';

	let { open = $bindable(false), org, ticketId, task = null, onsaved }: { open?: boolean; org: string; ticketId: number; task?: WorkTask | null; onsaved: () => void } = $props();

	let title = $state('');
	let details = $state('');
	let due = $state('');
	let status = $state<TaskStatus>('todo');
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		if (open) untrack(() => {
			title = task?.title ?? '';
			details = task?.details ?? '';
			due = task?.due_on ?? '';
			status = task?.status ?? 'todo';
			error = '';
		});
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true; error = '';
		const base = `/api/v1/orgs/${org}/maintenance/${ticketId}/tasks`;
		const body = { title, details, due_on: due || null, status };
		try {
			if (task) await api('PUT', `${base}/${task.id}`, body);
			else await api('POST', base, body);
			open = false;
			onsaved();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Could not save the task.';
		} finally {
			busy = false;
		}
	}
</script>

<Dialog bind:open title={task ? 'Edit task' : 'Add task'} {busy}>
	{#snippet children({ close })}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<fieldset disabled={busy} class="grid gap-3">
				<Field label="Title" id="task-title"><input class="input w-full" id="task-title" maxlength="120" bind:value={title} required /></Field>
				<Field label="Details (optional)" id="task-details"><textarea class="textarea w-full" id="task-details" rows="3" maxlength="4000" bind:value={details}></textarea></Field>
				<Field label="Due date (optional)" id="task-due"><input class="input w-full" id="task-due" type="date" bind:value={due} /></Field>
				<Field label="Status" id="task-status">
					<select class="select w-full" id="task-status" bind:value={status}>
						{#each Object.entries(TASK_STATUS_LABEL) as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
				</Field>
			</fieldset>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Save task'}</Button>
			</div>
		</form>
	{/snippet}
</Dialog>
