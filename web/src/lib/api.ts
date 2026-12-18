// api is the one place that talks to the Go backend. It adds the CSRF
// header unsafe requests need (internal/httpapi/csrf.go), unwraps the
// {"error": "..."} body every failed request gets, and sends 401s through a
// single injectable hook instead of leaving every call site to notice it.

import { session } from './session.svelte';

// ImportProblem is one row-numbered CSV import problem (row 0: the whole
// file or its mapping).
export type ImportProblem = { row: number; field?: string; message: string };

export class ApiError extends Error {
	status: number;
	invoiceID?: number;
	// problems is set when a CSV import's apply is refused (422).
	problems?: ImportProblem[];

	constructor(status: number, message: string, invoiceID?: number, problems?: ImportProblem[]) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.invoiceID = invoiceID;
		this.problems = problems;
	}
}

const unsafeMethods = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

// OnUnauthorized handles a 401 from any api() call. It resolves true when
// the caller should retry the original request (the user re-authenticated
// in place) or false when it should give up (the default then falls back
// to redirecting to /login).
export type OnUnauthorized = () => Promise<boolean>;

// ReloginPrompt asks the user to sign back in without leaving the page
// they're on, and resolves with whether they did. The root layout
// registers the mounted ReloginDialog as this via registerReloginPrompt.
export type ReloginPrompt = () => Promise<boolean>;

let reloginPrompt: ReloginPrompt | null = null;

// registerReloginPrompt wires defaultOnUnauthorized up to the mounted
// ReloginDialog. Pass null (component teardown, or no dialog mounted - e.g.
// in tests) to fall back to the plain redirect.
export function registerReloginPrompt(fn: ReloginPrompt | null): void {
	reloginPrompt = fn;
}

function redirectToLogin(): void {
	if (typeof window === 'undefined') return;
	const next = window.location.pathname + window.location.search;
	// Authentication teardown bypasses both SPA and browser dirty-draft guards.
	session.clear();
	window.location.assign(`/login?next=${encodeURIComponent(next)}`);
}

// pendingRelogin is shared across concurrent 401s so they open (and await)
// one dialog instead of one each.
let pendingRelogin: Promise<boolean> | null = null;

async function defaultOnUnauthorized(): Promise<boolean> {
	if (typeof window === 'undefined') return false;
	// Already on /login: a 401 here is the login form's own failed attempt
	// (or a stale /me call racing it), not a session that needs to bounce
	// anywhere. Reloading /login would also wipe out the "invalid
	// credentials" state the login page is about to render from this same
	// rejection.
	if (window.location.pathname === '/login') return false;

	// Ruling 50: a portal (tenant/client) session never gets ReloginDialog -
	// that dialog is staff-only (password/SSO), not magic-link - so a 401
	// anywhere under /portal goes straight to /login instead.
	if (window.location.pathname.startsWith('/portal')) {
		redirectToLogin();
		return false;
	}

	// /invite/<token> must stay reachable by a brand-new, anonymous visitor:
	// the layout's own GET /me probe 401s for them, and that must be treated
	// as "no session" rather than bounced to /login - the whole point of the
	// page is letting someone with no account yet create one. A signed-in
	// user accepting the same invite already has a session, so /me never
	// 401s for them and this branch never fires.
	if (window.location.pathname.startsWith('/invite/')) {
		return false;
	}

	if (!reloginPrompt) {
		redirectToLogin();
		return false;
	}

	if (!pendingRelogin) {
		const prompt = reloginPrompt;
		pendingRelogin = prompt().finally(() => {
			pendingRelogin = null;
		});
	}
	const reloggedIn = await pendingRelogin;
	if (!reloggedIn) {
		redirectToLogin();
	}
	return reloggedIn;
}

let onUnauthorized: OnUnauthorized = defaultOnUnauthorized;

// setOnUnauthorized swaps the 401 handler. Production code never needs to
// call this (the default opens ReloginDialog, or redirects to /login when
// none is registered); tests use it to observe a 401 without a real dialog
// or navigation.
export function setOnUnauthorized(fn: OnUnauthorized): void {
	onUnauthorized = fn;
}

