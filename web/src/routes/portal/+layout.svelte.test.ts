import { beforeEach, describe, expect, it, vi } from 'vitest';
import { setPage } from '../../lib/test/app.svelte';
import { createRawSnippet } from 'svelte';
import { render, screen } from '@testing-library/svelte';

import Layout from './+layout.svelte';
import { session } from '../../lib/session.svelte';

function childSnippet() {
	return createRawSnippet(() => ({ render: () => '<p data-testid="child"></p>' }));
}

function meWithOrgs(orgs: { slug: string; name: string; role: string; portal?: boolean }[]) {
	return {
		user: { id: 1, email: 'tenant@example.com', name: 'Tenant' },
		orgs: orgs.map((o) => ({ ...o, perms: [] }))
	};
}

beforeEach(() => {
	setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/invoices') });
	session.setModules(['property', 'timesheets', 'reconciliation']);
});

describe('portal layout', () => {
	it('gives strata members Strata, Work, Assets and Forecast and nothing else', () => {
		setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/strata/assets') });
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'strata_member', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.getByRole('link', { name: 'Strata' }).getAttribute('href')).toBe('/portal/acme/strata');
		expect(screen.getByRole('link', { name: 'Work' }).getAttribute('href')).toBe('/portal/acme/strata/work');
		expect(screen.getByRole('link', { name: 'Assets' }).getAttribute('aria-current')).toBe('page');
		expect(screen.getByRole('link', { name: 'Strata' }).getAttribute('aria-current')).toBeNull();
		expect(screen.getByRole('link', { name: 'Forecast' }).getAttribute('href')).toBe('/portal/acme/strata/forecast');
		for (const name of ['Invoices', 'Hub', 'Documents', 'Rent', 'Repairs']) {
			expect(screen.queryByRole('link', { name })).toBeNull();
		}
	});

	it('gives strata members no strata links without the property module', () => {
		session.setModules(['timesheets']);
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'strata_member', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.queryByRole('link', { name: 'Strata' })).toBeNull();
	});

	it('gives clients Hub, Documents and Invoices but no tenant links', () => {
		setPage({ params: { org: 'acme' }, url: new URL('http://localhost/portal/acme/hub') });
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'client', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.getByRole('link', { name: 'Hub' }).getAttribute('aria-current')).toBe('page');
		expect(screen.getByRole('link', { name: 'Documents' }).getAttribute('href')).toBe('/portal/acme/documents');
		expect(screen.getByRole('link', { name: 'Invoices' })).toBeTruthy();
		expect(screen.queryByRole('link', { name: 'Rent' })).toBeNull();
	});

	it('gives tenants no Hub', () => {
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.queryByRole('link', { name: 'Hub' })).toBeNull();
	});

	it('offers skip navigation and identifies the current portal section without staff links', () => {
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.getByRole('link', { name: 'Skip to content' }).getAttribute('href')).toBe('#main-content');
		expect(screen.getByRole('link', { name: 'Invoices' }).getAttribute('aria-current')).toBe('page');
		expect(screen.queryByRole('navigation', { name: 'Primary' })).toBeNull();
	});
	// Item 9: a user who holds both a portal membership and a staff
	// membership (e.g. an owner who's also a tenant of their own property)
	// needs a way back to their staff org without signing out of the portal
	// shell first.
	it('links back to the first staff org when the user also has one', () => {
		session.setMe(
			meWithOrgs([
				{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true },
				{ slug: 'beta', name: 'Beta Co', role: 'owner' }
			])
		);

		render(Layout, { children: childSnippet() });

		const link = screen.getByRole('link', { name: /Beta Co/ });
		expect(link.getAttribute('href')).toBe('/beta');
	});

	it('shows no staff-org link for a portal-only user', () => {
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true }]));

		render(Layout, { children: childSnippet() });

		expect(screen.queryByRole('link', { name: /Back to/ })).toBeNull();
	});

	it('offers Sign out and a labelled theme toggle', () => {
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.getByRole('button', { name: 'Sign out' })).toBeTruthy();
		expect(screen.getByRole('button', { name: /^Theme: / })).toBeTruthy();
		expect(screen.queryByRole('button', { name: 'Logout' })).toBeNull();
	});

	it('marks the current section by weight, not colour alone', () => {
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.getByRole('link', { name: 'Invoices' }).classList.contains('font-semibold')).toBe(true);
	});

	it('shows tenants a Rent tab and hides it from clients', () => {
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true }]));
		const { unmount } = render(Layout, { children: childSnippet() });
		expect(screen.getByRole('link', { name: 'Rent' }).getAttribute('href')).toBe('/portal/acme/rent');
		expect(screen.getByRole('link', { name: 'Repairs' }).getAttribute('href')).toBe('/portal/acme/repairs');
		expect(screen.queryByRole('link', { name: 'Leases' })).toBeNull();
		unmount();

		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'client', portal: true }]));
		render(Layout, { children: childSnippet() });
		expect(screen.queryByRole('link', { name: 'Rent' })).toBeNull();
		expect(screen.queryByRole('link', { name: 'Repairs' })).toBeNull();
	});

	it('hides Rent and Repairs when the property module is off', () => {
		session.setMe(meWithOrgs([{ slug: 'acme', name: 'Acme', role: 'tenant', portal: true }]));
		session.setModules(['timesheets']);
		render(Layout, { children: childSnippet() });
		expect(screen.queryByRole('link', { name: 'Rent' })).toBeNull();
		expect(screen.queryByRole('link', { name: 'Repairs' })).toBeNull();
		expect(screen.getByRole('link', { name: 'Invoices' })).toBeTruthy();
	});
});
