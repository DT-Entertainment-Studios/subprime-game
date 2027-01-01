import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import type { ActiveRoom, Invitation, User } from '#lib/types';
import Page from './+page.svelte';

// The page is a thin wiring layer: the session, presence and router are mocked
// so the test asserts the banner visibility and the disabled create/join cards
// without opening sockets or hitting the REST API.
const mocks = vi.hoisted(() => ({
	goto: vi.fn(),
	authURL: vi.fn(),
	session: {
		user: null as Omit<User, 'email' | 'groups'> | null,
		ready: true,
		checking: false,
		canLogin: false,
		loginRequired: false,
		disconnect: vi.fn(),
		room: null,
		activeRoom: null as ActiveRoom | null,
		connected: false,
		error: null as string | null,
		loading: false,
		init: vi.fn().mockResolvedValue(true),
		abandonActiveRoom: vi.fn().mockResolvedValue(true),
		takeSeat: vi.fn(),
		clearError: vi.fn(),
		create: vi.fn(),
		join: vi.fn(),
		leave: vi.fn()
	},
	presence: {
		invites: [] as Invitation[],
		notice: null,
		error: null as string | null,
		publishedName: '',
		connectStart: vi.fn(),
		disconnectStart: vi.fn(),
		accept: vi.fn(),
		decline: vi.fn(),
		dismissNotice: vi.fn(),
		clearError: vi.fn()
	}
}));

vi.mock('$app/navigation', () => ({ goto: mocks.goto }));
vi.mock('#lib/api', () => ({ authURL: mocks.authURL }));
vi.mock('#lib/session.svelte', () => ({ session: mocks.session }));
vi.mock('#lib/presence.svelte', () => ({
	presence: mocks.presence,
	isNamePending: () => false
}));

const ACTIVE_ROOM: ActiveRoom = { code: 'ABCDEF', phase: 'playing' };
const GUEST = { id: 'guest:a', name: 'Gast', guest: true };

function expectAuthButton(label: string, badge?: string) {
	const button = screen.getByRole('button', { name: label });
	expect(button).toBeEnabled();
	expect(screen.getByRole('banner')).toContainElement(button);
	expect(button.previousElementSibling).toBe(badge ? screen.getByText(badge) : null);
	expect(button.nextElementSibling).toBe(screen.getByRole('button', { name: 'Design wechseln' }));
	expect(button).toHaveAttribute('title', label);
	expect(button.textContent).toBe('');
	return button;
}

afterEach(() => vi.unstubAllGlobals());

beforeEach(() => {
	mocks.goto.mockReset();
	mocks.authURL.mockReset().mockResolvedValue('https://auth.example.org/start');
	mocks.session.user = { id: 'anna', name: 'Anna', guest: false, canCreate: true, canInvite: true };
	mocks.session.ready = true;
	mocks.session.canLogin = false;
	mocks.session.loginRequired = false;
	mocks.session.room = null;
	mocks.session.activeRoom = null;
	mocks.session.error = null;
	mocks.session.loading = false;
	mocks.session.init.mockClear();
	mocks.session.abandonActiveRoom.mockClear();
	mocks.presence.connectStart.mockClear();
	mocks.presence.disconnectStart.mockClear();
	mocks.presence.error = null;
	mocks.presence.invites = [];
});

