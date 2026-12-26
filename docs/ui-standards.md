# Interface standards

Shigoto uses one UI platform: Svelte 5 and SvelteKit, Tailwind, DaisyUI,
and the components in `web/src/lib/components/`. Extend that platform; do not
introduce another component kit, CSS framework, data client, or generic CRUD engine.

Projects, timesheets, and invoices are the reference workflows. Their useful
patterns are the standard, not every historical implementation detail.
This standard applies to staff screens, settings, authentication, invitations,
dashboards, reports, and the customer portal.

## Choose the right layout

| Task | Layout | Reference |
| --- | --- | --- |
| Browse records | Header, optional status views, filter bar, results, pagination when supported | Projects, invoices, time |
| Review a record | Back navigation, title/status, summary, actions, related records | Project and invoice details |
| Create/edit a short record | Explicit action opens a dialog | Contact, project, property, time entry |
| Enter a complex record | Dedicated page with back navigation and Cancel | New invoice, lease, expense |
| Change settings | Grouped form with Save settings and Cancel | Organisation settings |
| Complete a contextual operation | Drawer, dedicated workflow, or bounded dialog with a server-checked preview, preserving context | Bank-line reconciliation, billing run (dialog on Invoices) |
| Review totals | Sections/cards, labeled filters, semantic financial tables/charts | Dashboard, reports |
| Authenticate | Compact form using shared fields, buttons, and feedback | Login, invitations |
| View customer data | The same presentation rules in the separate portal shell | Portal invoices and rent |

Do not embed a permanently open create/edit form beneath a record list.
Do not turn reports, dashboards, or read-only lease summaries into CRUD tables.
Keep the reconciliation drawer: the selected bank line is part of its context.

## Shared components

Paths below are relative to `web/src/lib/components/`.

| Component | Contract |
| --- | --- |
| `PageHeader.svelte` | `title`, optional `back: {href, label}`, `actions` snippet, optional `heading` snippet. A custom heading supplies exactly one `h1`. |
| `Button.svelte` | `variant: primary/secondary/danger`, `size: sm/md`, `type`, `disabled`, `busy`, `onclick`. Default type is `button`; busy blocks clicks and exposes `aria-busy`. |
| `Field.svelte` | `label`, unique `id`, optional `hint` and `error`; children render the control. Hint/error IDs are `${id}-hint` and `${id}-error`; snippet arguments expose `describedBy` and `invalid`. |
| `Select.svelte` | Existing labeled-select control with string values and `{value, label}` options. |
| `FilterBar.svelte` | Labeled, wrapping filter region. Takes `children` and optional `label`; it does not fetch or filter data. |
| `DataTable.svelte` | `columns`, `rows`, stable `rowKey`, optional accessible `caption`. Columns support cell snippets and `align: right` for numbers. |
| `Pagination.svelte` | `offset`, `pageSize`, `total`, `count`, `onchange(offset)`. The route owns URL updates and server requests. |
| `LoadState.svelte` | `loading`, `error`, `empty`, `loadingLabel`, empty-state copy, `onretry`, and result children. Errors take precedence over loading and empty states. |
| `EmptyState.svelte` | A concise empty/error explanation with an optional action. Never represent permission or load failures as an empty collection. |
| `Dialog.svelte` | Bindable `open`, `title`, `busy`, optional explicit `dirty`, `onclose`. Children receive `{close}` for user cancellation. Native modal supplies focus trapping. |
| `Drawer.svelte` | Same dismissal rules; keeps existing `label`, `side`, and `width` options. |
| `FormActions.svelte` | Submit and optional Cancel within a form; `busy`, `submitLabel`, `busyLabel`, `oncancel`. |
| `Toast.svelte` | Existing inline feedback component despite its historical name. Danger announces an alert; other tones announce status. Place feedback in the active surface, not behind a modal. |
| `StatusBadge.svelte` | Status text plus a domain-supplied tone. Color alone never conveys meaning. |
| `Icon.svelte` | `name`, optional `size`, optional `label`. Decorative (`aria-hidden`) unless labelled. Inline SVG; do not add an icon library. |
| `Money.svelte`, `DateText.svelte` | Shared display formatting. Use `lib/format.ts` when formatting inside prose or table snippets. |

