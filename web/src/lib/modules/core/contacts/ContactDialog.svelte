<script lang="ts" module>
	export type Contact = {
		id: number; kind: string; name: string; email?: string; phone?: string; company_name?: string; abn?: string;
		strata_scheme_id?: number;
	};
	export const CONTACT_KINDS = [
		{ value: 'tenant', label: 'Tenant' },
		{ value: 'client', label: 'Client' },
		{ value: 'supplier', label: 'Supplier' },
		{ value: 'strata_member', label: 'Strata member' }
	];
	export const contactKindLabel = (kind: string) => CONTACT_KINDS.find((k) => k.value === kind)?.label ?? kind;
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import { api, ApiError } from '../../../api';
	import Button from '../../../components/Button.svelte';
	import Dialog from '../../../components/Dialog.svelte';
	import Field from '../../../components/Field.svelte';
	import Select from '../../../components/Select.svelte';
	import FormActions from '../../../components/FormActions.svelte';
	let { open = $bindable(false), org, contact = null, defaultKind = 'tenant', allowed = true, onsaved }: {
		open?: boolean; org: string; contact?: Contact | null; defaultKind?: string; allowed?: boolean;
		onsaved: (contact: Contact) => void;
	} = $props();
	type Scheme = { id: number; name: string; cts_number: string };
	const blank = () => ({ kind: defaultKind, name: '', email: '', phone: '', company_name: '', abn: '', strata_scheme_id: '' });
	let draft = $state(blank());
	let error = $state('');
	let busy = $state(false);
	// A strata member reviews one scheme: the org's schemes load when the
	// kind is (or becomes) strata member.
	let schemes = $state<Scheme[] | null>(null);
	let schemesError = $state('');
	let formOrg = '';
	let seq = 0;
	let schemesSeq = 0;
	$effect(() => {
		org; allowed;
		if (open) untrack(() => {
			formOrg = org;
			draft = contact
				? { kind: contact.kind, name: contact.name, email: contact.email ?? '', phone: contact.phone ?? '', company_name: contact.company_name ?? '', abn: contact.abn ?? '', strata_scheme_id: contact.strata_scheme_id ? String(contact.strata_scheme_id) : '' }
				: blank();
			error = '';
			busy = false;
			schemes = null;
			schemesError = '';
		});
		return () => { seq++; schemesSeq++; };
	});
	const isMember = $derived(draft.kind === 'strata_member');
	$effect(() => {
		if (open && isMember) untrack(() => { if (schemes === null && !schemesError) loadSchemes(); });
	});
	async function loadSchemes() {
		const token = ++schemesSeq;
		const slug = org;
		schemesError = '';
		try {
			const got = await api<Scheme[]>('GET', `/api/v1/orgs/${slug}/strata-schemes`);
			if (token !== schemesSeq || slug !== org) return;
			schemes = got;
		} catch (e) {
			if (token === schemesSeq && slug === org) schemesError = e instanceof ApiError ? e.message : 'Could not load strata schemes.';
		}
	}
	const schemeMissing = $derived(isMember && (schemes === null || schemes.length === 0));
	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (busy || !open || !allowed || formOrg !== org || schemeMissing) return;
		const token = seq;
		const slug = org;
		const id = contact?.id;
		busy = true;
		error = '';
		try {
			const { kind, strata_scheme_id, ...details } = draft;
			const scheme = isMember ? { strata_scheme_id: Number(strata_scheme_id) } : {};
			const result = await api<Contact>(id ? 'PUT' : 'POST', `/api/v1/orgs/${slug}/contacts${id ? `/${id}` : ''}`,
				id ? { ...details, ...scheme } : { kind, ...details, ...scheme });
			if (token !== seq || slug !== org || !allowed || !open) return;
			open = false;
			onsaved(result);
		} catch (e) {
			if (token === seq && slug === org && open) error = e instanceof ApiError ? e.message : 'Could not save contact.';
		} finally {
			if (token === seq) busy = false;
		}
	}
</script>

<Dialog bind:open title={contact ? 'Edit contact' : 'New contact'} {busy}>
	{#snippet children({ close })}
	{#if open}
		<form onsubmit={save} class="grid gap-4">
			{#if contact}
				<p>Kind: {contactKindLabel(contact.kind)}. Contact kind cannot be changed.</p>
				<p>Changing contact details does not transfer or revoke portal access, change an existing user's login email, or update existing Stripe customer or invoice details.</p>
			{/if}
			{#if error}<p role="alert" class="alert alert-error alert-soft">{error}</p>{/if}
			<fieldset disabled={busy} class="grid min-w-0 gap-3">
				{#if !contact}<Field label="Contact kind" id="contact-kind"><Select id="contact-kind" bind:value={draft.kind} options={CONTACT_KINDS} /></Field>{/if}
				{#if isMember}
					<Field label="Strata scheme" id="contact-scheme">
						<select class="select w-full" id="contact-scheme" bind:value={draft.strata_scheme_id} required>
							<option value="" disabled>Choose a scheme</option>
							{#each schemes ?? [] as s (s.id)}
								<option value={String(s.id)}>{s.name}{s.cts_number ? ` (CTS ${s.cts_number})` : ''}</option>
							{/each}
						</select>
					</Field>
					{#if schemesError}
						<div class="alert alert-error alert-soft flex flex-wrap items-center justify-between gap-2" role="alert">
							<span>{schemesError}</span>
							<Button size="sm" variant="secondary" onclick={loadSchemes}>
								<span aria-hidden="true">Retry</span><span class="sr-only">Retry schemes</span>
							</Button>
						</div>
					{:else if schemes?.length === 0}
						<p class="text-sm text-base-content/70">Add a strata scheme on a property first.</p>
					{:else}
						<p class="text-sm text-base-content/70">Once invited to the portal, they can view this scheme's documents, compliance, asset register and forecast, read-only.</p>
					{/if}
				{/if}
				<Field label="Name" id="contact-name"><input class="input w-full" id="contact-name" bind:value={draft.name} required /></Field>
				<Field label="Email" id="contact-email"><input class="input w-full" id="contact-email" type="email" bind:value={draft.email} /></Field>
				<Field label="Phone" id="contact-phone"><input class="input w-full" id="contact-phone" type="tel" bind:value={draft.phone} /></Field>
				<Field label="Company name" id="contact-company"><input class="input w-full" id="contact-company" bind:value={draft.company_name} /></Field>
				<Field label="ABN" id="contact-abn"><input class="input w-full" id="contact-abn" bind:value={draft.abn} /></Field>
			</fieldset>
			<FormActions {busy} disabled={schemeMissing} submitLabel={contact ? 'Save contact' : 'Create contact'} busyLabel={contact ? 'Saving…' : 'Creating…'} oncancel={close} />
		</form>
	{/if}
	{/snippet}
</Dialog>
