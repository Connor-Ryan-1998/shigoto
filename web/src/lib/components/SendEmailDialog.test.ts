import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/svelte';
import SendEmailDialog from './SendEmailDialog.svelte';
import { ApiError } from '../api';

const defaults = { to: 'jo@client.test', subject: 'Acme: invoice #3 for $5.00', message: 'Hi Jo,\n\nAttached.' };

function setup(submit = vi.fn().mockResolvedValue(undefined), warning?: string) {
	render(SendEmailDialog, {
		props: { open: true, title: 'Email invoice #3', defaults, attachment: 'Invoice-3.pdf', warning, submit }
	});
	return submit;
}

const input = (label: string) => screen.getByLabelText(label) as HTMLInputElement | HTMLTextAreaElement;

afterEach(() => vi.restoreAllMocks());

describe('SendEmailDialog', () => {
	it('opens prefilled with the defaults and a fixed attachment', () => {
		setup();
		expect(input('To').value).toBe('jo@client.test');
		expect(input('Subject').value).toBe('Acme: invoice #3 for $5.00');
		expect(input('Message').value).toBe('Hi Jo,\n\nAttached.');
		expect(screen.getByText('Invoice-3.pdf')).toBeTruthy();
		expect(screen.queryByRole('textbox', { name: 'Attachment' })).toBeNull();
	});

	it('shows the already-emailed warning when given', () => {
		setup(undefined, 'This invoice was already emailed on 1 Dec 2026.');
		expect(screen.getByText('This invoice was already emailed on 1 Dec 2026.')).toBeTruthy();
	});

	it('submits the edited values once and blocks a second click while sending', async () => {
		let resolve!: () => void;
		const submit = setup(vi.fn(() => new Promise<void>((r) => (resolve = r))));
		await fireEvent.input(input('To'), { target: { value: 'accounts@client.test' } });
		const send = screen.getByRole('button', { name: 'Send email' }) as HTMLButtonElement;
		await fireEvent.click(send);
		await fireEvent.click(send);
		expect(submit).toHaveBeenCalledOnce();
		expect(submit.mock.calls[0][0]).toEqual({ ...defaults, to: 'accounts@client.test' });
		expect(send.disabled).toBe(true);
		resolve();
		await waitFor(() => expect(screen.queryByRole('button', { name: 'Send email' })).toBeNull());
	});

	it('keeps the edited input and shows the error when sending fails', async () => {
		setup(vi.fn().mockRejectedValue(new ApiError(502, 'email could not be sent')));
		await fireEvent.input(input('Subject'), { target: { value: 'Edited subject' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Send email' }));
		await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('email could not be sent'));
		expect(input('Subject').value).toBe('Edited subject');
		expect((screen.getByRole('button', { name: 'Send email' }) as HTMLButtonElement).disabled).toBe(false);
	});

	it('disables Send when To or Subject is empty', async () => {
		setup();
		await fireEvent.input(input('To'), { target: { value: '  ' } });
		expect((screen.getByRole('button', { name: 'Send email' }) as HTMLButtonElement).disabled).toBe(true);
	});

	it('asks before discarding edits on Cancel', async () => {
		const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
		setup();
		await fireEvent.input(input('Message'), { target: { value: 'Changed' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
		expect(confirm).toHaveBeenCalledOnce();
		expect(input('Message').value).toBe('Changed');
	});
});
