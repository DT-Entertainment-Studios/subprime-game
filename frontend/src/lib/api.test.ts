import { afterEach, describe, expect, it, vi } from 'vitest';
import {
	ApiError, abandonRoom, authURL, createRoom, fetchMe, fetchMyRoom, joinRoom, leaveRoom
} from './api';

function response(status: number, body: unknown = null): Response {
	return {
		ok: status >= 200 && status < 300,
		status,
		text: async () => (body === null ? '' : JSON.stringify(body))
	} as Response;
}

function stubFetch(result: Response) {
	const fetchMock = vi.fn().mockResolvedValue(result);
	vi.stubGlobal('fetch', fetchMock);
	return fetchMock;
}

afterEach(() => {
	vi.unstubAllGlobals();
});

describe('login', () => {
	it('pins membership and seat changes to the expected public ID, never the URL', async () => {
		const id = 'Jörg/100%';
		const fetchMock = stubFetch(response(200, { room: null }));
		await fetchMyRoom(id);
		await createRoom('Anna', 'rot', id);
		await joinRoom('ABCDEF', 'Anna', 'rot', id);
		await leaveRoom('ABCDEF', id);
		await abandonRoom('ABCDEF', id);
		for (const [url, init] of fetchMock.mock.calls) {
			expect(init.headers['X-Expected-User']).toBe(encodeURIComponent(id));
			expect(url).not.toContain(encodeURIComponent(id));
		}
	});

	it('bootstraps with same-origin cookies only', async () => {
		const fetchMock = stubFetch(response(200, { user: { id: 'guest:a' } }));
		await fetchMe();
		expect(fetchMock).toHaveBeenCalledWith(
			'/api/me', expect.objectContaining({ credentials: 'same-origin' })
		);
	});
});

describe('authURL', () => {
	function setup(origin: string, loginUrl = '', logoutUrl = '') {
		vi.stubGlobal('window', { location: new URL(`${origin}/?rd=//evil#fragment`) });
		return stubFetch(response(200, { loginUrl, logoutUrl }));
	}

	it('fetches public config and encodes an absolute return to the default proxy', async () => {
		const fetch = setup('https://game.test.example.org.:8443');
		expect(await authURL('login', 'aBcDef')).toBe(
			'https://auth.example.org/auth-proxy/start?rd=' +
			'https%3A%2F%2Fgame.test.example.org.%3A8443%2Froom%2FABCDEF'
		);
		expect(fetch).toHaveBeenCalledWith(
			'/api/config', expect.objectContaining({ credentials: 'omit', redirect: 'error' })
		);
		expect(await authURL('logout')).toBe(
			'https://auth.example.org/auth-proxy/sign_out?rd=https%3A%2F%2Fgame.test.example.org.%3A8443%2F'
		);
	});

	it('keeps proxy parameters but replaces every rd and validates before uppercasing', async () => {
		setup('https://game.example.org', 'https://sso.###TOPLEVEL_DOMAIN###/in?a=1&rd=//evil&rd=bad',
			'https://logout.example.net/out?b=2');
		const invalid = ['', '//host', 'ABC123', 'ABCDEF?rd=//evil', 'ABCDE/', 'ABCDEF#x', 'ABCDEſ'];
		for (const code of invalid) {
			const url = new URL(await authURL('login', code));
			expect(url.origin + url.pathname).toBe('https://sso.example.org/in');
			expect([...url.searchParams]).toEqual([['a', '1'], ['rd', 'https://game.example.org/']]);
		}
		expect(await authURL('logout', 'abcdef')).toBe(
			'https://logout.example.net/out?b=2&rd=https%3A%2F%2Fgame.example.org%2Froom%2FABCDEF'
		);
	});

	it.each([
		'localhost', 'game.localhost', 'server', '127.0.0.1', '[::1]', 'bad..org', '-game.example.org'
	])(
		'uses same-origin defaults and concrete overrides on %s', async (host) => {
			const origin = `http://${host}:8000`;
			setup(origin, '', 'http://localhost:4180/out');
			const rd = encodeURIComponent(origin + '/');
			expect(await authURL('login')).toBe(`${origin}/auth-proxy/start?rd=${rd}`);
			expect(new URL(await authURL('logout')).origin).toBe('http://localhost:4180');
		}
	);

	it('fails closed on unavailable, malformed, unsafe or unresolved configuration', async () => {
		stubFetch(response(503));
		await expect(authURL('login')).rejects.toThrow();
		stubFetch(response(200, {}));
		await expect(authURL('login')).rejects.toThrow();
		for (const url of ['javascript:alert(1)', '//other', 'https://user:pass@host', 'https://proxy/#',
			'https://auth.###TOPLEVEL_DOMAIN###/login', 'https://auth.###INVALID###/login']) {
			setup('http://localhost', url);
			await expect(authURL('login')).rejects.toThrow();
		}
	});
});