Prefer normal HTML links for navigation, including links styled as buttons.
Use buttons for actions. Do not add click handlers to noninteractive divs or rows.
Domain tables can keep custom semantic markup where grouping, totals, captions,
or row headers make `DataTable` inappropriate. Use the same table surface,
numeric alignment, and local horizontal scrolling.

## Data interaction

### Read

1. Check enabled modules and current-organisation permissions before fetching.
2. Identify the view by organisation, record ID, and filters.
3. Show an announced initial loading state.
4. Accept only the latest response for the current view and permissions.
5. Show records, an empty collection, no matches, or a recoverable error distinctly.

An initial-load error needs a retry action. A background refresh of the same
view must not destroy the user's place. Keep valid records visible while
identifying refresh failure. Do not display the previous organisation's data
or present a previous filter's records under a new filter label.

Use the existing API's paging contract. Never paginate only a fetched page as
though it were the full collection. Unpaginated APIs remain unpaginated until
a separate server-side change supports pagination.

Preserve existing URL-backed status views and offsets, browser Back/Forward,
and filter resets. New shareable list filters belong in the URL. Existing
local filters retain their established behavior during this standardization;
do not silently add persistence or change server filtering semantics.

### Write

1. Open a fresh draft explicitly; preload edits without mutating the saved record.
2. Validate input before sending. Keep server validation authoritative.
3. Check organisation, permissions, active editor, and busy state in the handler.
4. Disable affected inputs/actions while saving; the handler also rejects a second submit.
5. Keep rejected input and the server's error in the active editor.
6. On success, mark clean, close/navigate or reset deliberately, and show success/warnings.
7. Refresh the affected view separately. A failed refresh is not a failed write.

Do not automatically repeat invoice issuance, payments, billing runs, imports,
or destructive actions because navigation or refresh failed. Preserve recovery
links from the API. Partial financial success needs a review path, not another
create action.

All requests go through `web/src/lib/api.ts`; it owns CSRF and authentication
handling. Keep API payloads, validation, types, and domain rules in their module
or route rather than put them into shared presentation components.

### Drafts and dismissal

- Native dialogs/drawers track changed controls by default. Supply explicit
  `dirty` when a workflow has a richer notion of completion.
- Render user cancellation through the `{close}` snippet callback. It checks
  busy/dirty state. Assign `open = false` only for successful completion,
  context invalidation, or an intentional non-editor transition.
- Escape, backdrop dismissal, Cancel, and route navigation must not silently
  discard changed input. A pending save prevents editor dismissal.
- Full-page editors use `useUnsavedChanges` from `lib/forms/unsaved.svelte.ts`.
  Mark clean before successful navigation or after confirmed reset.
- Nested page/dialog guards ask once for navigation, not once per component.
- Logout and session-loss redirects must remain possible. Never persist
  passwords, tokens, or drafts in local storage, or carry them between accounts
  or organisations.
- Authentication teardown calls `session.clear()` before redirecting to login
  or leaving expired-session re-login for SSO. Both navigation and beforeunload
  guards recognize the cleared session; a stale cached session must not trap logout.
- Settings Cancel restores the last confirmed server response, including its
  normalization, not empty defaults or the original values from before a save.

## Financial and security boundaries

UI consistency never changes authorization. The API still enforces access;
UI controls also reflect module availability and current permissions.

Keep the portal's layout tree, endpoints, and domain types separate from staff
interfaces. Share presentation components, not staff navigation, organization
switching, private invoice fields, mutation controls, or password/SSO re-login.
Tenant-only rent navigation remains tenant-only. Strata members see only
their scheme's strata section (Strata, Work, Assets, Forecast), read-only, with no
Invoices nav. Customer records remain contact-scoped server-side.

Preserve warnings and invoice links after lease or expense changes. Closing an
action dialog must not hide a required financial review. Existing invoices are
not recalculated by lease UI actions. Keep explicit irreversible-action
confirmations and existing billing/payment idempotency safeguards.

Use integer cents for money payloads and existing parsers for money, quantities,
and duration. Never replace validated parsing with floating-point rounding.
Keep leading zeros in bank details and preserve optional-field clearing behavior.

## Accessibility and visual rules

