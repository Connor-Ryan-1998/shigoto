<script lang="ts">
	// ForecastSettingsDialog sets a scheme's forecast assumptions: the fund's
	// opening balance, cost inflation, interest and tax, horizon, minimum
	// balance and levy method. Adopted levies are kept as they are.
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import { parseBasisPoints, parseCents, todayLocal } from '../../../format';
	import Dialog from '../../../components/Dialog.svelte';
	import Field from '../../../components/Field.svelte';
	import Button from '../../../components/Button.svelte';
	import { centsInput } from '../types';
	import { DEFAULT_FY_START_MONTH, MONTHS, type ForecastResponse, type ForecastSettings, type LevyMethod } from './sinkingFund';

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
		settings: ForecastSettings | null;
		onsaved: (r: ForecastResponse) => void;
	} = $props();

	const bpInput = (bp: number) => (bp / 100).toString();

	let month = $state('');
	let opening = $state('');
	let asAt = $state('');
	let inflation = $state('');
	let interest = $state('');
	let tax = $state('');
	let horizon = $state('');
	let floor = $state('');
	let method = $state<LevyMethod>('smooth');
	let error = $state('');
	let busy = $state(false);
	let seq = 0;
	$effect(() => { org; schemeId; open; return () => { seq++; }; });

	$effect(() => {
		if (open) untrack(seed);
	});
	function seed() {
		error = ''; busy = false;
		month = String(settings?.fy_start_month ?? DEFAULT_FY_START_MONTH);
		opening = settings ? centsInput(settings.opening_balance) : '';
		asAt = settings?.opening_as_at ?? todayLocal();
		inflation = bpInput(settings?.inflation_bp ?? 350);
		interest = bpInput(settings?.interest_bp ?? 200);
		tax = bpInput(settings?.tax_bp ?? 3000);
		horizon = String(settings?.horizon_years ?? 15);
		floor = centsInput(settings?.floor ?? 0);
		method = settings?.levy_method ?? 'smooth';
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy || !open) return;
		const openingCents = parseCents(opening);
		const floorCents = parseCents(floor);
		const rates = [parseBasisPoints(inflation), parseBasisPoints(interest), parseBasisPoints(tax)];
		if (openingCents === null || floorCents === null) {
			error = 'Enter the balances in dollars, with up to two decimal places.';
			return;
		}
		if (rates.some((r) => r === null)) {
			error = 'Enter each rate as a percentage from 0 to 100, with up to two decimal places.';
			return;
		}
		const [inflationBP, interestBP, taxBP] = rates as number[];
		const body: ForecastSettings = {
			fy_start_month: Number(month), opening_balance: openingCents, opening_as_at: asAt, inflation_bp: inflationBP,
			interest_bp: interestBP, tax_bp: taxBP, horizon_years: Number(horizon), floor: floorCents, levy_method: method,
			overrides: settings?.overrides ?? []
		};
		const token = seq;
		busy = true; error = '';
		try {
			const saved = await api<ForecastResponse>('PUT', `/api/v1/orgs/${org}/strata-schemes/${schemeId}/forecast`, body);
			if (token !== seq || !open) return;
			open = false;
			onsaved(saved);
		} catch (err) {
			if (token === seq) error = err instanceof ApiError ? err.message : 'Could not save the settings.';
		} finally {
			if (token === seq) busy = false;
		}
	}
</script>

<Dialog bind:open title={settings ? 'Forecast assumptions' : 'Set up forecast'} {busy}>
	{#snippet children({ close })}
	{#if open}
		<form class="flex flex-col gap-3" onsubmit={submit}>
			{#if error}<p class="alert alert-error alert-soft" role="alert">{error}</p>{/if}
			<fieldset disabled={busy} class="grid gap-3 sm:grid-cols-2">
				<Field label="Opening balance ($)" id="fc-opening" hint="The sinking fund's balance on the date below.">
					<input class="input w-full" id="fc-opening" inputmode="decimal" bind:value={opening} required />
				</Field>
				<Field label="Balance as at" id="fc-as-at" hint="Year 1 is the financial year containing this date.">
					<input class="input w-full" id="fc-as-at" type="date" bind:value={asAt} required />
				</Field>
				<Field label="FY starts in" id="fc-month" hint="Check the scheme's financial statements.">
					<select class="select w-full" id="fc-month" bind:value={month}>
						{#each MONTHS as m, i (m)}<option value={String(i + 1)}>{m}</option>{/each}
					</select>
				</Field>
				<Field label="Forecast years" id="fc-horizon">
					<select class="select w-full" id="fc-horizon" bind:value={horizon}>
						{#each Array.from({ length: 21 }, (_, i) => i + 10) as y (y)}<option value={String(y)}>{y} years</option>{/each}
					</select>
				</Field>
				<Field label="Building cost inflation (%)" id="fc-inflation">
					<input class="input w-full" id="fc-inflation" inputmode="decimal" bind:value={inflation} required />
				</Field>
				<Field label="Interest rate (%)" id="fc-interest" hint="On the fund's bank deposits.">
					<input class="input w-full" id="fc-interest" inputmode="decimal" bind:value={interest} required />
				</Field>
				<Field label="Tax on interest (%)" id="fc-tax">
					<input class="input w-full" id="fc-tax" inputmode="decimal" bind:value={tax} required />
				</Field>
				<Field label="Minimum balance ($)" id="fc-floor" hint="The check fails a year whose closing balance is below this.">
					<input class="input w-full" id="fc-floor" inputmode="decimal" bind:value={floor} required />
				</Field>
			</fieldset>
			<fieldset disabled={busy} class="fieldset rounded-box border border-base-300 p-3">
				<legend class="fieldset-legend">Levy method</legend>
				<div>
					<label class="flex items-center gap-2 font-medium">
						<input class="radio radio-sm" type="radio" name="fc-method" value="smooth" aria-describedby="fc-smooth-hint" bind:group={method} />
						Smooth, inflation-linked
					</label>
					<p id="fc-smooth-hint" class="ml-7 text-sm text-base-content/70">The lowest levy, rising with inflation, that keeps every year at or above the minimum.</p>
				</div>
				<div>
					<label class="flex items-center gap-2 font-medium">
						<input class="radio radio-sm" type="radio" name="fc-method" value="accrual" aria-describedby="fc-accrual-hint" bind:group={method} />
						Per-item accrual
					</label>
					<p id="fc-accrual-hint" class="ml-7 text-sm text-base-content/70">Each item's next inflated cost spread over its life, less expected net interest.</p>
				</div>
				<p class="text-sm text-base-content/70">Adopted levies always override the method for their year.</p>
			</fieldset>
			<div class="modal-action">
				<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
				<Button type="submit" {busy}>{busy ? 'Saving…' : 'Save settings'}</Button>
			</div>
		</form>
	{/if}
	{/snippet}
</Dialog>
