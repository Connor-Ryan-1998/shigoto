<script lang="ts">
	// LevyOverridesDialog records the levies a general meeting has adopted,
	// one per forecast year. A blank year is left to the levy method.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import { parseCents } from '../../../format';
	import Dialog from '../../../components/Dialog.svelte';
	import Field from '../../../components/Field.svelte';
	import Button from '../../../components/Button.svelte';
	import { centsInput } from '../types';
	import { fyLabel, yearOne, type ForecastResponse, type ForecastSettings } from './sinkingFund';

	let {
		open = $bindable(false),
		org,
		schemeId,
		settings,
		onsaved
	}: {
		open?: boolean;
		org: string;
		schemeId: number;
		settings: ForecastSettings;
		onsaved: (r: ForecastResponse) => void;
	} = $props();

	type Row = { fy: number; amount: string };
	let rows = $state<Row[]>([]);
	let error = $state('');
	let busy = $state(false);
	let seq = 0;
	$effect(() => { org; schemeId; open; return () => { seq++; }; });

	$effect(() => {
		if (open) untrack(seed);
	});
	function seed() {
		error = ''; busy = false;
		const first = yearOne(settings.opening_as_at, settings.fy_start_month);
		rows = Array.from({ length: settings.horizon_years }, (_, i) => {
			const fy = first + i;
			return { fy, amount: centsInput(settings.overrides.find((o) => o.fy === fy)?.amount) };
		});
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy || !open) return;
		const overrides: { fy: number; amount: number }[] = [];
		for (const r of rows) {
			if (r.amount.trim() === '') continue;
			const cents = parseCents(r.amount);
			if (cents === null) {
				error = `Enter the ${fyLabel(r.fy, settings.fy_start_month)} levy in dollars, with up to two decimal places.`;
				return;
			}
			overrides.push({ fy: r.fy, amount: cents });
		}
		// Keep adopted levies outside the current horizon untouched.
		const kept = settings.overrides.filter((o) => !rows.some((r) => r.fy === o.fy));
		const token = seq;
		busy = true; error = '';
		try {
			const saved = await api<ForecastResponse>('PUT', `/api/v1/orgs/${org}/strata-schemes/${schemeId}/forecast`,
				{ ...settings, overrides: [...kept, ...overrides].sort((a, b) => a.fy - b.fy) });
			if (token !== seq || !open) return;
			open = false;
			onsaved(saved);
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not save the levies.';
		} finally {
			if (token === seq) busy = false;
		}
	}
</script>

<Dialog bind:open title="Adopted levies" {busy}>
	{#snippet children({ close })}
	{#if open}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<p class="text-sm text-base-content/70">Enter each sinking fund levy a general meeting has adopted, including GST. Leave a year blank to use the suggested levy.</p>
			<fieldset disabled={busy} class="grid gap-3 sm:grid-cols-3">
				{#each rows as row (row.fy)}
					<Field label={`${fyLabel(row.fy, settings.fy_start_month)} levy ($)`} id={`levy-${row.fy}`}>
						<input class="input w-full" id={`levy-${row.fy}`} inputmode="decimal" bind:value={row.amount} />
					</Field>
				{/each}
			</fieldset>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Save levies'}</Button>
			</div>
		</form>
	{/if}
	{/snippet}
</Dialog>