- Exactly one page `h1`, clear section `h2`s, and a descriptive modal title.
- Real associated labels; placeholders do not replace labels.
- Associate hints/errors with their control; expose invalid fields with
  `aria-invalid` and announce errors with `role="alert"`.
- Announce loading, refresh, and success without unnecessarily moving focus.
- Preserve native focus trapping and return focus to the dialog launcher.
- Identify current navigation with `aria-current`; both shells have skip links.
- Give tables column headers; right-align money/duration/quantity with tabular digits.
- Keep wide tables inside an overflow container. The page itself must not
  overflow horizontally at narrow widths.
- Wrap headers/actions/filters; use full-width controls inside constrained forms.
- Use existing semantic DaisyUI theme classes (`base-*`, `primary`, `error`,
  `warning`, `success`), not hard-coded light-only colors. Use the
  `shigoto-light`/`shigoto-dark` themes in `app.css`; the font is bundled,
  never loaded remotely.
- Prefer shared components and scoped classes to global selectors targeting all
  forms, tables, inputs, or buttons.

## Examples

A short operation belongs in a domain component using the shared dialog:

```svelte
<Dialog bind:open title="Edit contact" {busy}>
  {#snippet children({ close })}
    <form onsubmit={save}>
      <fieldset disabled={busy}>
        <Field label="Name" id="contact-name">
          <input class="input w-full" id="contact-name" bind:value={name} required />
        </Field>
      </fieldset>
      {#if error}<p role="alert" class="alert alert-error alert-soft">{error}</p>{/if}
      <FormActions {busy} submitLabel="Save contact" oncancel={close} />
    </form>
  {/snippet}
</Dialog>
```

See `lib/modules/core/contacts/ContactDialog.svelte` for the actual shared
contact editor used by both Contacts and New invoice. See
`routes/[org=org]/expenses/new/+page.svelte` for a full-page editor with option
loading, uploads, context guards, success links, and warnings.

## Existing-screen coverage

Paths below are relative to `web/src/routes/`; `lib/test/...` paths are
relative to `web/src/`. Colocated tests cover the named screen unless another
proof is listed. `lib/test/editors/*.yaml` entries run the shared editor
contract (see `docs/testing.md`). Shared visual changes also apply to
screens that need no route-specific rewrite.

