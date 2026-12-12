<script lang="ts">
	// A strata member's view of their scheme: compliance against the next
	// AGM and every uploaded document, read-only. The org does the actioning.
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '../../../../lib/api';
	import DataTable from '../../../../lib/components/DataTable.svelte';
	import DateText from '../../../../lib/components/DateText.svelte';
	import LoadState from '../../../../lib/components/LoadState.svelte';
	import PageHeader from '../../../../lib/components/PageHeader.svelte';
	import ComplianceReports from '../../../../lib/modules/property/strata/ComplianceReports.svelte';
	import { strataDocTypeLabel } from '../../../../lib/modules/property/types';
	import {
		portalStrataBase, portalStrataFileUrl, type PortalStrata, type PortalStrataDocument
	} from '../../../../lib/modules/property/portalStrata';

	const org = $derived(page.params.org ?? '');
	let strata = $state<PortalStrata | null>(null);
	let docs = $state<PortalStrataDocument[]>([]);
	let error = $state('');
	let seq = 0;
	onDestroy(() => { seq++; });

	async function load() {
		const s = ++seq;
		error = '';
		try {
			const base = portalStrataBase(org);
			const [summary, list] = await Promise.all([
				api<PortalStrata>('GET', base),
				api<PortalStrataDocument[]>('GET', `${base}/documents`)
			]);
			if (s !== seq) return;
			strata = summary;
			docs = list;
		} catch (e) {
			if (s === seq) error = e instanceof ApiError ? e.message : 'Something went wrong.';
		}
	}
	$effect(() => { if (org) load(); });

	const compliance = $derived(strata?.compliance ?? null);
	const columns = [
		{ key: 'title', label: 'Title', cell: titleCell },
		{ key: 'type', label: 'Type', cell: typeCell },
		{ key: 'date', label: 'Date', cell: dateCell },
		{ key: 'valid', label: 'Valid until', cell: validCell },
		{ key: 'pages', label: 'Pages', cell: pagesCell, align: 'right' as const }
	];
</script>

{#snippet titleCell(d: PortalStrataDocument)}<a class="link" href={portalStrataFileUrl(org, d.id)} data-sveltekit-reload>{d.title}</a>{/snippet}
{#snippet typeCell(d: PortalStrataDocument)}{strataDocTypeLabel(d.doc_type)}{/snippet}
{#snippet dateCell(d: PortalStrataDocument)}<DateText iso={d.document_date} />{/snippet}
{#snippet validCell(d: PortalStrataDocument)}{#if d.valid_until}<DateText iso={d.valid_until} />{:else}—{/if}{/snippet}
{#snippet pagesCell(d: PortalStrataDocument)}{d.page_count}{/snippet}

<LoadState loading={!strata} {error} loadingLabel="Loading your strata scheme…" onretry={load}>
	{#if strata && compliance}
		<PageHeader title={strata.name}>
			{#snippet heading()}
				<h1 class="m-0 text-3xl font-semibold tracking-tight">{strata?.name}</h1>
				{#if strata?.cts_number}<p class="text-base-content/70">CTS {strata.cts_number}</p>{/if}
			{/snippet}
		</PageHeader>
		<div class="grid max-w-5xl gap-6">
			<section class="card card-border bg-base-100 p-4" aria-labelledby="strata-compliance">
				<div class="mb-2 flex flex-wrap items-center justify-between gap-2">
					<h2 id="strata-compliance" class="text-lg font-bold">Compliance</h2>
					<div class="flex flex-wrap items-center gap-2 text-sm">
						{#if compliance.next_agm}
							<span>Next AGM</span>
							<strong><DateText iso={compliance.next_agm.date} /></strong>
							{#if compliance.next_agm.source === 'estimated'}<span class="text-base-content/70">(estimated from last AGM minutes)</span>{/if}
						{:else}
							<span class="text-base-content/70">Next AGM not set</span>
						{/if}
					</div>
				</div>
				{#if compliance.lapsed_agm_date}
					<p class="alert alert-info alert-soft mb-2"><span>The last set AGM date (<DateText iso={compliance.lapsed_agm_date} />) has passed.</span></p>
				{/if}
				{#if compliance.reports.length === 0}
					<p class="text-base-content/70">No compliance reports yet</p>
				{:else}
					<ComplianceReports reports={compliance.reports} fileUrl={(id) => portalStrataFileUrl(org, id)} />
				{/if}
			</section>
			<section class="card card-border bg-base-100 p-4" aria-labelledby="strata-documents">
				<h2 id="strata-documents" class="mb-2 text-lg font-bold">Documents</h2>
				{#if docs.length === 0}
					<p class="text-base-content/70">No documents yet</p>
				{:else}
					<DataTable caption="Strata documents" {columns} rows={docs} rowKey={(d) => d.id} />
				{/if}
			</section>
		</div>
	{/if}
</LoadState>
