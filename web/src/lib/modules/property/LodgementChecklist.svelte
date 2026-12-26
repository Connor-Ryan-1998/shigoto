<script lang="ts" module>
	export type CheckItem = { id: number; label: string; date?: string; amount?: number; property_id?: number; link?: string };
	export type CheckResult = {
		check: string;
		title: string;
		severity: 'blocker' | 'warning';
		status: 'pass' | 'fail' | 'unavailable';
		count: number;
		items: CheckItem[];
		link?: string;
	};
	export type Checklist = { fy: number; from: string; to: string; checks: CheckResult[] };
</script>

<script lang="ts">
	// LodgementChecklist shows the org-wide pre-lodgement checklist for one
	// financial year: what is still unresolved before rental figures go to
	// the accountant. It only reads; every fix happens on the linked screen.
	import { api, ApiError } from '../../api';
	import { money } from '../../format';
	import LoadState from '../../components/LoadState.svelte';

	// version: bump it to re-run the checks (e.g. after labels change).
	let { org, fy, version = 0 }: { org: string; fy: string; version?: number } = $props();

	let data = $state<Checklist | null>(null);
	let loadedKey = $state('');
	let error = $state('');
	let seq = 0;
	const key = $derived(`${org}:${fy}`);

	async function load(slug: string, year: string) {
		const token = ++seq;
		const scope = `${slug}:${year}`;
		error = '';
		try {
			const result = await api<Checklist>('GET', `/api/v1/orgs/${slug}/rental-reports/checklist?fy=${encodeURIComponent(year)}`);
			if (token !== seq || scope !== key) return;
			data = result; loadedKey = scope;
		} catch (e) {
			if (token === seq && scope === key) error = e instanceof ApiError ? e.message : 'Could not load the checklist.';
		}
	}
	$effect(() => { version; if (org && fy) load(org, fy); return () => { seq++; }; });

	const failing = $derived(data?.checks.filter((c) => c.status === 'fail') ?? []);
	const blockers = $derived(failing.filter((c) => c.severity === 'blocker').length);
	const warnings = $derived(failing.length - blockers);
	const unavailable = $derived(data?.checks.filter((c) => c.status === 'unavailable').length ?? 0);
	const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;
	const href = (path: string) => `/${org}${path}`;
</script>

<LoadState loading={loadedKey !== key} {error} loadingLabel="Checking the year…" onretry={() => load(org, fy)}>
	{#if data}
		{#if failing.length === 0 && unavailable > 0}
			<p role="status" class="alert alert-info alert-soft mb-3">The checks that ran found nothing for FY{data.fy}; {plural(unavailable, 'check')} need reconciliation switched on.</p>
		{:else if failing.length === 0}
			<p role="status" class="alert alert-success alert-soft mb-3">Nothing left to resolve for FY{data.fy}.</p>
		{:else}
			<p role="status" class="alert alert-warning alert-soft mb-3">{plural(blockers, 'blocker')}, {plural(warnings, 'warning')} to resolve</p>
		{/if}
		<div class="overflow-x-auto">
			<table class="table table-sm">
				<caption class="sr-only">Pre-lodgement checks for FY{data.fy}</caption>
				<thead><tr><th scope="col">Check</th><th scope="col">Status</th><th scope="col" class="text-right">Count</th><th scope="col">Records</th></tr></thead>
				<tbody>
					{#each data.checks as c (c.check)}
						<tr>
							<th scope="row" class="font-normal">{c.title}</th>
							<td>
								{#if c.status === 'pass'}<span class="badge badge-success badge-soft">Done</span>
								{:else if c.status === 'unavailable'}<span class="text-base-content/70">Not available (reconciliation off)</span>
								{:else if c.severity === 'blocker'}<span class="badge badge-error badge-soft">Blocker</span>
								{:else}<span class="badge badge-warning badge-soft">Warning</span>{/if}
							</td>
							<td class="text-right tabular-nums">{c.status === 'fail' ? c.count : ''}</td>
							<td>
								{#if c.status === 'fail'}
									{#if c.check === 'unexplained_days'}<p class="mb-1 max-w-prose text-base-content/70">Costs for these days are claimed in full. If a property was not available to rent, record an owner stay at 100% on its page.</p>{/if}
									<ul class="flex flex-col gap-1">
										{#each c.items as it, i (i)}
											<li>
												{#if it.link}<a class="link" href={href(it.link)}>{it.label}{it.date ? ` ${it.date}` : ''}</a>{:else}{it.label}{it.date ? ` ${it.date}` : ''}{/if}
												{#if it.amount !== undefined}<span class="tabular-nums text-base-content/70"> {money(it.amount)}</span>{/if}
											</li>
										{/each}
									</ul>
									{#if c.link}<a class="link link-primary" href={href(c.link)}>Review {c.count}</a>
									{:else if c.count > c.items.length}<span class="text-base-content/70">and {c.count - c.items.length} more</span>{/if}
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</LoadState>
