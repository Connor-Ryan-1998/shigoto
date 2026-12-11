<script lang="ts">
	// CompliancePanel states the server's cash-adequacy result: whether the
	// fund stays at or above the minimum balance through the current year and
	// the nine after it, and which years fail.
	import { money } from '../../../format';
	import type { Compliance, ForecastYear } from './sinkingFund';

	let { compliance, years, floor }: { compliance: Compliance; years: ForecastYear[]; floor: number } = $props();

	const inWindow = $derived(years.filter((y) => y.in_window));
	const label = (fy: number) => years.find((y) => y.fy === fy)?.label ?? String(fy);
	const failing = $derived(years.filter((y) => y.in_window && y.below_floor));
	const headingId = $props.id();
</script>

<section aria-labelledby={headingId} class="grid gap-2">
	<h3 id={headingId} class="sr-only">Compliance</h3>
	{#if compliance.pass}
		<div class="alert alert-success alert-soft items-start" role="status">
			<div>
				<p class="font-semibold">Meets the 10-year funding test</p>
				<p>The fund stays at or above {money(floor)} every year from {inWindow[0]?.label} to {inWindow.at(-1)?.label}.</p>
			</div>
		</div>
	{:else}
		<div class="alert alert-error alert-soft items-start" role="alert">
			<div>
				<p class="font-semibold">Does not meet the 10-year funding test</p>
				<p>The balance first falls below {money(floor)} in {label(compliance.first_failing_fy)}.</p>
				<ul aria-label="Years below the minimum balance" class="mt-1 list-disc pl-5">
					{#each failing as y (y.fy)}<li>{y.label}: {money(y.closing)}</li>{/each}
				</ul>
			</div>
		</div>
	{/if}
	{#if compliance.later_failures.length}
		<p class="alert alert-warning alert-soft">After the 10-year window the balance falls below the minimum in {compliance.later_failures.map(label).join(', ')}.</p>
	{/if}
	<p class="text-sm text-base-content/70">Cash-adequacy check: assumes the register is complete and costs are current. Not legal advice.</p>
</section>
