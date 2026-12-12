// Strata member portal API shapes (internal/portal/strata.go): a member's
// read-only view of the one strata scheme their contact is linked to.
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

export const portalStrataBase = (org: string) => `/api/v1/portal/${org}/strata`;
export const portalStrataFileUrl = (org: string, id: number) => `${portalStrataBase(org)}/documents/${id}/file`;
