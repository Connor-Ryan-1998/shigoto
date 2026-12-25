<script lang="ts">
	// The scheme's shared work, across every property the org has in it.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import DateText from '../../../components/DateText.svelte';
	import LoadState from '../../../components/LoadState.svelte';
	import StatusBadge from '../../../components/StatusBadge.svelte';
	import { STATUS_LABEL, STATUS_TONE, WORK_TYPE_LABEL, isOpen, type WorkItem } from '../maintenance';
	import type { StrataScheme } from '../types';

	let { org, scheme }: { org: string; scheme: StrataScheme } = $props();
	const url = $derived(`/api/v1/orgs/${org}/strata-schemes/${scheme.id}/work`);
	let items = $state<WorkItem[] | null>(null);
	let error = $state('');
	let seq = 0;

	async function load() {
		const token = ++seq;
		error = '';
		try {
			const list = await api<WorkItem[]>('GET', url);
			if (token === seq) items = list.filter(isOpen);
		} catch (e) {
			if (token === seq) error = e instanceof ApiError ? e.message : 'Could not load work.';
		}
	}
	$effect(() => { url; untrack(() => { items = null; load(); }); return () => { seq++; }; });
</script>

<section class="card card-border bg-base-100 p-4" aria-labelledby="strata-work">
	<h3 id="strata-work" class="text-lg font-bold">Work</h3>
	<p class="mb-2 text-sm text-base-content/70">Open work shared with residents. Add it on a property's Work tab.</p>
	<LoadState loading={items === null} {error} loadingLabel="Loading work…" onretry={load}>
		{#if items?.length}
			<ul class="flex flex-col gap-2">
				{#each items as t (t.id)}
					<li class="flex flex-wrap items-center gap-2">
						<a class="link link-primary" href={`/${org}/properties/${t.property_id}/maintenance/${t.id}`}>{t.title}</a>
						<span class="text-sm text-base-content/70">{WORK_TYPE_LABEL[t.work_type]} · {t.property_address}</span>
						<StatusBadge status={STATUS_LABEL[t.status]} tone={STATUS_TONE[t.status]} />
						{#if t.next_due_on}<span class="text-sm">Next due <DateText iso={t.next_due_on} /></span>{/if}
						{#if t.overdue}<StatusBadge status="Overdue" tone="danger" />{/if}
					</li>
				{/each}
			</ul>
		{:else}
			<p class="text-base-content/70">No open strata work</p>
		{/if}
	</LoadState>
</section>
