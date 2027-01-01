// REST client for the non-realtime endpoints (Spec.md §6).

import type { ActiveRoom, RoomSnapshot, User } from './types';

export class ApiError extends Error {
	code: string;
	status: number;

	constructor(status: number, code: string, message: string) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.code = code;
	}
}

interface ErrorEnvelope {
	error?: { message?: string; code?: string };
}

// A public precondition, not a credential. Encode non-ASCII account IDs for HTTP.
function expectedUser(id: string) {
	return { 'X-Expected-User': encodeURIComponent(id) };
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
	const response = await fetch(path, {
		credentials: 'same-origin',
		...init,
		headers: {
			'Content-Type': 'application/json',
			...init?.headers
		}
	});
	const text = await response.text();
	let body: unknown = null;
	if (text) {
		try {
			body = JSON.parse(text);
		} catch {
			body = null;
		}
	}
	if (!response.ok) {
		const envelope = (body ?? {}) as ErrorEnvelope;
		throw new ApiError(
			response.status,
			envelope.error?.code ?? 'internal',
			envelope.error?.message ?? `Fehler ${response.status}`
		);
	}
	return body as T;
}

export async function fetchMe(): Promise<User> {
	const body = await request<{ user: User }>('/api/me');
	if (!body?.user?.id) throw new Error('Identität konnte nicht geladen werden.');
	return body.user;
}

// Deliberately use the last two DNS labels, not a public suffix lookup.
function authDomain(hostname: string): string | null {
	const host = hostname.toLowerCase().replace(/\.$/, '');
	const labels = host.split('.');
	if (host.length > 253 || labels.length < 2 || host.endsWith('.localhost') ||
		/\.\d+$/.test(host) ||
		!labels.every((label) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label))) {
		return null;
	}
	return labels.slice(-2).join('.');
}

/** Fetch public overrides only on demand, even if /api/me requires login. */
export async function authURL(action: 'login' | 'logout', code = ''): Promise<string> {
	const config = await request<{ loginUrl: string; logoutUrl: string }>('/api/config', {
		credentials: 'omit', redirect: 'error'
	});
	if (typeof config?.loginUrl !== 'string' || typeof config?.logoutUrl !== 'string') {
		throw new Error('Ungültige Anmeldekonfiguration.');
	}
	const { hostname, origin } = window.location;
	const domain = authDomain(hostname);
	const proxy = domain ? `https://auth.${domain}` : origin;
	const endpoint = action === 'login' ? 'start' : 'sign_out';
	const override = action === 'login' ? config.loginUrl : config.logoutUrl;
	const raw = override || `${proxy}/auth-proxy/${endpoint}`;
	const placeholder = '###TOPLEVEL_DOMAIN###';
	const resolved = domain ? raw.replace(placeholder, domain) : raw;
	const authority = raw.split('/')[2]?.split('?')[0];
	if (!/^https?:\/\//i.test(raw) || !authority || authority.includes('@') ||
		/[#\\\s]/.test(resolved) || (raw.includes(placeholder) && !authority.includes(placeholder))) {
		throw new Error('Ungültige Anmelde-URL.');
	}
	const url = new URL(resolved);
	// Reconstruct from the origin and raw route code. Never forward the query or hash.
	const path = /^[A-Za-z]{6}$/.test(code) ? `/room/${code.toUpperCase()}` : '/';
	url.searchParams.set('rd', origin + path);
	return url.href;
}

/**
 * The room that currently blocks create/join/invitations, or null. Uses the same
 * server-side rule as those endpoints, so the start page never guesses.
 */
export async function fetchMyRoom(id: string): Promise<ActiveRoom | null> {
	const body = await request<{ room: ActiveRoom | null }>('/api/me/room', {
		headers: expectedUser(id)
	});
	if (body?.room !== null && !body?.room?.code) throw new Error('Raumstatus unbekannt.');
	return body.room;
}

export async function createRoom(
	displayName: string, color: string, id: string
): Promise<RoomSnapshot> {
	const body = await request<{ room: RoomSnapshot }>('/api/rooms', {
		method: 'POST',
		headers: expectedUser(id),
		body: JSON.stringify({ displayName, color })
	});
	return body.room;
}

export async function joinRoom(
	code: string,
	displayName: string,
	color: string,
	id: string
): Promise<RoomSnapshot> {
	const body = await request<{ room: RoomSnapshot }>(`/api/rooms/${encodeURIComponent(code)}/join`, {
		method: 'POST',
		headers: expectedUser(id),
		body: JSON.stringify({ displayName, color })
	});
	return body.room;
}

export async function fetchRoom(code: string): Promise<RoomSnapshot> {
	const body = await request<{ room: RoomSnapshot }>(`/api/rooms/${encodeURIComponent(code)}`);
	return body.room;
}

/**
 * Frees the caller's lobby seat. A room that is already gone (404) is treated
 * as success: the seat cannot be occupied any more.
 */
export async function leaveRoom(code: string, id: string): Promise<void> {
	try {
		await request<null>(`/api/rooms/${encodeURIComponent(code)}/leave`, {
			method: 'POST',
			headers: expectedUser(id)
		});
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) return;
		throw err;
	}
}

/**
 * Finally gives up the caller's seat. A room that is already gone (404) counts as
 * success, like leaveRoom: the seat cannot be occupied any more.
 */
export async function abandonRoom(code: string, id: string): Promise<void> {
	try {
		await request<null>(`/api/rooms/${encodeURIComponent(code)}/abandon`, {
			method: 'POST',
			headers: expectedUser(id)
		});
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) return;
		throw err;
	}
}

export function websocketURL(code: string): string {
	const scheme = window.location.protocol === 'https:' ? 'wss' : 'ws';
	return `${scheme}://${window.location.host}/api/ws?room=${encodeURIComponent(code)}`;
}

/** Presence channel URL options: only the room code, never a display name. */
export interface PresenceURLOptions {
	/** Room code; omitted for a start-page connection. */
	room?: string;
}

export function presenceURL({ room }: PresenceURLOptions = {}): string {
	const scheme = window.location.protocol === 'https:' ? 'wss' : 'ws';
	const suffix = room ? `?room=${encodeURIComponent(room)}` : '';
	return `${scheme}://${window.location.host}/api/ws/presence${suffix}`;
}
