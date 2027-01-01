// Central session store: identity, room state and the realtime connection.

import {
	ApiError,
	abandonRoom,
	createRoom,
	fetchMe,
	fetchMyRoom,
	fetchRoom,
	joinRoom,
	leaveRoom,
	websocketURL
} from './api';
import { Realtime } from './realtime';
import { presence } from './presence.svelte';
import { isPreFirstRoll } from './format';
import type { ActiveRoom, Intent, RoomSnapshot, User } from './types';

class Session {
	user = $state<User | null>(null);
	room = $state<RoomSnapshot | null>(null);
	/** The live membership that currently blocks create/join/invitations. */
	activeRoom = $state<ActiveRoom | null>(null);
	connected = $state(false);
	error = $state<string | null>(null);
	loading = $state(false);
	ready = $state(false);
	checking = $state(false);
	loginRequired = $state(false);

	private realtime: Realtime | null = null;
	private initializing: Promise<boolean> | null = null;
	private roomRequest = 0;
	/** Guards against a stale refresh answer overwriting newer state. */
	private activeRoomRequest = 0;

	get isMyTurn(): boolean {
		const room = this.room;
		if (!room?.game) return false;
		return room.game.players[room.game.current]?.id === room.you.id;
	}

	/** True while the current player (not necessarily the viewer) is before
	    their first roll of the turn. */
	get currentPreFirstRoll(): boolean {
		const room = this.room;
		if (!room?.game) return false;
		return isPreFirstRoll(room.game);
	}

	/** True when the viewer is the seat currently settling a debt (may be out of turn). */
	get isDebtor(): boolean {
		const room = this.room;
		if (!room?.game || room.game.debtor < 0) return false;
		return room.game.players[room.game.debtor]?.id === room.you.id;
	}

	get me() {
		const room = this.room;
		if (!room?.game || room.you.seat < 0) return null;
		return room.game.players[room.you.seat] ?? null;
	}

	get canLogin(): boolean {
		return !this.checking && !this.loading && (this.loginRequired ||
			(this.ready && !!this.user?.guest && this.activeRoom === null));
	}

	// /me is the only cookie issuer. A successful second request proves the
	// browser sent the cookie back before any socket or room action starts.
	init(): Promise<boolean> {
		if (!this.initializing) {
			this.checking = true;
			this.error = null;
			this.initializing = this.bootstrap().finally(() => {
				this.checking = false;
				this.initializing = null;
			});
		}
		return this.initializing;
	}

	private resetIdentity(keepLastRoom = false): void {
		this.disconnect();
		presence.disconnect();
		this.activeRoomRequest++;
		if (!keepLastRoom) this.activeRoom = null;
		this.user = null;
	}

	// A temporary HTTP failure must not tear down the existing room connection
	// or its reconnect timer. Login and new joins still require a fresh check.
	private refreshFailed(err: unknown): void {
		this.ready = false;
		const transient = !(err instanceof ApiError) || err.status >= 500;
		if (!this.realtime || !transient) this.resetIdentity(transient);
		this.error = errorMessage(err);
	}

	private seatFailed(err: unknown): void {
		if (err instanceof ApiError && (err.code === 'identity_changed' || err.status === 401)) {
			this.resetIdentity();
		}
		this.error = errorMessage(err);
	}

	private async bootstrap(): Promise<boolean> {
		this.loginRequired = false;
		try {
			const user = await fetchMe();
			if (this.user?.id !== user.id) this.resetIdentity();
			this.user = user;
		} catch (err) {
			this.refreshFailed(err);
			this.loginRequired =
				err instanceof ApiError && err.status === 401 && err.code === 'unauthorized';
			if (this.loginRequired) this.error = null;
			return false;
		}
		return this.refreshActiveRoom();
	}

	create(displayName: string, color: string): Promise<boolean> {
		if (!this.user?.canCreate) return Promise.resolve(false);
		return this.takeSeat((id) => createRoom(displayName, color, id));
	}

	join(code: string, displayName: string, color: string): Promise<boolean> {
		return this.takeSeat((id) => joinRoom(code, displayName, color, id));
	}

