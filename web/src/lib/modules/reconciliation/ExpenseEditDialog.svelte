<script lang="ts">
	// ExpenseEditDialog edits a stored expense through PATCH /expenses/{id},
	// reusing the shared split form. A save sends only the fields that
	// changed, and the lines only when the split changed: replacing lines
	// recalculates their GST under today's settings, so an unrelated edit
	// must never touch them. A bank-matched expense's split must keep the
	// matched total, which the form enforces with lineAmountCents and the
	// server re-checks (409 otherwise).
	import { api, ApiError } from '../../api';
	import Dialog from '../../components/Dialog.svelte';
	import ExpenseForm, { type Category, type NewExpense, type NewExpenseLine, type SimpleOption } from './ExpenseForm.svelte';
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
	// dirty is set by any form change, including adding or removing a split
	// line (which fires no native input event the Dialog could see).
	let dirty = $state(false);
	let seq = 0;
	$effect(() => { org; expense.id; open; return () => { seq++; busy = false; uploading = false; error = ''; dirty = false; }; });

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

	// asSubmitted is a stored line in the shape ExpenseForm submits it: the
	// GST code only when it overrides the category default, and the
	// property/project only when set, in the form's key order.
	function asSubmitted(l: Expense['lines'][number]): NewExpenseLine {
		const line: NewExpenseLine = { category_id: l.category_id, amount: l.amount };
		const fallback = categories.find((c) => c.id === l.category_id)?.default_gst_code;
		if (l.gst_code && l.gst_code !== fallback) line.gst_code = l.gst_code;
		if (l.property_id !== undefined) line.property_id = l.property_id;
		if (l.project_id !== undefined) line.project_id = l.project_id;
		return line;
	}

	function changes(form: NewExpense): Record<string, unknown> {
		const body: Record<string, unknown> = {};
		if (form.spent_on !== expense.spent_on) body.spent_on = form.spent_on;
		if (form.description !== expense.description) body.description = form.description;
		if ((form.supplier_contact_id ?? null) !== (expense.supplier_contact_id ?? null)) body.supplier_contact_id = form.supplier_contact_id ?? null;
		if (form.receipt_file_id !== undefined && form.receipt_file_id !== expense.receipt_file_id) body.receipt_file_id = form.receipt_file_id;
		if (JSON.stringify(form.lines) !== JSON.stringify(expense.lines.map(asSubmitted))) body.lines = form.lines;
		return body;
	}

	async function save(form: NewExpense) {
		if (busy || uploading || !open) return;
		const body = changes(form);
		if (Object.keys(body).length === 0) { dirty = false; open = false; return; }
		const token = seq;
		busy = true; error = '';
		try {
			const result = await api<Expense & { warnings?: string[] }>('PATCH', `/api/v1/orgs/${org}/expenses/${expense.id}`, body);
			if (token !== seq) return;
			const { warnings = [], ...saved } = result;
			busy = false;
			dirty = false;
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

<Dialog bind:open title="Edit expense" busy={busy || uploading} {dirty}>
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
				onchange={() => { dirty = true; }}
				oncancel={close}
			/>
		{/key}
	{/if}
	{/snippet}
</Dialog>
