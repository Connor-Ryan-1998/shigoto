<script lang="ts">
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../lib/api';
	import { session } from '../../../lib/session.svelte';
	import { money, date } from '../../../lib/format';
	import PageHeader from '../../../lib/components/PageHeader.svelte';
	import Field from '../../../lib/components/Field.svelte';
	import FilterBar from '../../../lib/components/FilterBar.svelte';
	import LoadState from '../../../lib/components/LoadState.svelte';
	import DataTable from '../../../lib/components/DataTable.svelte';
	import type { Expense } from '../../../lib/modules/reconciliation/expenses';
	const org = $derived(page.params.org ?? '');
	const membership = $derived(session.currentOrg?.slug === org ? session.currentOrg : null);
	const canRead = $derived(session.modules.includes('reconciliation') && (membership?.perms.includes('reports_read') ?? false));
	const canWrite = $derived(canRead && (membership?.perms.includes('recon_write') ?? false));
	// The pre-lodgement checklist links here with from/to and the
	// missing_receipt/property_tagged filters in the URL.
	const initialQuery = untrack(() => page.url.searchParams);
	let from = $state(initialQuery.get('from') ?? '');
	let to = $state(initialQuery.get('to') ?? '');
	let missingReceipt = $state(initialQuery.get('missing_receipt') === 'true');
	let propertyTagged = $state(initialQuery.get('property_tagged') === 'true');
	const filterNote = $derived(missingReceipt && propertyTagged ? 'Showing property expenses with no receipt.' : missingReceipt ? 'Showing expenses with no receipt.' : propertyTagged ? 'Showing property expenses.' : '');
	let expenses = $state<Expense[]>([]);
	let suppliers = $state<{ id: number; name: string }[]>([]);
	let loadedKey = $state('');
	let error = $state('');
	let seq = 0;
	const key = $derived(`${org}:${from}:${to}:${missingReceipt}:${propertyTagged}`);
	async function load(slug: string, start: string, end: string, noReceipt: boolean, tagged: boolean) {
		const token = ++seq;
		const scope = `${slug}:${start}:${end}:${noReceipt}:${tagged}`;
		error = '';
		if (start && end && start > end) { error = 'From must not be after To.'; return; }
		const params = new URLSearchParams();
		if (start) params.set('from', start);
		if (end) params.set('to', end);
		if (noReceipt) params.set('missing_receipt', 'true');
		if (tagged) params.set('property_tagged', 'true');
		try {
			// shortcut: existing API is unpaginated; add server pagination when date-filtered ledgers outgrow it.
			const result = await api<Expense[]>('GET', `/api/v1/orgs/${slug}/expenses${params.size ? `?${params}` : ''}`);
			if (token !== seq || scope !== key || !canRead) return;
			expenses = result; loadedKey = scope;
		} catch (e) { if (token === seq && scope === key) error = e instanceof ApiError ? e.message : 'Could not load expenses.'; }
	}
	$effect(() => { if (canRead && org) load(org, from, to, missingReceipt, propertyTagged); return () => { seq++; }; });
	$effect(() => {
		const slug = org;
		let active = true;
		suppliers = [];
		if (canRead && membership?.perms.includes('invoices_read')) api<typeof suppliers>('GET', `/api/v1/orgs/${slug}/contacts?kind=supplier`).then((result) => { if (active && slug === org) suppliers = result; }).catch(() => {});
		return () => { active = false; };
	});
</script>

<PageHeader title="Expenses">{#snippet actions()}{#if canWrite}<a class="btn btn-primary" href={`/${org}/expenses/new`}>New expense</a>{/if}{/snippet}</PageHeader>
{#snippet descriptionCell(expense: Expense)}<a class="link link-primary" href={`/${org}/expenses/${expense.id}`}>{expense.description}</a>{/snippet}
{#snippet dateCell(expense: Expense)}{date(expense.spent_on)}{/snippet}
{#snippet totalCell(expense: Expense)}{money(expense.total)}{/snippet}
{#snippet supplierCell(expense: Expense)}{expense.supplier_contact_id ? suppliers.find((s) => s.id === expense.supplier_contact_id)?.name ?? `Supplier #${expense.supplier_contact_id}` : 'No supplier'}{/snippet}
{#snippet statusCell(expense: Expense)}{expense.bank_line_id ? 'Matched to bank' : 'Not matched to bank'}{/snippet}
{#if !canRead}<p role="alert">Expenses are unavailable for this organisation.</p>
{:else}
	<FilterBar>
		<Field label="From" id="expenses-from"><input class="input" id="expenses-from" type="date" bind:value={from} /></Field>
		<Field label="To" id="expenses-to"><input class="input" id="expenses-to" type="date" bind:value={to} /></Field>
	</FilterBar>
	{#if filterNote}
		<p role="status" class="alert alert-info alert-soft mb-3">{filterNote} <button type="button" class="btn btn-sm btn-ghost" onclick={() => { missingReceipt = false; propertyTagged = false; }}>Show all expenses</button></p>
	{/if}
	<LoadState loading={loadedKey !== key} {error} empty={expenses.length === 0} emptyTitle="No expenses found." loadingLabel="Loading expenses…" onretry={() => load(org, from, to, missingReceipt, propertyTagged)}>
		<DataTable columns={[{ key: 'spent_on', label: 'Spent on', cell: dateCell }, { key: 'description', label: 'Description', cell: descriptionCell }, { key: 'supplier', label: 'Supplier', cell: supplierCell }, { key: 'total', label: 'Total', cell: totalCell, align: 'right' }, { key: 'status', label: 'Bank match', cell: statusCell }]} rows={expenses} rowKey={(expense) => expense.id} />
	</LoadState>
{/if}
