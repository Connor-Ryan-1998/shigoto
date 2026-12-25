<script lang="ts">
	// A strata member's read-only list of their scheme's work.
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../../lib/api';
	import DataTable from '../../../../../lib/components/DataTable.svelte';
	import DateText from '../../../../../lib/components/DateText.svelte';
	import LoadState from '../../../../../lib/components/LoadState.svelte';
	import PageHeader from '../../../../../lib/components/PageHeader.svelte';
	import StatusBadge from '../../../../../lib/components/StatusBadge.svelte';
	import { STATUS_LABEL, STATUS_TONE, WORK_TYPE_LABEL } from '../../../../../lib/modules/property/maintenance';
	import { portalStrataBase, type PortalWork } from '../../../../../lib/modules/property/portalStrata';

	const org = $derived(page.params.org ?? '');
	let items = $state<PortalWork[] | null>(null);
	let error = $state('');
	let seq = 0;
	onDestroy(() => { seq++; });

	async function load() {
		const s = ++seq;
		error = '';
		try {
			const list = await api<PortalWork[]>('GET', `${portalStrataBase(org)}/work`);
			if (s === seq) items = list;
		} catch (e) {
			if (s === seq) error = e instanceof ApiError ? e.message : 'Something went wrong.';
		}
	}
	$effect(() => { if (org) load(); });

	const columns = [
		{ key: 'title', label: 'Work', cell: titleCell },
		{ key: 'type', label: 'Type', cell: typeCell },
		{ key: 'status', label: 'Status', cell: statusCell },
		{ key: 'tasks', label: 'Open tasks', cell: tasksCell, align: 'right' as const },
		{ key: 'due', label: 'Next due', cell: dueCell }
	];
</script>

{#snippet titleCell(w: PortalWork)}<a class="link" href={`/portal/${org}/strata/work/${w.id}`}>{w.title}</a>{/snippet}
{#snippet typeCell(w: PortalWork)}{WORK_TYPE_LABEL[w.work_type]}{/snippet}
{#snippet statusCell(w: PortalWork)}<StatusBadge status={STATUS_LABEL[w.status]} tone={STATUS_TONE[w.status]} />{/snippet}
{#snippet tasksCell(w: PortalWork)}{w.open_task_count}{/snippet}
{#snippet dueCell(w: PortalWork)}{#if w.next_due_on}<DateText iso={w.next_due_on} /> {#if w.overdue}<StatusBadge status="Overdue" tone="danger" />{/if}{:else}—{/if}{/snippet}

<PageHeader title="Work" />
<LoadState loading={items === null} {error} empty={items?.length === 0} loadingLabel="Loading work…" emptyTitle="No work to show yet" onretry={load}>
	<DataTable caption="Strata work" {columns} rows={items ?? []} rowKey={(w) => w.id} />
</LoadState>
