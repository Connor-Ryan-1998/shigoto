import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/svelte';
import { mockApi } from '../../test/mock-api';
import MatchInvoicePanel from './MatchInvoicePanel.svelte';

const invoices = [
	{ id: 7, number: 3, number_label: 'INV-20261201-01', contact_name: 'Jane Client', outstanding: 1000 },
	{ id: 8, number: 4, number_label: 'INV-20261202-01', contact_name: 'Bob Buyer', outstanding: 2000 }
];

describe('MatchInvoicePanel', () => {
	it('lists open invoices by label and searches by it', async () => {
		mockApi({ 'GET /api/v1/orgs/acme/invoices?status=open&limit=200': { invoices, total: 2 } });
		render(MatchInvoicePanel, { props: { org: 'acme', onMatch: vi.fn() } });
		expect(await screen.findByText(/INV-20261201-01 — Jane Client/)).toBeTruthy();
		expect(screen.queryByText(/#3/)).toBeNull();

		await fireEvent.input(screen.getByLabelText('Search open invoices'), { target: { value: 'inv-20261202' } });
		expect(screen.queryByText(/Jane Client/)).toBeNull();
		expect(screen.getByText(/INV-20261202-01 — Bob Buyer/)).toBeTruthy();
	});
});
