<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError } from '../../lib/api';
	import EmptyState from '../../lib/components/EmptyState.svelte';
	import Button from '../../lib/components/Button.svelte';
	import PageHeader from '../../lib/components/PageHeader.svelte';

	type PortalOrg = { slug: string; name: string; role: string };

	// Clients land on their hub, strata members on their scheme, tenants on
	// invoices.
	const LANDING: Record<string, string> = { client: 'hub', strata_member: 'strata' };
	const landing = (o: PortalOrg) => `/portal/${o.slug}/${LANDING[o.role] ?? 'invoices'}`;

	let status = $state<'loading' | 'error' | 'ready'>('loading');
	let errorMessage = $state('');
	let orgs = $state<PortalOrg[]>([]);
	let seq = 0;
	onDestroy(() => { seq++; });

	async function load() {
		const token = ++seq;
		status = 'loading';
		errorMessage = '';
		try {
			const result = await api<PortalOrg[]>('GET', '/api/v1/portal/orgs');
			if (token !== seq) return;
			// A single org skips the picker entirely - most portal users
			// belong to exactly one.
			if (result.length === 1) {
				goto(landing(result[0]));
				return;
			}
			orgs = result;
			status = 'ready';
		} catch (e) {
			if (token !== seq) return;
			errorMessage = e instanceof ApiError ? e.message : 'Something went wrong.';
			status = 'error';
		}
	}

	onMount(load);
</script>

<PageHeader title="Choose an organisation" />
{#if status === 'loading'}
	<p aria-live="polite">Loading…</p>
{:else if status === 'error'}
	<EmptyState title="Couldn't load your organisations" description={errorMessage}>
		{#snippet action()}
			<Button onclick={load}>Retry</Button>
		{/snippet}
	</EmptyState>
{:else if orgs.length === 0}
	<EmptyState title="No organisations yet" />
{:else}
	<ul class="menu w-full max-w-md rounded-box bg-base-100 shadow-sm">
		{#each orgs as org (org.slug)}
			<li><a href={landing(org)}>{org.name}</a></li>
		{/each}
	</ul>
{/if}
