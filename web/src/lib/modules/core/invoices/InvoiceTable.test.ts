import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import InvoiceTable from './InvoiceTable.svelte';

const row = { contact_name: 'Jane Client', issue_date: null, due_date: null, total: 1000, outstanding: 1000 };

describe('InvoiceTable', () => {
	it('names invoices by their label and drafts as Draft', () => {
		render(InvoiceTable, {
			props: {
				org: 'acme',
				invoices: [
					{ ...row, id: 7, number: 3, number_label: 'INV-20261201-01', status: 'open' },
					{ ...row, id: 8, number: null, number_label: '', status: 'draft' }
				]
			}
		});
		expect(screen.getByRole('link', { name: 'INV-20261201-01' }).getAttribute('href')).toBe('/acme/invoices/7');
		expect(screen.getByRole('link', { name: 'Draft' }).getAttribute('href')).toBe('/acme/invoices/8');
		expect(screen.queryByText('3')).toBeNull();
	});
});
