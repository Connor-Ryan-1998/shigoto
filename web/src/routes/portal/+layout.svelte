<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { session } from '../../lib/session.svelte';
	import { theme } from '../../lib/theme.svelte';
	import { api } from '../../lib/api';
	import Icon from '../../lib/components/Icon.svelte';

	// The portal's own minimal shell - no staff nav, no org switcher, no
	// module registry: it only ever shows a tenant/client their own org's
	// invoices and (tenants only) rent, or a strata member their scheme. Kept entirely separate from
	// [org]/+layout.svelte so no staff navigation or data can ever render
	// here (global-constraints.md "Portal isolation").
	let { children } = $props();

	const org = $derived(page.params.org ?? '');
	const currentOrg = $derived(session.me?.orgs.find((o) => o.slug === org) ?? null);

	// A user can hold both a portal membership and a staff membership (e.g.
	// an owner who's also a tenant of their own property) - give them a way
	// back to their staff org without having to sign out of the portal
	// shell first. !o.portal is a staff org (the API omits `portal` for
	// owner/staff/bookkeeper memberships).
	const staffOrg = $derived(session.me?.orgs.find((o) => !o.portal) ?? null);

	// Strata members review one scheme: summary, work, register and forecast. The
	// longest matching link is the current one (Strata is a prefix of the rest).
	const strataLinks = $derived([
		[`/portal/${org}/strata`, 'Strata'],
		[`/portal/${org}/strata/work`, 'Work'],
		[`/portal/${org}/strata/assets`, 'Assets'],
		[`/portal/${org}/strata/forecast`, 'Forecast']
	] as const);
	const strataSection = $derived(
		strataLinks.map(([href]) => href).filter((href) => page.url.pathname === href || page.url.pathname.startsWith(`${href}/`)).at(-1) ?? ''
	);

	const themeIcon = $derived(
		theme.current === 'system' ? 'auto' : theme.current === 'light' ? 'sun' : 'moon'
	);

	const themeLabel = $derived(
		theme.current === 'system' ? 'Auto' : theme.current === 'light' ? 'Light' : 'Dark'
	);

	async function logout() {
		try {
			await api('POST', '/api/v1/auth/logout');
		} catch {
			// The session cookie may already be gone; the user wants out
			// regardless of whether the server call itself succeeded.
		} finally {
			session.clear();
			goto('/login');
		}
	}
</script>

<a href="#main-content" class="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-box focus:bg-base-100 focus:p-2">Skip to content</a>
<div class="flex min-h-screen flex-col bg-base-200 print:block print:bg-white">
	<header class="navbar flex-wrap gap-2 px-4 md:px-6 print:hidden">
		<span class="hidden pr-2 text-lg font-semibold tracking-tight min-[375px]:inline">{currentOrg?.name ?? 'Portal'}</span>
		{#if org}
			<nav aria-label="Portal" class="flex gap-1">
				{#if currentOrg?.role === 'client'}
					<a class={['btn btn-ghost btn-sm', page.url.pathname.startsWith(`/portal/${org}/hub`) && 'bg-primary/12 font-semibold text-primary']} href={`/portal/${org}/hub`} aria-current={page.url.pathname.startsWith(`/portal/${org}/hub`) ? 'page' : undefined}>Hub</a>
					<a class={['btn btn-ghost btn-sm', page.url.pathname.startsWith(`/portal/${org}/documents`) && 'bg-primary/12 font-semibold text-primary']} href={`/portal/${org}/documents`} aria-current={page.url.pathname.startsWith(`/portal/${org}/documents`) ? 'page' : undefined}>Documents</a>
				{/if}
				{#if currentOrg?.role === 'tenant' && session.modules.includes('property')}
					<a class={['btn btn-ghost btn-sm', page.url.pathname.startsWith(`/portal/${org}/rent`) && 'bg-primary/12 font-semibold text-primary']} href={`/portal/${org}/rent`} aria-current={page.url.pathname.startsWith(`/portal/${org}/rent`) ? 'page' : undefined}>Rent</a>
					<a class={['btn btn-ghost btn-sm', page.url.pathname.startsWith(`/portal/${org}/repairs`) && 'bg-primary/12 font-semibold text-primary']} href={`/portal/${org}/repairs`} aria-current={page.url.pathname.startsWith(`/portal/${org}/repairs`) ? 'page' : undefined}>Repairs</a>
				{/if}
				{#if currentOrg?.role === 'strata_member'}
					{#if session.modules.includes('property')}
						{#each strataLinks as [href, label] (href)}
							<a class={['btn btn-ghost btn-sm', strataSection === href && 'bg-primary/12 font-semibold text-primary']} {href} aria-current={strataSection === href ? 'page' : undefined}>{label}</a>
						{/each}
					{/if}
				{:else}
					<a class={['btn btn-ghost btn-sm', page.url.pathname.startsWith(`/portal/${org}/invoices`) && 'bg-primary/12 font-semibold text-primary']} href={`/portal/${org}/invoices`} aria-current={page.url.pathname.startsWith(`/portal/${org}/invoices`) ? 'page' : undefined}>Invoices</a>
				{/if}

			</nav>
		{/if}
		<div class="ml-auto flex flex-wrap items-center gap-2">
			{#if staffOrg}
				<a class="btn btn-ghost btn-sm" href={`/${staffOrg.slug}`}>Back to {staffOrg.name}</a>
			{/if}
			<button
				type="button"
				class="btn btn-ghost btn-sm btn-square"
				onclick={() => theme.cycle()}
				aria-label={`Theme: ${themeLabel} (click to change)`}
				title={`Theme: ${themeLabel}`}
			>
				<Icon name={themeIcon} />
			</button>
			<button type="button" class="btn btn-ghost btn-sm" onclick={logout}><Icon name="sign-out" />Sign out</button>
		</div>
	</header>

	<main id="main-content" class="min-w-0 flex-1 p-4 md:p-8">
		{#key org}
			{@render children()}
		{/key}
	</main>
</div>