describe('start page', () => {
	it('lets presence alone report an invitation rejection', async () => {
		mocks.presence.invites = [{
			id: 'inv', room: 'ABCDEF', fromId: 'ben', fromName: 'Ben', createdAt: '2026-01-01'
		}];
		mocks.presence.error = 'game_started: Das Spiel läuft bereits.';
		mocks.presence.accept.mockRejectedValueOnce(new Error('Das Spiel läuft bereits.'));
		mocks.session.takeSeat.mockImplementationOnce((action) => action());
		const { container } = render(Page);
		await fireEvent.click(screen.getByRole('button', { name: 'Einladung nach ABCDEF annehmen' }));
		await expect(mocks.session.takeSeat.mock.results[0].value).resolves.toBeNull();
		expect(container.querySelectorAll('.error-banner')).toHaveLength(1);
		expect(mocks.goto).not.toHaveBeenCalled();
	});

	it('keeps name, color and code but hides creation and presence for joining guests', async () => {
		mocks.session.user = { ...GUEST, canCreate: false, canInvite: false };
		mocks.session.canLogin = true;
		render(Page);
		expectAuthButton('Anmelden', 'Gast');
		expect(screen.queryByText('Raum erstellen')).toBeNull();
		expect(screen.queryByText('Namen übernehmen')).toBeNull();
		expect(screen.getByLabelText('Anzeigename')).toBeEnabled();
		expect(screen.getByText('Spielfarbe')).toBeInTheDocument();
		await fireEvent.input(screen.getByLabelText('Raumcode'), { target: { value: 'ABCDEF' } });
		expect(screen.getByRole('button', { name: 'Beitreten' })).toBeEnabled();
		expect(mocks.presence.connectStart).not.toHaveBeenCalled();
	});

	it('shows login only for disabled mode without an identity', async () => {
		mocks.session.ready = false;
		mocks.session.user = null;
		mocks.session.loginRequired = true;
		mocks.session.canLogin = true;
		mocks.session.init.mockResolvedValueOnce(false).mockResolvedValueOnce(false);
		render(Page);
		const button = expectAuthButton('Anmelden');
		expect(screen.getByText('Bitte melde dich an, um zu spielen.')).toBeInTheDocument();
		expect(screen.queryByText('Beitreten')).toBeNull();
		expect(mocks.presence.connectStart).not.toHaveBeenCalled();
		const assign = vi.fn();
		vi.stubGlobal('window', Object.create(window, { location: { value: { assign } } }));
		await fireEvent.click(button);
		await waitFor(() => expect(assign).toHaveBeenCalledWith('https://auth.example.org/start'));
		expect(mocks.authURL).toHaveBeenCalledWith('login', undefined);
	});

	it('keeps the guest badge while a seat blocks login', () => {
		mocks.session.user = { ...GUEST, canCreate: false, canInvite: false };
		mocks.session.activeRoom = ACTIVE_ROOM;
		render(Page);
		expect(screen.getByRole('banner')).toContainElement(screen.getByText('Gast'));
		expect(screen.queryByRole('button', { name: /Anmelden|Abmelden/ })).toBeNull();
	});

	it('allows retry after a config error and rechecks membership before leaving', async () => {
		mocks.session.user = { ...GUEST, canCreate: false, canInvite: false };
		mocks.session.canLogin = true;
		mocks.authURL.mockRejectedValueOnce(new Error('offline'));
		render(Page);
		const assign = vi.fn();
		vi.stubGlobal('window', Object.create(window, { location: { value: { assign } } }));
		const button = expectAuthButton('Anmelden', 'Gast');
		await fireEvent.click(button);
		await waitFor(() => expect(mocks.session.error).toContain('erneut versuchen'));
		expect(button).toBeEnabled();
		mocks.session.init.mockImplementationOnce(async () => {
			mocks.session.canLogin = false;
			return true;
		});
		await fireEvent.click(button);
		await waitFor(() => expect(mocks.session.init).toHaveBeenCalledTimes(2));
		expect(mocks.authURL).toHaveBeenCalledWith('login', undefined);
		expect(assign).not.toHaveBeenCalled();
	});

	it('logs out from the top bar without abandoning the active room', async () => {
		mocks.session.activeRoom = ACTIVE_ROOM;
		mocks.authURL.mockResolvedValueOnce('https://auth.example.org/sign_out');
		render(Page);
		const assign = vi.fn();
		vi.stubGlobal('window', Object.create(window, { location: { value: { assign } } }));
		await fireEvent.click(expectAuthButton('Abmelden', 'Angemeldet als Anna'));
		await waitFor(() => expect(assign).toHaveBeenCalledWith('https://auth.example.org/sign_out'));
		expect(mocks.authURL).toHaveBeenCalledWith('logout', undefined);
		expect(mocks.session.abandonActiveRoom).not.toHaveBeenCalled();
		expect(mocks.session.leave).not.toHaveBeenCalled();
	});

	it('allows full guests to create and use presence', async () => {
		mocks.session.user = { ...GUEST, canCreate: true, canInvite: true };
		render(Page);
		await waitFor(() => expect(mocks.presence.connectStart).toHaveBeenCalledWith('Gast', GUEST.id));
		expect(screen.getByText('Raum erstellen')).toBeEnabled();
	});

	it('shows the active-room banner and disables creating and joining', () => {
		mocks.session.activeRoom = ACTIVE_ROOM;
		render(Page);

		expect(
			screen.getByRole('heading', { name: 'Du bist noch in Raum ABCDEF' })
		).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Raum erstellen' })).toBeDisabled();
		expect(screen.getByRole('button', { name: 'Beitreten' })).toBeDisabled();
	});

	it('keeps joining disabled while a code is typed', async () => {
		mocks.session.activeRoom = ACTIVE_ROOM;
		render(Page);

		await fireEvent.input(screen.getByLabelText('Raumcode'), { target: { value: 'QWERTY' } });

		expect(screen.getByRole('button', { name: 'Beitreten' })).toBeDisabled();
	});

	it('rejoins the active room', async () => {
		mocks.session.activeRoom = ACTIVE_ROOM;
		render(Page);

		await fireEvent.click(screen.getByRole('button', { name: 'Wieder beitreten' }));

		expect(mocks.goto).toHaveBeenCalledWith('/room/ABCDEF');
	});

	it('hides the banner and enables creating without an active room', () => {
		render(Page);

		expect(screen.queryByRole('heading', { name: /Du bist noch in Raum/ })).not.toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Raum erstellen' })).toBeEnabled();
		// Joining still needs a code.
		expect(screen.getByRole('button', { name: 'Beitreten' })).toBeDisabled();
	});

	it('enables joining once a code is entered and no banner is shown', async () => {
		render(Page);

		await fireEvent.input(screen.getByLabelText('Raumcode'), { target: { value: 'QWERTY' } });

		expect(screen.getByRole('button', { name: 'Beitreten' })).toBeEnabled();
	});

	it('shows the existing error banner for a session error', () => {
		mocks.session.error = 'Serverfehler.';
		const { container } = render(Page);

		const banner = container.querySelector('.error-banner');
		expect(banner).not.toBeNull();
		expect(banner).toHaveTextContent('Serverfehler.');
	});

	it('refreshes the active room on mount', async () => {
		render(Page);

		await waitFor(() => expect(mocks.session.init).toHaveBeenCalled());
	});

	it('refreshes the active room when the window regains focus', async () => {
		render(Page);
		await waitFor(() => expect(mocks.session.init).toHaveBeenCalledTimes(1));

		window.dispatchEvent(new Event('focus'));

		expect(mocks.session.init).toHaveBeenCalledTimes(2);
	});

	it('removes the focus listener on unmount', async () => {
		const { unmount } = render(Page);
		await waitFor(() => expect(mocks.session.init).toHaveBeenCalledTimes(1));

		unmount();
		window.dispatchEvent(new Event('focus'));

		expect(mocks.session.init).toHaveBeenCalledTimes(1);
	});
});
