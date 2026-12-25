// Strata member portal API shapes (internal/portal/strata.go): a member's
// read-only view of the one strata scheme their contact is linked to.
import type { TaskStatus, TicketStatus, WorkType } from './maintenance';
import type { StrataCompliance, StrataDocType } from './types';

export type PortalStrata = { name: string; cts_number: string; compliance: StrataCompliance };

export type PortalStrataDocument = {
	id: number;
	doc_type: StrataDocType;
	title: string;
	document_date: string;
	valid_until: string | null;
	page_count: number;
};

export type PortalWork = {
	id: number;
	work_type: WorkType;
	title: string;
	status: TicketStatus;
	open_task_count: number;
	next_due_on: string | null;
	overdue: boolean;
};
export type PortalNote = { id: number; body: string; created_at: string };
export type PortalWorkDetail = PortalWork & {
	description: string;
	notes: PortalNote[];
	tasks: { id: number; title: string; details: string; due_on: string | null; status: TaskStatus; overdue: boolean; notes: PortalNote[] }[];
};

export const portalStrataBase = (org: string) => `/api/v1/portal/${org}/strata`;
export const portalStrataFileUrl = (org: string, id: number) => `${portalStrataBase(org)}/documents/${id}/file`;