describe('leaveRoom', () => {
	it('sends a bodyless POST to the leave endpoint', async () => {
		const fetchMock = stubFetch(response(204));

		await leaveRoom('ABCDEF', 'anna');

		expect(fetchMock).toHaveBeenCalledTimes(1);
		const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit];
		expect(path).toBe('/api/rooms/ABCDEF/leave');
		expect(init.method).toBe('POST');
		expect(init.body).toBeUndefined();
	});

	it('resolves for an empty 204 response', async () => {
		stubFetch(response(204));

		await expect(leaveRoom('ABCDEF', 'anna')).resolves.toBeUndefined();
	});

	it('resolves when the room is already gone', async () => {
		stubFetch(
			response(404, { error: { code: 'room_not_found', message: 'Unbekannter Raum.' } })
		);

		await expect(leaveRoom('ABCDEF', 'anna')).resolves.toBeUndefined();
	});

	it('rejects other errors with the API code and message', async () => {
		stubFetch(response(500, { error: { code: 'internal', message: 'Serverfehler.' } }));

		const error = await leaveRoom('ABCDEF', 'anna').catch((err: unknown) => err);
		expect(error).toBeInstanceOf(ApiError);
		expect(error).toMatchObject({
			status: 500,
			code: 'internal',
			message: 'Serverfehler.'
		});
	});
});

describe('fetchMyRoom', () => {
	it('asks the me-room endpoint with GET', async () => {
		const fetchMock = stubFetch(response(200, { room: null }));

		await fetchMyRoom('anna');

		expect(fetchMock).toHaveBeenCalledTimes(1);
		const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit];
		expect(path).toBe('/api/me/room');
		expect(init.method).toBeUndefined();
	});

	it('maps a missing room to null', async () => {
		stubFetch(response(200, { room: null }));

		await expect(fetchMyRoom('anna')).resolves.toBeNull();
	});

	it('maps the blocking room with its phase', async () => {
		stubFetch(response(200, { room: { code: 'ABCDEF', phase: 'playing' } }));

		await expect(fetchMyRoom('anna')).resolves.toEqual({ code: 'ABCDEF', phase: 'playing' });
	});

	it('propagates an API error', async () => {
		stubFetch(response(401, { error: { code: 'unauthorized', message: 'Nicht angemeldet.' } }));

		const error = await fetchMyRoom('anna').catch((err: unknown) => err);
		expect(error).toBeInstanceOf(ApiError);
		expect(error).toMatchObject({
			status: 401,
			code: 'unauthorized',
			message: 'Nicht angemeldet.'
		});
	});
});

describe('abandonRoom', () => {
	it('sends a bodyless POST to the abandon endpoint', async () => {
		const fetchMock = stubFetch(response(204));

		await abandonRoom('ABCDEF', 'anna');

		expect(fetchMock).toHaveBeenCalledTimes(1);
		const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit];
		expect(path).toBe('/api/rooms/ABCDEF/abandon');
		expect(init.method).toBe('POST');
		expect(init.body).toBeUndefined();
	});

	it('resolves for an empty 204 response', async () => {
		stubFetch(response(204));

		await expect(abandonRoom('ABCDEF', 'anna')).resolves.toBeUndefined();
	});

	it('resolves when the room is already gone', async () => {
		stubFetch(response(404, { error: { code: 'room_not_found', message: 'Unbekannter Raum.' } }));

		await expect(abandonRoom('ABCDEF', 'anna')).resolves.toBeUndefined();
	});

	it('rejects other errors with the API code and message', async () => {
		stubFetch(response(500, { error: { code: 'internal', message: 'Serverfehler.' } }));

		const error = await abandonRoom('ABCDEF', 'anna').catch((err: unknown) => err);
		expect(error).toBeInstanceOf(ApiError);
		expect(error).toMatchObject({
			status: 500,
			code: 'internal',
			message: 'Serverfehler.'
		});
	});
});