| Screen or shell | Standardization / retained layout | Regression proof |
| --- | --- | --- |
| `+layout.svelte` | Announced session loading; retained retry and re-login | `+layout.test.ts`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/+layout.svelte` | Active navigation, retained skip link, org-keyed content and mobile drawer | `+layout.svelte.test.ts`, `e2e/smoke.spec.ts` |
| `portal/+layout.svelte` | Separate shell, active navigation (tenants: Rent, Repairs, Invoices; clients: Hub, Documents, Invoices), skip link, shared spacing, chrome hidden in print | `+layout.svelte.test.ts`, `e2e/portal.spec.ts` |
| `+page.svelte` | Redirect-only; no artificial form or heading required | `e2e/smoke.spec.ts` |
| `[org=org]/[...rest]/+page.svelte` | Existing PageHeader not-found layout retained; the `org` matcher (`params.ts`) excludes `api`, so `/api/...` links always load from the server | route review; shared PageHeader tests; `params.test.ts` |
| `[org=org]/+page.svelte` | Receivables split replaces count tiles; independent, permission/module-gated Cash Flow with fiscal-year selector and accessible monthly table; Projects shows active hourly projects' unbilled totals and labeled billing rings; property and unmatched-lines cards retained, including under invoice onboarding | `+page.test.ts`, module `DashboardCore.test.ts`, timesheets `DashboardCard.test.ts`, reconciliation `CashFlowCard.test.ts`, `e2e/dashboard.spec.ts`, `e2e/smoke.spec.ts`; API `cashflow.yaml`, store integration tests |
| `[org=org]/projects/+page.svelte` | Shared filters/load states; explicit create dialog | `+page.svelte.test.ts` |
| `[org=org]/projects/[id]/+page.svelte` | Shared back/header/filters; domain summary/chart/tables retained; Client portal card (summary, goals, stakeholders), project Documents, and a Costs tab (quotes module + `reports_read`; quoted vs invoiced vs spent, ex GST; a `?tab=costs` link without access falls back to Overview) (needs `invoices_read`; actions need `contacts_write`) | `+page.svelte.test.ts`; project dialog `lib/test/editors/project-dialog.yaml`; `lib/modules/clients/ClientDocuments.test.ts`, `lib/modules/quotes/ProjectCosts.test.ts` |
| `[org=org]/quotes/+page.svelte` | Shared header/tabs/table/pagination; status tabs (expired shows as a badge under Sent); New quote needs `quotes_write` | `+page.svelte.test.ts` |
| `[org=org]/quotes/new/+page.svelte` | Dedicated form route (`QuoteForm`: customer, customer's open projects, title, dates, labour/material lines, terms prefilled from settings) with Save draft/Cancel and navigation protection | `+page.svelte.test.ts`, `lib/test/editors/quote-new.yaml`, `lib/modules/quotes/QuoteLineEditor.test.ts` |
| `[org=org]/quotes/[id]/+page.svelte` | Shared header/back; lines grouped Labour/Materials; actions by status (Edit/Delete/Mark sent on drafts; Decline/Revise on sent; Accept needs `timesheets_admin`, confirms, opens the project); navigating actions stay busy; internal Attachments panel | `+page.svelte.test.ts` |
| `[org=org]/quotes/[id]/edit/+page.svelte` | Same `QuoteForm` for drafts only; non-drafts point back to Revise | `lib/test/editors/quote-edit.yaml` |
| `[org=org]/time/+page.svelte` | Shared header/filter/load states; keyboard-operable view trigger | `+page.svelte.test.ts`, `lib/test/editors/log-time-dialog.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/invoices/+page.svelte` | Existing URL status views; shared pagination; `BillingRunDialog` (timesheets module) with task selection, split and per-invoice results | `+page.test.ts`, `lib/modules/timesheets/BillingRunDialog.test.ts`, `lib/modules/timesheets/billingSelection.test.ts`, `lib/test/editors/billing-run-dialog.yaml`, `e2e/smoke.spec.ts`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/invoices/new/+page.svelte` | Dedicated guarded editor; shared contact dialog | `+page.test.ts`, `lib/test/editors/invoice-new-contact.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/invoices/import/+page.svelte` | Dedicated guarded import workflow (shared `CsvImport`: upload, column mapping, server-checked preview, all-or-nothing import) | `+page.test.ts`, `lib/imports/CsvImport.test.ts`, `e2e/imports.spec.ts` |
| `[org=org]/time/import/+page.svelte` | Dedicated guarded import workflow (shared `CsvImport`) | `+page.test.ts`, `lib/imports/CsvImport.test.ts`, `e2e/imports.spec.ts` |
| `[org=org]/invoices/[id]/+page.svelte` | Existing detail/actions retained; protected shared payment dialog; reason dialog for write-off/reinstate; Download PDF (stored at issue, drafts rendered); shared `SendEmailDialog` (server defaults, editable To/Subject/Message, fixed PDF attachment, already-emailed warning) for issued, non-void invoices; last-emailed line; Stripe retry labelled Resend to Stripe | `+page.test.ts`, `lib/components/SendEmailDialog.test.ts`, `lib/test/editors/invoice-payment.yaml`, `lib/test/editors/invoice-uncollectible.yaml`, `lib/test/editors/invoice-email.yaml`, `internal/httpapi/invoice_email_integration_test.go`, `internal/httpapi/testdata/cases/invoices.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/contacts/+page.svelte` | List/filter/state layout; reused contact dialog (Strata member kind adds a required scheme select, loaded on demand with retry and a no-schemes hint; editable on member contacts); client names link to the client page | `+page.svelte.test.ts`, `lib/modules/core/contacts/ContactDialog.test.ts`, `lib/test/editors/contact-dialog-*.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/contacts/[id]/+page.svelte` | Client page (clients only, else "Not a client"): welcome notes (plain text) with dialog editor, checklist panel with dialog editor and staff-confirmed ticks, documents table with upload/replace dialog and status-limited actions; signed rows immutable | `+page.svelte.test.ts`, `lib/test/editors/client-welcome.yaml`, `client-checklist-item.yaml`, `lib/modules/clients/*.test.ts`, `e2e/client-portal.spec.ts` |
| `[org=org]/properties/+page.svelte` | List, explicit property dialog, pencil edit link, New lease navigation | `+page.test.ts`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/properties/[id]/+layout.svelte` | Shared back/header; section tab links (Details, Strata when linked to a scheme, Bills, Depreciation, Notes, Work); header and tabs hidden in print | `+layout.svelte.test.ts` |
| `[org=org]/properties/[id]/+page.svelte` | Guarded details page editor; tenancy summary; Use through the year section (financial year picker from `?fy=` without navigation, lease/owner timeline with table equivalent, owner stays table with protected add/edit dialog; loads on its own); separately saved strata section (scheme link, name, CTS number, positions) with protected new-scheme dialog; protected insurance dialog | `+page.svelte.test.ts`, `lib/modules/property/StrataSection.test.ts`, `lib/test/editors/property-details.yaml`, `lib/test/editors/strata-section.yaml`, `lib/test/editors/strata-scheme-dialog.yaml`, `lib/test/editors/insurance-dialog.yaml`, `lib/modules/property/UseSection.test.ts`, `UseTimeline.test.ts`, `use.test.ts`, `lib/test/editors/owner-stay-{new,edit}.yaml`, `internal/httpapi/testdata/cases/owner_stays.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/properties/[id]/strata/+page.svelte` | Review-a-record layout; scheme summary; Work card (any position) listing the scheme's open shared work across properties, linking to each item; one card per held position (Chairperson, Secretary, Treasurer; the Treasurer card links to the Asset register and Sinking fund forecast), the Chairperson and Treasurer cards each holding a role assistant (one standalone question, cancellable, sanitised markdown answer with page citations, ungrounded warning, nothing saved); Compliance card (chairperson or treasurer, above Documents; table and counts in shared `ComplianceReports`) listing the latest report of each uploaded compliance type worst first (Expired / Before AGM / Current badges, counts), next AGM date (set, estimated from AGM minutes, not set, or passed) with a protected Next AGM dialog (writers only), reloading when documents change or finish indexing; Documents card (chairperson or treasurer) listing StrataMax PDFs with indexing status, polling while indexing, reindex/delete and a protected upload dialog (Valid until, pre-filled from the type's default period, for compliance types); empty states link back to Details | `+page.svelte.test.ts`, `lib/modules/property/strata/ComplianceCard.test.ts`, `lib/modules/property/strata/StrataDocumentDialog.test.ts`, `lib/modules/property/types.test.ts`, `lib/test/editors/strata-document-dialog-compliance.yaml`, `lib/test/editors/strata-next-agm.yaml`, `internal/httpapi/testdata/cases/strata_compliance.yaml`, `internal/property/testdata/strata_compliance.yaml`, `lib/modules/property/strata/DocumentsCard.test.ts`, `lib/modules/property/strata/AskPanel.test.ts`, `lib/markdown.test.ts`, `lib/test/editors/strata-document-dialog.yaml`, `internal/httpapi/testdata/cases/strata.yaml`, `internal/httpapi/testdata/cases/strata_documents.yaml`, `internal/httpapi/testdata/cases/strata_ask.yaml` |
| `[org=org]/properties/[id]/strata/assets/+page.svelte` | Browse layout (treasurer schemes only); back to Strata; register table (shared `AssetRegisterTable`, per-row actions for writers) with No., location, work type, life, next due FY (Overdue badge), cost and cost date, total row; Add/Edit asset dialog, Record works dialog (history with delete), confirmed delete (writers only); stale-property guard | `+page.svelte.test.ts`, `lib/test/editors/strata-asset-{new,edit,works}.yaml`, `internal/httpapi/testdata/cases/strata_sinking_fund.yaml` |
| `[org=org]/properties/[id]/strata/forecast/+page.svelte` | Review-totals layout (treasurer schemes only); set-up prompt without settings; shared `ForecastView`: compliance panel (10-year pass/fail naming failing years, later-year warning, cash-adequacy disclaimer); summary cards; line chart (dash-distinct series, legend); cash flow, expenditure (with works recorded since the opening balance) and levy tables, all from one forecast response that carries its register; Edit assumptions and Adopted levies dialogs (writers only) using the PUT's recomputed forecast; Print report link | `+page.svelte.test.ts`, `lib/test/editors/strata-forecast-settings.yaml`, `lib/test/editors/strata-levy-overrides.yaml`, `lib/testdata/format.yaml` (percent parsing), `internal/property/testdata/sinking_fund.yaml` |
| `[org=org]/properties/[id]/strata/forecast/print/+page.svelte` | Printable report (shared `ForecastReport`; property header/tabs and Print button hidden in print; A4 landscape while open): basis, compliance, cash flow summary, capital asset summary, expenditure and levy forecasts split into ten-year column bands, chart, assumptions; link back to set up when unset | `+page.svelte.test.ts` |
| `[org=org]/properties/[id]/bills/+page.svelte` | FY filter in URL; property-filtered expense table and category totals | `+page.svelte.test.ts` |
| `[org=org]/properties/[id]/depreciation/+page.svelte` | FY filter in URL; FY totals; protected item dialog | `+page.svelte.test.ts`, `lib/test/editors/depreciation-item-dialog.yaml` |
| `[org=org]/properties/[id]/notes/+page.svelte` | Guarded single-textarea page editor | `+page.svelte.test.ts`, `lib/test/editors/property-notes.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/properties/[id]/maintenance/+page.svelte` | The Work tab: Open/All view and type filter in URL; table of repairs and other work with type, strata mark, urgency/status badges, next due task (Overdue badge) and open visit + entry state; explicit New work dialog (writers only; category for repairs, strata sharing for other types on a strata property) | `+page.svelte.test.ts`, `lib/test/editors/maintenance-new-ticket.yaml`, `lib/test/editors/work-new.yaml`, `internal/httpapi/testdata/cases/maintenance.yaml`, `internal/httpapi/testdata/cases/work.yaml` |
| `[org=org]/properties/[id]/maintenance/[ticketId]/+page.svelte` | Review-a-record layout; Tasks card with add/edit task and per-task note dialogs; for work other than repairs an Edit dialog, no tenant or visit panels, and on strata items a per-note Share with residents / Make staff-only button (notes start staff-only); marks new repairs viewed for property_write only; media gallery; timeline with internal notes marked; Visit panel (window, tenant confirmation, EntryPanel state, tenant times) with book/reschedule/done/cancel; assign/message/note/complete/cancel dialogs | `+page.svelte.test.ts`, `lib/test/editors/maintenance-{assign,note,close,visit}.yaml`, `lib/test/editors/work-{edit,task-new,task-edit,task-note}.yaml`, `maintenance.yaml`, `work.yaml`, `e2e/maintenance.spec.ts` |
| `[org=org]/leases/new/+page.svelte` | New dedicated guarded lease editor | `+page.svelte.test.ts`, `lib/test/editors/lease-new.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/leases/[id]/+page.svelte` | Short action dialogs; warning panel remains on detail page; FY statement PDF/CSV links | `+page.svelte.test.ts`, `+page.test.ts`, `lib/test/editors/lease-rent-change.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/expenses/+page.svelte` | List/filter/state layout; New expense navigation; URL filters (from/to, missing receipt, property-tagged) from the pre-lodgement checklist | `+page.svelte.test.ts`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/expenses/new/+page.svelte` | New dedicated guarded expense editor, existing shared split form | parent `expenses/+page.svelte.test.ts`, `lib/test/editors/expense-new.yaml` |
| `[org=org]/expenses/[id]/+page.svelte` | Shared back/header/table; stored IDs remain fallback for missing names; Edit dialog reuses the shared split form | `+page.svelte.test.ts`, `lib/test/editors/expense-edit.yaml` |
| `[org=org]/reconciliation/+page.svelte` | Shared filters/pagination; contextual matching drawer retained | module `LineDrawer.test.ts`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/reconciliation/accounts/+page.svelte` | Shared back/header; protected account/import dialogs | module `ImportDialog.svelte`; import API covered by `e2e/financial-workflows.spec.ts` |
| `[org=org]/reports/+page.svelte` | Shared filter surfaces; financial tables, grouping, CSV retained; rental section with protected Item 21 labels dialog and the org-wide pre-lodgement checklist card | `+page.test.ts`, `lib/test/editors/item21-mapping.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/reports/rental/+page.svelte` | Printable report view (app chrome hidden in print); each property opens with its use timeline and working; Total/Private/Claimable columns with a bar per row (and claimable amounts on accountant lines) only when some cost is private; CSV and pre-lodgement checklist links | `+page.svelte.test.ts`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/settings/+page.svelte` | Grouped draft with Save/Cancel and navigation protection; Business profile group (address, phone, email, licences up to 5, default quote terms; logo uploads/removes immediately and never dirties the draft); Repairs group (emergency phone) | `+page.svelte.test.ts`, `lib/test/editors/settings-page.yaml`, `e2e/financial-workflows.spec.ts` |
| `[org=org]/settings/members/+page.svelte` | Existing stable background-refresh list; protected invite dialogs (portal invite lists tenant, client and strata member contacts) | `+page.test.ts`, module invite/table tests |
| `portal/+page.svelte` | Shared header; picker/single-org redirect retained (clients land on Hub, tenants on Invoices) | `+page.svelte.test.ts`, `e2e/portal.spec.ts` |
| `portal/[org]/hub/+page.svelte` | Client-only hub: to-sign banner, welcome notes as plain text, read-only checklist, project cards (cancelled behind "Show cancelled (n)"), Quotes when the quotes module is on (sent quotes; superseded/declined/expired greyed), latest 5 documents | `+page.svelte.test.ts`, `lib/modules/quotes/PortalQuotes.test.ts`, `internal/httpapi/testdata/cases/portal_client.yaml`, `internal/httpapi/testdata/cases/portal_quotes.yaml`, `e2e/client-portal.spec.ts` |
| `portal/[org]/quotes/[id]/+page.svelte` | View-only client quote: status badge, dates, Labour/Materials tables, totals, terms, Download PDF (the frozen sent copy); no attachments | `+page.svelte.test.ts`, `internal/httpapi/testdata/cases/portal_quotes.yaml` |
| `portal/[org]/projects/[id]/+page.svelte` | Client project: summary, goals, stakeholders; To sign / Signed (general signed marked "Applies to all projects") / Discovery / Shared / greyed Withdrawn-or-replaced with no Sign action; Quotes (quotes module; `PortalQuotes`); project invoices linking to invoice detail | `+page.svelte.test.ts`, `portal_client.yaml` |
| `portal/[org]/documents/+page.svelte` | All client documents with All / To sign / Signed / Shared tabs (`?filter=to_sign` from the hub banner) | `+page.svelte.test.ts`, `portal_client.yaml` |
| `portal/[org]/documents/[id]/+page.svelte` | Dedicated guarded sign page: PDF opens in a new tab (attachment download, existing file security headers kept); Sign enabled after opening, a typed name and consent; 422 keeps the name; 409 reloads to the current state; signed view links the certificate | `+page.svelte.test.ts`, `lib/test/editors/portal-sign.yaml`, `portal_client.yaml`, `e2e/client-portal.spec.ts` |
| `portal/[org]/invoices/+page.svelte` | Shared table/format/state layout; numeric alignment | `e2e/portal.spec.ts` |
| `portal/[org]/invoices/[id]/+page.svelte` | Shared back/header/table; restricted customer invoice view retained; Download PDF (the copy stored at issue) | `+page.svelte.test.ts`, `internal/httpapi/testdata/cases/portal.yaml`, `e2e/portal.spec.ts` |
| `portal/[org]/leases/+page.svelte` | Redirect-only to the Rent tab (old links keep working) | route review |
| `portal/[org]/rent/+page.svelte` | Tenant-only; lease selector only with several leases; summary, FY/custom statement downloads, newest-first history with "Show earlier"; latest-response guard | `+page.svelte.test.ts`, `internal/httpapi/testdata/cases/portal_rent.yaml`, `e2e/portal.spec.ts` |
| `portal/[org]/rent/[leaseId]/receipts/[paymentId]/+page.svelte` | Printable receipt (portal chrome hidden in print) | `+page.svelte.test.ts`, `portal_rent.yaml` |
| `portal/[org]/repairs/+page.svelte` | Tenant-only repair cards with status; Report a repair only with a current lease | `+page.svelte.test.ts`, `internal/httpapi/testdata/cases/portal_maintenance.yaml` |
| `portal/[org]/repairs/new/+page.svelte` | Dedicated guarded editor; urgent call-now banner; times that suit and access preference; camera/library/voice media uploaded immediately with progress, Retry/Remove; submit blocked while uploading | `+page.svelte.test.ts`, `lib/test/editors/portal-repair-new.yaml`, `lib/modules/property/MediaPicker.test.ts`, `VoiceRecorder.test.ts`, `e2e/maintenance.spec.ts` |
| `portal/[org]/repairs/[id]/+page.svelte` | Status; VisitCard (confirm with access choice, request change, withdraw entry until start); editable times until confirmed; newest-first timeline (no staff notes), inline message composer, add media, cancel while new/viewed | `+page.svelte.test.ts`, `lib/test/editors/portal-repair-comment.yaml`, `lib/test/editors/portal-request-change.yaml`, `portal_maintenance.yaml`, `e2e/maintenance.spec.ts` |
| `portal/[org]/strata/+page.svelte` | Strata member only; scheme name and CTS; Compliance card (next AGM set/estimated/not set, plain lapsed-AGM note, shared `ComplianceReports` linking to portal files); Documents table (title link, type, date, valid until, pages); no editing or assistant; retry on failure | `+page.svelte.test.ts`, `internal/httpapi/testdata/cases/portal_strata.yaml` |
| `portal/[org]/strata/work/+page.svelte` | Strata member only; read-only table of the scheme's shared work (type, status, open tasks, next due with Overdue badge); empty state; retry on failure | `+page.svelte.test.ts`, `portal_strata.yaml` |
| `portal/[org]/strata/work/[id]/+page.svelte` | Strata member only; read-only description, tasks and the notes staff shared, each under its task; never the property, supplier, staff names or closing reason | `+page.svelte.test.ts`, `portal_strata.yaml`, `e2e/work.spec.ts` |
| `portal/[org]/strata/assets/+page.svelte` | Strata member only; read-only shared `AssetRegisterTable` (FY labels from forecast settings, July default); empty state | `+page.svelte.test.ts`, `portal_strata.yaml` |
| `portal/[org]/strata/forecast/+page.svelte` | Strata member only; read-only shared `ForecastView`; Print report link; "No forecast has been prepared yet." without settings | `+page.svelte.test.ts`, `portal_strata.yaml` |
| `portal/[org]/strata/forecast/print/+page.svelte` | Strata member only; shared `ForecastReport` (A4 landscape while open) with back link | `+page.svelte.test.ts` |
| `login/+page.svelte` | Shared fields/actions/feedback; pending-request input locks | `+page.test.ts`, all browser suites |
| `auth/magic/+page.svelte` | Compact status/error layout; one-use token handling retained | `+page.test.ts`, `e2e/portal.spec.ts` |
| `invite/[token]/+page.svelte` | Compact shared-field form; existing invalid/expired states retained | `+page.test.ts`, `e2e/invite.spec.ts` |

