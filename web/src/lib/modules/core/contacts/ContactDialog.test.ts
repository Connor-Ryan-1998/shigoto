import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { apiError, apiMock, mockApi } from '../../../test/mock-api';
import { signIn } from '../../../test/session';
import ContactDialog from './ContactDialog.svelte';

const schemesPath = 'GET /api/v1/orgs/acme/strata-schemes';
const schemes = [
	{ id: 7, name: 'Harbour View CTS', cts_number: '12345', is_chairperson: false, is_secretary: true, is_treasurer: false, properties: [] },
	{ id: 8, name: 'Second CTS', cts_number: '', is_chairperson: false, is_secretary: false, is_treasurer: false, properties: [] }
];
const member = { id: 4, kind: 'strata_member', name: 'Lot 4 Owner', email: 'lot4@example.com', strata_scheme_id: 7 };

function bodyOf(method: string, path: string) {
	const call = apiMock.mock.calls.find(([m, p]) => m === method && p === path);
	return call?.[2] as Record<string, unknown> | undefined;
}

beforeEach(() => signIn());

describe('contact dialog strata members', () => {
	it('asks for a scheme only for strata members and sends it', async () => {
		const onsaved = vi.fn();
		mockApi({ [schemesPath]: schemes, 'POST /api/v1/orgs/acme/contacts': { ...member, id: 9 } });
		render(ContactDialog, { props: { open: true, org: 'acme', onsaved } });
		expect(screen.queryByLabelText('Strata scheme')).toBeNull();
		await fireEvent.change(screen.getByLabelText('Contact kind'), { target: { value: 'strata_member' } });
		const select = (await screen.findByLabelText('Strata scheme')) as HTMLSelectElement;
		await screen.findByRole('option', { name: 'Harbour View CTS (CTS 12345)' });
		expect(select.required).toBe(true);
		await fireEvent.change(select, { target: { value: '7' } });
		await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Lot 4 Owner' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Create contact' }));
		await waitFor(() => expect(onsaved).toHaveBeenCalled());
		expect(bodyOf('POST', '/api/v1/orgs/acme/contacts')).toMatchObject({ kind: 'strata_member', name: 'Lot 4 Owner', strata_scheme_id: 7 });
	});

	it('sends no scheme for other kinds', async () => {
		const onsaved = vi.fn();
		mockApi({ 'POST /api/v1/orgs/acme/contacts': { id: 9, kind: 'client', name: 'C' } });
		render(ContactDialog, { props: { open: true, org: 'acme', onsaved, defaultKind: 'client' } });
		await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'C' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Create contact' }));
		await waitFor(() => expect(onsaved).toHaveBeenCalled());
		expect(bodyOf('POST', '/api/v1/orgs/acme/contacts')).not.toHaveProperty('strata_scheme_id');
	});

	it('edits a member with their scheme selected and can move them', async () => {
		const onsaved = vi.fn();
		mockApi({ [schemesPath]: schemes, 'PUT /api/v1/orgs/acme/contacts/4': { ...member, strata_scheme_id: 8 } });
		render(ContactDialog, { props: { open: true, org: 'acme', contact: member, onsaved } });
		expect(screen.getByText(/Kind: Strata member\./)).toBeTruthy();
		const select = (await screen.findByLabelText('Strata scheme')) as HTMLSelectElement;
		await screen.findByRole('option', { name: 'Second CTS' });
		expect(select.value).toBe('7');
		await fireEvent.change(select, { target: { value: '8' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save contact' }));
		await waitFor(() => expect(onsaved).toHaveBeenCalled());
		expect(bodyOf('PUT', '/api/v1/orgs/acme/contacts/4')).toMatchObject({ strata_scheme_id: 8 });
		expect(bodyOf('PUT', '/api/v1/orgs/acme/contacts/4')).not.toHaveProperty('kind');
	});

	it('edits a client without a scheme field', async () => {
		const onsaved = vi.fn();
		mockApi({ 'PUT /api/v1/orgs/acme/contacts/5': { id: 5, kind: 'client', name: 'C' } });
		render(ContactDialog, { props: { open: true, org: 'acme', contact: { id: 5, kind: 'client', name: 'C' }, onsaved } });
		expect(screen.queryByLabelText('Strata scheme')).toBeNull();
		await fireEvent.click(screen.getByRole('button', { name: 'Save contact' }));
		await waitFor(() => expect(onsaved).toHaveBeenCalled());
		expect(bodyOf('PUT', '/api/v1/orgs/acme/contacts/5')).not.toHaveProperty('strata_scheme_id');
	});

	it('explains when there are no schemes yet', async () => {
		mockApi({ [schemesPath]: [] });
		render(ContactDialog, { props: { open: true, org: 'acme', onsaved: vi.fn(), defaultKind: 'strata_member' } });
		expect(await screen.findByText('Add a strata scheme on a property first.')).toBeTruthy();
		expect((screen.getByRole('button', { name: 'Create contact' }) as HTMLButtonElement).disabled).toBe(true);
	});

	it('offers a retry when schemes fail to load', async () => {
		let fail = true;
		mockApi({ [schemesPath]: () => (fail ? apiError(500, 'Schemes are down') : schemes) });
		render(ContactDialog, { props: { open: true, org: 'acme', onsaved: vi.fn(), defaultKind: 'strata_member' } });
		expect(await screen.findByText('Schemes are down')).toBeTruthy();
		expect((screen.getByRole('button', { name: 'Create contact' }) as HTMLButtonElement).disabled).toBe(true);
		fail = false;
		await fireEvent.click(screen.getByRole('button', { name: 'Retry schemes' }));
		expect(await screen.findByRole('option', { name: 'Harbour View CTS (CTS 12345)' })).toBeTruthy();
	});
});
