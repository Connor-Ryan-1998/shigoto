<script lang="ts">
	// ExpenseEditDialog edits a stored expense through PATCH /expenses/{id},
	// reusing the shared split form. Every save sends the full header and
	// all lines (the server replaces lines wholesale). A bank-matched
	// expense's split must keep the matched total, which the form enforces
	// with lineAmountCents and the server re-checks (409 otherwise).
	import { api, ApiError } from '../../api';
	import Dialog from '../../components/Dialog.svelte';
	import ExpenseForm, { type Category, type NewExpense, type SimpleOption } from './ExpenseForm.svelte';
	import type { Expense } from './expenses';

	let {
		open = $bindable(false),
		org,
		expense,
		categories,
		suppliers = [],
		properties,
		projects,
		onsaved
	}: {
		open?: boolean;
		org: string;
		expense: Expense;
		categories: Category[];
		suppliers?: SimpleOption[];
		properties?: SimpleOption[];
		projects?: SimpleOption[];
		onsaved: (saved: Expense, warnings: string[]) => void;
	} = $props();

	let busy = $state(false);
	let uploading = $state(false);
	let error = $state('');
	let seq = 0;
	$effect(() => { org; expense.id; open; return () => { seq++; busy = false; uploading = false; error = ''; }; });

	const initial = $derived<NewExpense>({
		spent_on: expense.spent_on,
		description: expense.description,
		supplier_contact_id: expense.supplier_contact_id,
		receipt_file_id: expense.receipt_file_id,
		lines: expense.lines.map((l) => ({
			category_id: l.category_id, amount: l.amount, gst_code: l.gst_code,
			property_id: l.property_id, project_id: l.project_id
		}))
	});

	async function save(form: NewExpense) {
		if (busy || uploading || !open) return;
		const token = seq;
		busy = true; error = '';
		try {
			const body = {
				spent_on: form.spent_on,
				description: form.description,
				supplier_contact_id: form.supplier_contact_id ?? null,
				...(form.receipt_file_id !== undefined ? { receipt_file_id: form.receipt_file_id } : {}),
				lines: form.lines
			};
			const result = await api<Expense & { warnings?: string[] }>('PATCH', `/api/v1/orgs/${org}/expenses/${expense.id}`, body);
			if (token !== seq) return;
			const { warnings = [], ...saved } = result;
			busy = false;
			open = false;
			onsaved(saved, warnings);
		} catch (e) {
			if (token === seq) error = e instanceof ApiError ? e.message : 'Could not save expense.';
		} finally {
			if (token === seq) busy = false;
		}
	}

	async function uploadReceipt(file: File) {
		const token = seq;
		if (busy || uploading || !open) throw new Error('Expense editor is no longer available.');
		uploading = true;
		try {
			const body = new FormData(); body.append('file', file);
			const result = await api<{ id: number }>('POST', `/api/v1/orgs/${org}/files`, body);
			if (token !== seq) throw new Error('Expense editor has changed.');
			return result.id;
		} finally { if (token === seq) uploading = false; }
	}
</script>

<Dialog bind:open title="Edit expense" busy={busy || uploading}>
	{#snippet children({ close })}
	{#if open}
		{#key expense.id}
			<ExpenseForm
				{initial}
				lineDate={expense.spent_on}
				lineAmountCents={expense.bank_line_id ? expense.total : undefined}
				{categories} {suppliers} {properties} {projects}
				busy={busy}
				{error}
				onSubmit={save}
				onReceiptUpload={uploadReceipt}
				oncancel={close}
			/>
		{/key}
	{/if}
	{/snippet}
</Dialog>