## New-screen checklist

- [ ] Choose one of the layouts above and reuse its existing components.
- [ ] Declare module/permission gates and keep server authorization intact.
- [ ] Define view identity and invalidate reads, writes, and uploads on context change/unmount.
- [ ] Cover initial loading, retryable error, empty data, and no filter matches.
- [ ] Keep filter/pagination semantics honest; preserve existing URL navigation.
- [ ] Provide explicit submit/cancel, duplicate-submit guards, and dirty/busy protection.
- [ ] Preserve failed input; separate write success from refresh/navigation failure.
- [ ] Register every editor in `web/src/lib/test/editors/` so the shared contract checks the two items above.
- [ ] Keep warnings, financial safeguards, and recovery links visible.
- [ ] Check labels, descriptions, headings, focus, keyboard access, narrow viewport, and both themes.
- [ ] Add behavior tests in the layer that owns them (`docs/testing.md`); add a real-browser check only for behavior a browser alone can show.
- [ ] Add the route and proof to the coverage ledger; explain any layout exception.
- [ ] Run repository Taskfile checks sequentially; record any blocked verification honestly.

Use `uv run --locked task web:test`, `uv run --locked task lint`, and
`uv run --locked task web:e2e`. See README for local prerequisites and isolated
browser database safety. Do not run those tasks concurrently.
