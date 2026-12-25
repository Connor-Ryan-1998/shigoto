<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api, ApiError } from '../../../../../lib/api';
	import { session } from '../../../../../lib/session.svelte';
	import Button from '../../../../../lib/components/Button.svelte';
	import LoadState from '../../../../../lib/components/LoadState.svelte';
	import StatusBadge from '../../../../../lib/components/StatusBadge.svelte';
	import DateText from '../../../../../lib/components/DateText.svelte';
	import NewTicketDialog from '../../../../../lib/modules/property/NewTicketDialog.svelte';
	import { propertyHeader } from '../../../../../lib/modules/property/header.svelte';
	import { WORK_TYPE_LABEL, ENTRY_LABEL, ENTRY_TONE, STATUS_LABEL, STATUS_TONE, URGENCY_LABEL, URGENCY_TONE, visitWindow, type WorkItem, type Visit } from '../../../../../lib/modules/property/maintenance';

	const org = $derived(page.params.org ?? '');
	const id = $derived(page.params.id ?? '');
	const showAll = $derived(page.url?.searchParams.get('status') === 'all');
	const type = $derived(page.url?.searchParams.get('type') ?? '');
	const inStrata = $derived(propertyHeader.key === `${org}/${id}` && propertyHeader.strata);
	const member = $derived(session.currentOrg?.slug === org ? session.currentOrg : null);
	const canWrite = $derived(member?.perms.includes('property_write') ?? false);
	const base = $derived(`/${org}/properties/${id}/maintenance`);

	let tickets = $state<(WorkItem & { open_visit?: Visit | null })[]>([]);
	const shown = $derived(type ? tickets.filter((t) => t.work_type === type) : tickets);
	let loading = $state(true);
	let error = $state('');
	let creating = $state(false);
	let seq = 0;

	async function load() {
		const token = ++seq;
		loading = true; error = '';
		try {
			const list = await api<WorkItem[]>('GET', `/api/v1/orgs/${org}/properties/${id}/maintenance?status=${showAll ? 'all' : 'open'}`);
			if (token !== seq) return;
			tickets = list;
		} catch (e) {
			if (token === seq) error = e instanceof ApiError ? e.message : 'Could not load work.';
		} finally {
			if (token === seq) loading = false;
		}
	}
	$effect(() => { org; id; showAll; load(); return () => { seq++; }; });

	// listHref keeps both filters in the URL.
	function listHref(all: boolean, workType: string): string {
		const q = new URLSearchParams();
		if (all) q.set('status', 'all');
		if (workType) q.set('type', workType);
		const s = q.toString();
		return s ? `${base}?${s}` : base;
	}
</script>

<div class="mb-4 flex flex-wrap items-center gap-2">
	<div class="join" role="group" aria-label="Show">
		<a class={['btn join-item btn-sm', !showAll && 'btn-active']} href={listHref(false, type)} aria-current={!showAll ? 'page' : undefined}>Open</a>
		<a class={['btn join-item btn-sm', showAll && 'btn-active']} href={listHref(true, type)} aria-current={showAll ? 'page' : undefined}>All</a>
	</div>
	<label class="flex items-center gap-2 text-sm">
		Type
		<select class="select select-sm" value={type} onchange={(e) => goto(listHref(showAll, e.currentTarget.value))}>
			<option value="">All types</option>
			{#each Object.entries(WORK_TYPE_LABEL) as [v, l] (v)}<option value={v}>{l}</option>{/each}
		</select>
	</label>
	{#if canWrite}
		<div class="ml-auto"><Button onclick={() => (creating = true)}>New work</Button></div>
	{/if}
</div>

<LoadState {loading} {error} loadingLabel="Loading work…" onretry={load} empty={shown.length === 0} emptyTitle={type ? 'No matching work' : showAll ? 'No work yet' : 'No open work'}>
	<div class="overflow-x-auto">
		<table class="table">
			<thead><tr><th>Ref</th><th>Work</th><th>Urgency</th><th>Status</th><th>Next due</th><th>Visit</th><th>Raised</th></tr></thead>
			<tbody>
				{#each shown as t (t.id)}
					<tr>
						<td class="whitespace-nowrap">{t.ref}</td>
						<td><a class="link link-primary" href={`${base}/${t.id}`}>{t.title}</a><div class="text-sm text-base-content/70">{WORK_TYPE_LABEL[t.work_type] + (t.strata_scheme ? ' · Strata' : '')}</div>{#if t.supplier}<div class="text-sm text-base-content/70">{t.supplier.name}</div>{/if}</td>
						<td><StatusBadge status={URGENCY_LABEL[t.urgency]} tone={URGENCY_TONE[t.urgency]} /></td>
						<td><StatusBadge status={STATUS_LABEL[t.status]} tone={STATUS_TONE[t.status]} /></td>
						<td class="whitespace-nowrap">
							{#if t.next_due_on}
								<DateText iso={t.next_due_on} />
								{#if t.overdue}<StatusBadge status="Overdue" tone="danger" />{/if}
							{:else}<span class="text-base-content/70">—</span>{/if}
						</td>
						<td class="whitespace-nowrap">
							{#if t.open_visit}
								<div>{visitWindow(t.open_visit.starts_at, t.open_visit.ends_at)}</div>
								<StatusBadge status={ENTRY_LABEL[t.open_visit.entry_state]} tone={ENTRY_TONE[t.open_visit.entry_state]} />
							{:else}<span class="text-base-content/70">—</span>{/if}
						</td>
						<td class="whitespace-nowrap"><DateText iso={t.created_at.slice(0, 10)} /></td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</LoadState>

{#if canWrite}
	<NewTicketDialog bind:open={creating} {org} propertyId={id} {inStrata} oncreated={(t) => goto(`${base}/${t.id}`)} />
{/if}
