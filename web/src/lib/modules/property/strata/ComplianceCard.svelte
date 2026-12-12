<script lang="ts">
	// ComplianceCard shows the latest uploaded report of each compliance
	// type for a strata scheme, worst first, against the next AGM; writers
	// can set the AGM date. It reloads whenever `refresh` changes.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import Button from '../../../components/Button.svelte';
	import DataTable from '../../../components/DataTable.svelte';
	import DateText from '../../../components/DateText.svelte';
	import LoadState from '../../../components/LoadState.svelte';
	import StatusBadge from '../../../components/StatusBadge.svelte';
	import NextAgmDialog from './NextAgmDialog.svelte';
	import { strataDocTypeLabel, type ComplianceReport, type ComplianceStatus, type StrataCompliance, type StrataScheme } from '../types';

	let { org, scheme, canWrite, refresh = 0 }: { org: string; scheme: StrataScheme; canWrite: boolean; refresh?: number } = $props();

	const schemeBase = $derived(`/api/v1/orgs/${org}/strata-schemes/${scheme.id}`);
	const url = $derived(`${schemeBase}/compliance`);
	const headingId = $derived(`strata-compliance-${org}-${scheme.id}`);

	let data = $state<StrataCompliance | null>(null);
	let loaded = $state('');
	let error = $state('');
	let refreshError = $state('');
	let editOpen = $state(false);
	let seq = 0;

	async function load(background = false) {
		const token = ++seq;
		const u = url;
		if (!background) error = '';
		try {
			const got = await api<StrataCompliance>('GET', u);
			if (token !== seq || u !== url) return;
			data = got;
			loaded = u;
			error = '';
			refreshError = '';
		} catch (e) {
			if (token !== seq || u !== url) return;
			const msg = e instanceof ApiError ? e.message : 'Could not load compliance.';
			// A failed refresh keeps the rows on screen but says they may be out of date.
			if (background && loaded === u) refreshError = msg;
			else error = msg;
		}
	}

	$effect(() => {
		url;
		untrack(() => { loaded = ''; data = null; refreshError = ''; load(); });
		return () => { seq++; };
	});

	let lastRefresh = untrack(() => refresh);
	$effect(() => {
		const r = refresh;
		untrack(() => {
			if (r !== lastRefresh) { lastRefresh = r; load(true); }
		});
	});

	function saved(c: StrataCompliance) {
		data = c;
		loaded = url;
		// A refresh may have read newer documents while the save was in
		// flight; reload so the snapshot never wins over fresher data.
		load(true);
	}

	const STATUS: Record<ComplianceStatus, { label: string; tone: 'danger' | 'warning' | 'success' }> = {
		expired: { label: 'Expired', tone: 'danger' },
		before_agm: { label: 'Before AGM', tone: 'warning' },
		current: { label: 'Current', tone: 'success' }
	};
	const reports = $derived(data?.reports ?? []);
	const counts = $derived(
		(['expired', 'before_agm', 'current'] as const)
			.map((s) => ({ s, n: reports.filter((r) => r.status === s).length }))
			.filter((c) => c.n > 0)
	);
	const countLabel = (s: ComplianceStatus, n: number) =>
		s === 'expired' ? `${n} expired` : s === 'before_agm' ? `${n} before AGM` : `${n} current`;

	const columns = [
		{ key: 'report', label: 'Report', cell: reportCell },
		{ key: 'dated', label: 'Dated', cell: datedCell },
		{ key: 'valid', label: 'Valid until', cell: validCell },
		{ key: 'status', label: 'Status', cell: statusCell }
	];
</script>

{#snippet reportCell(r: ComplianceReport)}
	<a class="link" href={`${schemeBase}/documents/${r.document_id}/file`} data-sveltekit-reload>{strataDocTypeLabel(r.doc_type)}</a>
	<p class="text-sm text-base-content/70">{r.title}</p>
{/snippet}
{#snippet datedCell(r: ComplianceReport)}<DateText iso={r.document_date} />{/snippet}
{#snippet validCell(r: ComplianceReport)}<DateText iso={r.valid_until} />{/snippet}
{#snippet statusCell(r: ComplianceReport)}<StatusBadge status={STATUS[r.status].label} tone={STATUS[r.status].tone} />{/snippet}

<section class="card card-border bg-base-100 p-4" aria-labelledby={headingId}>
	<div class="mb-2 flex flex-wrap items-center justify-between gap-2">
		<h3 id={headingId} class="text-lg font-bold">Compliance</h3>
		{#if data}
			<div class="flex flex-wrap items-center gap-2 text-sm">
				{#if data.next_agm}
					<span>Next AGM</span>
					<strong><DateText iso={data.next_agm.date} /></strong>
					{#if data.next_agm.source === 'estimated'}<span class="text-base-content/70">(estimated from last AGM minutes)</span>{/if}
				{:else}
					<span class="text-base-content/70">Next AGM not set</span>
				{/if}
				{#if canWrite}
					<Button size="sm" variant="secondary" onclick={() => (editOpen = true)}>
						<span aria-hidden="true">Edit</span><span class="sr-only">Edit next AGM date</span>
					</Button>
				{/if}
			</div>
		{/if}
	</div>
	{#if refreshError}
		<div class="alert alert-error alert-soft mb-2 flex flex-wrap items-center justify-between gap-2" role="alert">
			<span>{refreshError} These statuses may be out of date.</span>
			<Button size="sm" variant="secondary" onclick={() => load(true)}>
				<span aria-hidden="true">Retry</span><span class="sr-only">Retry compliance</span>
			</Button>
		</div>
	{/if}
	{#if data?.lapsed_agm_date}
		<p class="alert alert-warning alert-soft mb-2">
			<span>Last set AGM <DateText iso={data.lapsed_agm_date} /> has passed — set the next one.</span>
		</p>
	{/if}
	<LoadState loading={loaded !== url} {error} empty={reports.length === 0} loadingLabel="Loading compliance…"
		emptyTitle="No compliance reports yet"
		emptyDescription="Upload an insurance valuation, pool safety certificate, fire safety or other report from the Documents card."
		onretry={() => load()}>
		{#if counts.length}
			<div class="mb-2 flex flex-wrap gap-2">
				{#each counts as c (c.s)}<StatusBadge status={countLabel(c.s, c.n)} tone={STATUS[c.s].tone} />{/each}
			</div>
		{/if}
		<DataTable caption="Strata compliance reports" {columns} rows={reports} rowKey={(r) => r.doc_type} />
	</LoadState>
</section>

{#if canWrite}
	<NextAgmDialog bind:open={editOpen} {org} schemeId={scheme.id} current={data?.next_agm?.source === 'set' ? data.next_agm.date : null} onsaved={saved} />
{/if}
