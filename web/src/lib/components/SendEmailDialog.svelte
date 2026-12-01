<script lang="ts" module>
	export type EmailDraft = { to: string; subject: string; message: string };
</script>

<script lang="ts">
	// Shared "Send email" dialog: staff check and edit the recipient,
	// subject and message before a record (an invoice today) is emailed with
	// its stored PDF attached. The page owns the request through submit; the
	// dialog stays open with the input kept when it rejects.
	import Dialog from './Dialog.svelte';
	import Field from './Field.svelte';
	import Button from './Button.svelte';

	let {
		open = $bindable(false),
		title,
		defaults,
		attachment,
		warning,
		submit
	}: {
		open?: boolean;
		title: string;
		defaults: EmailDraft;
		attachment: string;
		warning?: string;
		submit: (draft: EmailDraft) => Promise<void>;
	} = $props();

	let to = $state('');
	let subject = $state('');
	let message = $state('');
	let busy = $state(false);
	let error = $state('');

	// Re-seed from the defaults each time the dialog opens.
	$effect(() => {
		if (!open) return;
		to = defaults.to;
		subject = defaults.subject;
		message = defaults.message;
		error = '';
	});

	const valid = $derived(to.trim() !== '' && subject.trim() !== '');

	async function send() {
		if (busy || !valid) return;
		busy = true;
		error = '';
		try {
			await submit({ to: to.trim(), subject, message });
			busy = false;
			open = false;
		} catch (e) {
			error = e instanceof Error ? e.message : 'Email could not be sent.';
			busy = false;
		}
	}
</script>

<Dialog bind:open {title} {busy}>
	{#snippet children({ close })}
		<fieldset disabled={busy} class="mb-4 flex flex-col gap-3">
			<Field label="To" id="email-to" hint="Filled from the contact. Change it for this email only.">
				<input class="input w-full" id="email-to" type="email" autocomplete="off" bind:value={to} />
			</Field>
			<Field label="Subject" id="email-subject">
				<input class="input w-full" id="email-subject" maxlength="200" bind:value={subject} />
			</Field>
			<Field label="Message" id="email-message">
				<textarea class="textarea w-full" id="email-message" rows="6" maxlength="5000" bind:value={message}></textarea>
			</Field>
			<div>
				<p class="mb-1 text-sm font-medium">Attachment</p>
				<p class="rounded-box border border-base-300 bg-base-200 px-3 py-2 text-sm">{attachment}</p>
			</div>
		</fieldset>
		{#if warning}
			<p class="alert alert-warning alert-soft mb-4">{warning}</p>
		{/if}
		{#if error}
			<p class="alert alert-error alert-soft mb-4" role="alert">{error}</p>
		{/if}
		<div class="flex justify-end gap-3">
			<Button variant="secondary" disabled={busy} onclick={close}>Cancel</Button>
			<Button onclick={send} disabled={!valid || busy}>Send email</Button>
		</div>
	{/snippet}
</Dialog>
