<script lang="ts">
	// One piece of strata work, read-only: its tasks and the notes staff
	// chose to share.
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../../../../lib/api';
	import DateText from '../../../../../../lib/components/DateText.svelte';
	import LoadState from '../../../../../../lib/components/LoadState.svelte';
	import PageHeader from '../../../../../../lib/components/PageHeader.svelte';
	import StatusBadge from '../../../../../../lib/components/StatusBadge.svelte';
	import { STATUS_LABEL, STATUS_TONE, TASK_STATUS_LABEL, TASK_STATUS_TONE, WORK_TYPE_LABEL } from '../../../../../../lib/modules/property/maintenance';
	import { portalStrataBase, type PortalNote, type PortalWorkDetail } from '../../../../../../lib/modules/property/portalStrata';

	const org = $derived(page.params.org ?? '');
	const id = $derived(page.params.id ?? '');
	const url = $derived(`${portalStrataBase(org)}/work/${id}`);
	let work = $state<PortalWorkDetail | null>(null);
	let error = $state('');
	let seq = 0;

	async function load() {
		const s = ++seq;
		error = '';
		try {
			const w = await api<PortalWorkDetail>('GET', url);
			if (s === seq) work = w;
		} catch (e) {
			if (s === seq) error = e instanceof ApiError ? e.message : 'Something went wrong.';
		}
	}
	$effect(() => { url; untrack(() => { work = null; load(); }); return () => { seq++; }; });
</script>

{#snippet noteList(notes: PortalNote[], label: string)}
	<ul class="mt-2 grid gap-2" aria-label={label}>
		{#each notes as n (n.id)}
			<li class="border-l-2 border-base-300 pl-3">
				<p class="whitespace-pre-line">{n.body}</p>
				<p class="text-sm text-base-content/70">{new Date(n.created_at).toLocaleDateString()}</p>
			</li>
		{/each}
	</ul>
{/snippet}

<PageHeader title={work?.title ?? 'Work'} back={{ href: `/portal/${org}/strata/work`, label: 'Back to work' }} />
<LoadState loading={work === null} {error} loadingLabel="Loading work…" onretry={load}>
	{#if work}
		<div class="grid max-w-5xl gap-6">
			<section class="card card-border bg-base-100 p-4" aria-label="Summary">
				<div class="flex flex-wrap items-center gap-2">
					<span>{WORK_TYPE_LABEL[work.work_type]}</span>
					<StatusBadge status={STATUS_LABEL[work.status]} tone={STATUS_TONE[work.status]} />
				</div>
				<p class="mt-2 whitespace-pre-line">{work.description}</p>
			</section>
			<section class="card card-border bg-base-100 p-4" aria-labelledby="work-tasks">
				<h2 id="work-tasks" class="mb-2 text-lg font-bold">Tasks</h2>
				{#if work.tasks.length === 0}
					<p class="text-base-content/70">No tasks yet</p>
				{:else}
					<ul class="grid gap-4">
						{#each work.tasks as k (k.id)}
							<li>
								<div class="flex flex-wrap items-center gap-2">
									<h3 class="font-semibold">{k.title}</h3>
									<StatusBadge status={TASK_STATUS_LABEL[k.status]} tone={TASK_STATUS_TONE[k.status]} />
									{#if k.due_on}<span class="text-sm">Due <DateText iso={k.due_on} /></span>{/if}
									{#if k.overdue}<StatusBadge status="Overdue" tone="danger" />{/if}
								</div>
								{#if k.details}<p class="mt-1 whitespace-pre-line">{k.details}</p>{/if}
								{#if k.notes.length}{@render noteList(k.notes, `Notes on ${k.title}`)}{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</section>
			{#if work.notes.length}
				<section class="card card-border bg-base-100 p-4" aria-labelledby="work-notes">
					<h2 id="work-notes" class="text-lg font-bold">Notes</h2>
					{@render noteList(work.notes, 'Notes')}
				</section>
			{/if}
		</div>
	{/if}
</LoadState>
