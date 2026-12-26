// Components the editor contract can mount, by the name editors/*.yaml use.

import ExpenseNewPage from '../../routes/[org=org]/expenses/new/+page.svelte';
import ExpenseEditDialog from '../modules/reconciliation/ExpenseEditDialog.svelte';
import InvoicePage from '../../routes/[org=org]/invoices/[id]/+page.svelte';
import InvoiceNewPage from '../../routes/[org=org]/invoices/new/+page.svelte';
import ContactDialog from '../modules/core/contacts/ContactDialog.svelte';
import LogTimeDialog from '../modules/timesheets/LogTimeDialog.svelte';
import SettingsPage from '../../routes/[org=org]/settings/+page.svelte';
import QuoteNewPage from '../../routes/[org=org]/quotes/new/+page.svelte';
import QuoteEditPage from '../../routes/[org=org]/quotes/[id]/edit/+page.svelte';
import LeasePage from '../../routes/[org=org]/leases/[id]/+page.svelte';
import LeaseNewPage from '../../routes/[org=org]/leases/new/+page.svelte';
import ProjectDialog from '../modules/timesheets/ProjectDialog.svelte';
import BillingRunDialog from '../modules/timesheets/BillingRunDialog.svelte';
import PropertyDetailsPage from '../../routes/[org=org]/properties/[id]/+page.svelte';
import InsuranceDialog from '../modules/property/InsuranceDialog.svelte';
import OwnerStayDialog from '../modules/property/OwnerStayDialog.svelte';
import DepreciationItemDialog from '../modules/property/DepreciationItemDialog.svelte';
import Item21MappingDialog from '../modules/property/Item21MappingDialog.svelte';
import NewTicketDialog from '../modules/property/NewTicketDialog.svelte';
import EditWorkDialog from '../modules/property/EditWorkDialog.svelte';
import TaskDialog from '../modules/property/TaskDialog.svelte';
import AssignSupplierDialog from '../modules/property/AssignSupplierDialog.svelte';
import TicketMessageDialog from '../modules/property/TicketMessageDialog.svelte';
import PortalRepairNewPage from '../../routes/portal/[org]/repairs/new/+page.svelte';
import PortalRepairPage from '../../routes/portal/[org]/repairs/[id]/+page.svelte';
import VisitDialog from '../modules/property/VisitDialog.svelte';
import RequestChangeDialog from '../modules/property/RequestChangeDialog.svelte';
import PropertyNotesPage from '../../routes/[org=org]/properties/[id]/notes/+page.svelte';
import StrataSection from '../modules/property/StrataSection.svelte';
import StrataSchemeDialog from '../modules/property/StrataSchemeDialog.svelte';
import PortalDocumentPage from '../../routes/portal/[org]/documents/[id]/+page.svelte';
import WelcomeDialog from '../modules/clients/WelcomeDialog.svelte';
import ChecklistItemDialog from '../modules/clients/ChecklistItemDialog.svelte';
import StrataDocumentDialog from '../modules/property/strata/StrataDocumentDialog.svelte';
import NextAgmDialog from '../modules/property/strata/NextAgmDialog.svelte';
import StrataAssetDialog from '../modules/property/strata/StrataAssetDialog.svelte';
import StrataWorksDialog from '../modules/property/strata/StrataWorksDialog.svelte';
import ForecastSettingsDialog from '../modules/property/strata/ForecastSettingsDialog.svelte';
import LevyOverridesDialog from '../modules/property/strata/LevyOverridesDialog.svelte';

export const components = {
	NextAgmDialog,
	StrataAssetDialog,
	StrataWorksDialog,
	ForecastSettingsDialog,
	LevyOverridesDialog,
	PortalDocumentPage,
	ChecklistItemDialog,
	WelcomeDialog,
	AssignSupplierDialog,
	EditWorkDialog,
	TaskDialog,
	NewTicketDialog,
	RequestChangeDialog,
	TicketMessageDialog,
	VisitDialog,
	BillingRunDialog,
	ContactDialog,
	DepreciationItemDialog,
	ExpenseNewPage,
	ExpenseEditDialog,
	InsuranceDialog,
	OwnerStayDialog,
	Item21MappingDialog,
	InvoiceNewPage,
	InvoicePage,
	LeaseNewPage,
	LeasePage,
	LogTimeDialog,
	ProjectDialog,
	PortalRepairNewPage,
	PortalRepairPage,
	PropertyDetailsPage,
	PropertyNotesPage,
	QuoteEditPage,
	QuoteNewPage,
	SettingsPage,
	StrataDocumentDialog,
	StrataSchemeDialog,
	StrataSection
} as const;
