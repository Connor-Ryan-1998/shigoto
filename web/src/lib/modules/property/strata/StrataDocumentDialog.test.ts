import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/svelte';
import { apiMock, mockApi } from '../../../test/mock-api';
import { signIn } from '../../../test/session';
import StrataDocumentDialog from './StrataDocumentDialog.svelte';

const base = '/api/v1/orgs/acme/strata-schemes/3/documents';

function mount() {
	return render(StrataDocumentDialog, { props: { open: true, org: 'acme', schemeId: 3, onsaved: vi.fn() } });
}

async function choosePdf() {
	const input = screen.getByLabelText('PDF document') as HTMLInputElement;
	await fireEvent.change(input, { target: { files: [new File(['%PDF'], 'pool.pdf', { type: 'application/pdf' })] } });
}

const field = (label: string) => screen.queryByLabelText(label) as HTMLInputElement | null;

beforeEach(() => signIn());

describe('strata document upload: valid until', () => {
	it('suggests valid until from the type and document date', async () => {
		mount();
		expect(field('Valid until')).toBeNull();
		await fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'pool_safety_certificate' } });
		await fireEvent.input(screen.getByLabelText('Document date'), { target: { value: '2026-02-01' } });
		expect(field('Valid until')?.value).toBe('2027-02-01');
		expect(screen.getByText('Suggested 1 year after the document date. Change it if the report shows a different expiry.')).toBeTruthy();
		await fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'insurance_valuation' } });
		expect(field('Valid until')?.value).toBe('2031-02-01');
		expect(screen.getByText(/Suggested 5 years after/)).toBeTruthy();
	});

	it('keeps an edited valid until when the type or date changes', async () => {
		mount();
		await fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'pool_safety_certificate' } });
		await fireEvent.input(screen.getByLabelText('Document date'), { target: { value: '2026-02-01' } });
		await fireEvent.input(field('Valid until')!, { target: { value: '2027-03-01' } });
		await fireEvent.input(screen.getByLabelText('Document date'), { target: { value: '2026-02-05' } });
		await fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'whs_audit' } });
		expect(field('Valid until')?.value).toBe('2027-03-01');
	});

	it('sends valid until only for compliance types', async () => {
		mockApi({ [`POST ${base}?doc_type=minutes&title=pool&document_date=2026-02-01`]: { id: 1 } });
		mount();
		await choosePdf();
		await fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'pool_safety_certificate' } });
		await fireEvent.input(screen.getByLabelText('Document date'), { target: { value: '2026-02-01' } });
		await fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'minutes' } });
		expect(field('Valid until')).toBeNull();
		// Submit the form directly, as the editor harness does (jsdom cannot hold a chosen file).
		await fireEvent.submit(screen.getByRole('button', { name: 'Upload document' }).closest('form')!);
		await vi.waitFor(() => expect(apiMock).toHaveBeenCalled());
		expect(apiMock.mock.calls[0][1]).toBe(`${base}?doc_type=minutes&title=pool&document_date=2026-02-01`);
	});
});