	async takeSeat(action: (id: string) => Promise<RoomSnapshot | null>): Promise<boolean> {
		if (!this.user || !this.ready || this.checking || this.loading) return false;
		const request = ++this.roomRequest;
		const before = this.room;
		this.loading = true;
		this.error = null;
		try {
			const room = await action(this.user.id);
			if (!room || request !== this.roomRequest) return false;
			if (room.you.id !== this.user?.id) {
				this.resetIdentity();
				this.error = 'Identität hat sich geändert. Bitte neu laden.';
				return false;
			}
			// A link preview is already connected. The socket may have delivered
			// our seat and even game start while the lobby POST was in flight.
			const current = this.room;
			const latest = current !== before && current?.code === room.code &&
				current.you.role === 'player' ? current : room;
			this.room = latest;
			this.activeRoom = { code: latest.code, phase: latest.phase };
			return true;
		} catch (err) {
			if (request === this.roomRequest) this.seatFailed(err);
			return false;
		} finally {
			if (request === this.roomRequest) this.loading = false;
		}
	}

	async load(code: string): Promise<boolean> {
		if (!this.ready) return false;
		const request = ++this.roomRequest;
		this.room = null;
		try {
			const room = await fetchRoom(code);
			if (request !== this.roomRequest) return false;
			if (room.code !== code || room.you.id !== this.user?.id) {
				throw new Error('Raum oder Identität hat sich geändert. Bitte neu laden.');
			}
			this.room = room;
			return true;
		} catch (err) {
			if (request === this.roomRequest) this.error = errorMessage(err);
			return false;
		}
	}

	/**
	 * Frees the lobby seat through REST. Returns false on a real failure so the
	 * caller can stay on the page and keep the seat instead of navigating away.
	 * A room that is already gone counts as success.
	 */
	async leave(code: string): Promise<boolean> {
		if (!this.user) return false;
		const request = ++this.roomRequest;
		this.error = null;
		try {
			await leaveRoom(code, this.user.id);
			if (request !== this.roomRequest) return false;
			this.room = null;
			this.activeRoom = null;
			this.ready = false;
			return true;
		} catch (err) {
			if (request === this.roomRequest) this.seatFailed(err);
			return false;
		}
	}

	/** Bootstrap fails closed on unknown membership, including blocked cookies. */
	async refreshActiveRoom(): Promise<boolean> {
		if (!this.user) return false;
		const request = ++this.activeRoomRequest;
		try {
			const room = await fetchMyRoom(this.user.id);
			if (request !== this.activeRoomRequest) return false;
			this.activeRoom = room;
			this.ready = true;
			return true;
		} catch (err) {
			if (request === this.activeRoomRequest) {
				const blocked = this.user?.guest && err instanceof ApiError && err.status === 401;
				this.refreshFailed(err);
				if (blocked) {
					this.error =
						'Gast-Cookie fehlt. Bitte Cookies zulassen und die Seite über HTTPS neu laden.';
				}
			}
			return false;
		}
	}

	/**
	 * Finally gives up the seat of the active room. Returns false on a real
	 * failure so the caller can keep the banner and retry; a room that is
	 * already gone counts as success.
	 */
	async abandonActiveRoom(): Promise<boolean> {
		const room = this.activeRoom;
		if (!room) return true;
		if (!this.user) return false;
		const request = ++this.roomRequest;
		this.error = null;
		try {
			await abandonRoom(room.code, this.user.id);
			if (request !== this.roomRequest) return false;
			// Invalidate an in-flight refresh so a stale answer cannot re-show the
			// banner after a successful final leave.
			this.activeRoomRequest++;
			this.activeRoom = null;
			this.ready = false;
			if (this.room?.code === room.code) this.room = null;
			return true;
		} catch (err) {
			if (request === this.roomRequest) this.seatFailed(err);
			return false;
		}
	}

	connect(code: string): void {
		if (!this.ready || this.room?.code !== code) return;
		if (this.realtime) this.realtime.close();
		const socket = new Realtime(websocketURL(code), {
			onState: (room) => {
				if (socket !== this.realtime || room.code !== code) return;
				if (room.you.id !== this.user?.id) {
					this.resetIdentity();
					this.error = 'Identität hat sich geändert. Bitte neu laden.';
					return;
				}
				this.room = room;
			},
			onError: (code, message) => {
				if (socket === this.realtime) this.error = `${code}: ${message}`;
			},
			onStatus: (connected) => {
				if (socket === this.realtime) this.connected = connected;
			}
		});
		this.realtime = socket;
		socket.connect();
	}

	disconnect(): void {
		this.roomRequest++;
		this.loading = false;
		this.ready = false;
		this.room = null;
		this.realtime?.close();
		this.realtime = null;
		this.connected = false;
	}

	send(intent: Intent): void {
		if (!this.realtime?.send(intent)) {
			this.error = 'Keine Verbindung zum Server.';
		}
	}

	clearError(): void {
		this.error = null;
	}
}

function errorMessage(err: unknown): string {
	if (err instanceof Error) return err.message;
	return 'Unbekannter Fehler.';
}

export const session = new Session();