// resetOnUnauthorized restores the default (ReloginDialog/redirect) 401
// handler. Only api.test.ts calls this, to test the default itself rather
// than a test double.
export function resetOnUnauthorized(): void {
	onUnauthorized = defaultOnUnauthorized;
}

export async function api<T>(
	method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
	path: string,
	body?: unknown | FormData,
	// signal aborts the request (fetch rejects with an AbortError).
	// isRetry is internal: set on api()'s own recursive call after a
	// successful re-login, so a request that 401s again right after can't
	// retry forever. Callers never pass it.
	{ signal, isRetry = false }: { signal?: AbortSignal; isRetry?: boolean } = {}
): Promise<T> {
	const headers: Record<string, string> = {};
	let requestBody: BodyInit | undefined;

	if (body instanceof FormData) {
		requestBody = body;
	} else if (body !== undefined) {
		headers['Content-Type'] = 'application/json';
		requestBody = JSON.stringify(body);
	}

	if (unsafeMethods.has(method)) {
		headers['X-Shigoto-CSRF'] = '1';
	}

	const res = await fetch(path, {
		method,
		headers,
		body: requestBody,
		credentials: 'same-origin',
		signal
	});

	if (!res.ok) {
		let message = res.statusText;
		let invoiceID: number | undefined;
		let problems: ImportProblem[] | undefined;
		try {
			const data = await res.clone().json();
			if (data && typeof data.error === 'string') {
				message = data.error;
			}
			if (Number.isSafeInteger(data?.invoice_id) && data.invoice_id > 0) {
				invoiceID = data.invoice_id;
			}
			if (Array.isArray(data?.problems)) {
				problems = data.problems;
			}
		} catch {
			// Body wasn't JSON (or was empty): fall back to statusText.
		}
		if (res.status === 401) {
			if (!isRetry) {
				const reloggedIn = await onUnauthorized();
				if (reloggedIn) {
					return api<T>(method, path, body, { signal, isRetry: true });
				}
			} else {
				// The retried request 401'd again right after a successful
				// re-login - the session was invalidated again immediately,
				// or never really took. Redirect rather than leave the
				// caller with what would otherwise look like a silent,
				// uncaught rejection.
				redirectToLogin();
			}
		}
		throw new ApiError(res.status, message, invoiceID, problems);
	}

	// An empty body (204, or a 2xx with no content) is never valid JSON, so
	// decoding it unconditionally would throw even though the request
	// succeeded; read it as text first and only parse when there's
	// something to parse.
	const text = await res.text();
	if (text === '') {
		return undefined as T;
	}
	return JSON.parse(text) as T;
}

// uploadWithProgress posts file as the multipart "file" field named name to
// url, reporting upload progress (0..1) - which fetch cannot - with the same
// CSRF header and same-origin credentials as api(). Aborting signal rejects
// with an AbortError DOMException; a non-2xx response rejects with ApiError.
export function uploadWithProgress<T>(
	url: string,
	file: Blob,
	name: string,
	onProgress: (fraction: number) => void,
	signal: AbortSignal
): Promise<T> {
	return new Promise<T>((resolve, reject) => {
		const xhr = new XMLHttpRequest();
		xhr.open('POST', url);
		xhr.withCredentials = true;
		xhr.setRequestHeader('X-Shigoto-CSRF', '1');
		xhr.upload.onprogress = (e) => {
			if (e.lengthComputable && e.total > 0) onProgress(e.loaded / e.total);
		};
		xhr.onload = () => {
			let data: { error?: unknown } | undefined;
			try {
				data = xhr.responseText ? JSON.parse(xhr.responseText) : undefined;
			} catch {
				data = undefined;
			}
			if (xhr.status >= 200 && xhr.status < 300) {
				onProgress(1);
				resolve(data as T);
				return;
			}
			if (xhr.status === 401) redirectToLogin();
			const message = typeof data?.error === 'string' ? data.error : `Upload failed (${xhr.status})`;
			reject(new ApiError(xhr.status, message));
		};
		xhr.onerror = () => reject(new ApiError(0, 'Upload failed. Check your connection and try again.'));
		xhr.onabort = () => reject(new DOMException('Upload cancelled', 'AbortError'));
		signal.addEventListener('abort', () => xhr.abort(), { once: true });
		const form = new FormData();
		form.append('file', file, name);
		xhr.send(form);
	});
}
