<script lang="ts">
	// ComplianceReports shows a scheme's latest compliance reports, worst
	// first, with status counts; each report links to its PDF at fileUrl.
	// Presentation only: the staff card and the strata member portal load
	// the data themselves.
	import DataTable from '../../../components/DataTable.svelte';
	import DateText from '../../../components/DateText.svelte';
	import StatusBadge from '../../../components/StatusBadge.svelte';
	import { COMPLIANCE_STATUS, strataDocTypeLabel, type ComplianceReport, type ComplianceStatus } from '../types';

	let { reports, fileUrl }: { reports: ComplianceReport[]; fileUrl: (documentId: number) => string } = $props();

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
	<a class="link" href={fileUrl(r.document_id)} data-sveltekit-reload>{strataDocTypeLabel(r.doc_type)}</a>
	<p class="text-sm text-base-content/70">{r.title}</p>
{/snippet}
{#snippet datedCell(r: ComplianceReport)}<DateText iso={r.document_date} />{/snippet}
{#snippet validCell(r: ComplianceReport)}<DateText iso={r.valid_until} />{/snippet}
{#snippet statusCell(r: ComplianceReport)}<StatusBadge status={COMPLIANCE_STATUS[r.status].label} tone={COMPLIANCE_STATUS[r.status].tone} />{/snippet}

{#if counts.length}
	<div class="mb-2 flex flex-wrap gap-2">
		{#each counts as c (c.s)}<StatusBadge status={countLabel(c.s, c.n)} tone={COMPLIANCE_STATUS[c.s].tone} />{/each}
	</div>
{/if}
<DataTable caption="Strata compliance reports" {columns} rows={reports} rowKey={(r) => r.doc_type} />
