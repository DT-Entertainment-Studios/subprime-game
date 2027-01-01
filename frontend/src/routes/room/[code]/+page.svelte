<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { session } from '#lib/session.svelte';
	import { presence } from '#lib/presence.svelte';
	import { preferences } from '#lib/prefs.svelte';
	import type { Intent } from '#lib/types';
	import { formatMoney } from '#lib/format';
	import { createScreenWakeLock } from '#lib/wake-lock';
	import Board from '#lib/components/Board.svelte';
	import ForfeitButton from '#lib/components/ForfeitButton.svelte';
	import Lobby from '#lib/components/Lobby.svelte';
	import PlayersList from '#lib/components/PlayersList.svelte';
	import EventLog from '#lib/components/EventLog.svelte';
	import EstatePanel from '#lib/components/EstatePanel.svelte';
	import AutopilotPanel from '#lib/components/AutopilotPanel.svelte';
	import TradePanel from '#lib/components/TradePanel.svelte';
	import TradePopups from '#lib/components/TradePopups.svelte';
	import CardPopups from '#lib/components/CardPopups.svelte';
	import AutopilotToast from '#lib/components/AutopilotToast.svelte';
	import GameOver from '#lib/components/GameOver.svelte';
	import LoginButton from '#lib/components/LoginButton.svelte';
	import ThemeToggle from '#lib/components/ThemeToggle.svelte';
	import { tradeUI } from '#lib/trade-ui.svelte';

	const code = $derived((page.params.code ?? '').toUpperCase());
	let joining = $state(false);
	let leaving = $state(false);
	let loaded = $state(false);
	let generation = 0;

	const wakeLock = createScreenWakeLock();

	$effect(() => {
		const target = code;
		const current = ++generation;
		joining = false;
		leaving = false;
		loaded = false;
		let refreshing = false;
		async function refresh() {
			if (refreshing || joining || leaving) return;
			refreshing = true;
			try {
				const ready = await session.init();
				if (generation !== current || target !== code) return;
				if (!ready) return;
				if (loaded && session.room?.code === target) return;
				loaded = false;
				if (await session.load(target) && generation === current && target === code) {
					loaded = true;
					session.connect(target);
				}
			} finally {
				refreshing = false;
			}
		}
		function retryOnline() {
			if (loaded && session.room && !session.ready) void refresh();
		}
		untrack(() => void refresh());
		window.addEventListener('focus', refresh);
		window.addEventListener('online', retryOnline);
		return () => {
			generation++;
			window.removeEventListener('focus', refresh);
			window.removeEventListener('online', retryOnline);
			session.disconnect();
			presence.disconnectRoom(target);
		};
	});

	onMount(() => {
		return () => {
			wakeLock.dispose();
			tradeUI.resetDraft();
			tradeUI.panelOpen = false;
			tradeUI.counterRespond = null;
		};
	});

	const room = $derived(session.room?.code === code ? session.room : null);
	const canLogin = $derived(session.canLogin && !joining && !leaving &&
		(session.loginRequired || (loaded && room?.you.role === 'spectator')));

	async function recheckLogin() {
		if (!canLogin) return false;
		const current = generation;
		const target = code;
		await session.init();
		if (current !== generation || target !== code) return false;
		if (!canLogin && session.ready && !room) window.location.reload();
		return canLogin;
	}
	const game = $derived(room?.game ?? null);
	const me = $derived(session.me);
	const isMyTurn = $derived(session.isMyTurn);
	// The seat settling a debt can differ from the active player.
	const isDebtor = $derived(session.isDebtor);
	const debtor = $derived(game && game.debtor >= 0 ? (game.players[game.debtor] ?? null) : null);

	// The estate card keeps its own state; only the user toggles it.
	let estateOpen = $state(preferences.current.estatePanelOpen);
	// View-only board focus, toggled by the player-name buttons. Never persisted.
	let selectedSeat = $state<number | null>(null);

	// Drop a focus once its seat is gone from the snapshot. Reading selectedSeat
	// re-runs this when a new selection is made; the write does not loop.
	$effect(() => {
		const seat = selectedSeat;
		const players = game?.players;
		if (seat !== null && players && !players.some((player) => player.seat === seat)) {
			selectedSeat = null;
		}
	});

	// SvelteKit reuses this component across room codes; a seat index from the
	// old room must not stay focused in the new one. The trade draft is
	// room-scoped too, so it clears with the code change.
	$effect(() => {
		code;
		selectedSeat = null;
		tradeUI.resetDraft();
		tradeUI.panelOpen = false;
		tradeUI.counterRespond = null;
	});

	$effect(() => {
		const open = estateOpen;
		// Persist without tracking preferences.current, otherwise update()
		// would re-trigger this effect in a loop.
		untrack(() => {
			if (preferences.current.estatePanelOpen !== open) {
				preferences.update({ estatePanelOpen: open });
			}
		});
	});

	// Only a lobby needs presence; leaving the lobby or the page closes this scope.
	$effect(() => {
		if (loaded && room?.phase === 'lobby' && session.user?.canInvite) {
			presence.connectRoom(code, session.user.id);
		} else presence.disconnectRoom(code);
	});

	// Keep the screen on for the whole running game, release it otherwise.
	$effect(() => wakeLock.setActive(room?.phase === 'playing'));

	function send(intent: Intent) {
		session.send(intent);
	}

	async function handleJoin(name: string, color: string) {
		if (joining || leaving || session.checking) return;
		const current = generation;
		joining = true;
		try {
			await session.join(code, name, color);
		} finally {
			if (generation === current) joining = false;
		}
	}

	// A lobby leave must free the seat through REST before the view is left: a
	// failed request keeps the seat, so navigating anyway would silently lose it.
	// In a running or finished game there is no REST call; closing the room
	// socket pauses the seat server-side and a rejoin continues it.
	async function leave() {
		if (leaving || joining) return;
		const current = generation;
		const target = code;
		leaving = true;
		try {
			if (room?.phase === 'lobby' && !(await session.leave(target))) return;
			if (generation !== current || target !== code) return;
			session.disconnect();
			presence.disconnectRoom(target);
			await goto('/');
		} finally {
			// Teardown or navigation can fail; the guard must never stay set, or
			// the control would be disabled forever. The page may already be
			// navigating, which makes this write irrelevant.
			if (generation === current) leaving = false;
		}
	}

	// Clicking the brand is a second way out of the room, so an open lobby must
	// send the same REST leave: SvelteKit's client-side navigation would
	// otherwise keep the seat occupied without any request.
	function handleBrandClick(event: MouseEvent) {
		// Auxclick, middle click and modified clicks open a new tab/window; keep
		// the native link behaviour and do not consume them.
		if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
			return;
		}
		// In a running or finished game leaving is only a view change, so the
		// plain link stays and needs no request.
		if (room?.phase !== 'lobby') return;
		event.preventDefault();
		void leave();
	}

	function adjustZoom(delta: number) {
		const next = Math.min(1.5, Math.max(0.6, Math.round((preferences.current.zoom + delta) * 10) / 10));
		preferences.update({ zoom: next });
	}
</script>

<div class="room">
	<header class="topbar">
		<div class="row">
			<a
				class="brand"
				href="/"
				aria-label="Subprime – zur Startseite"
				onclick={handleBrandClick}>Subprime</a
			>
			<code class="code">{code}</code>
			<span class="badge" class:online={session.connected} class:offline={!session.connected}>
				{session.connected ? 'verbunden' : 'getrennt'}
			</span>
			{#if room}<span class="badge">{room.phase === 'lobby' ? 'Lobby' : room.phase === 'playing' ? 'Spiel läuft' : 'Beendet'}</span>{/if}
		</div>
		<div class="row">
			<button class="plain" aria-label="Verkleinern" onclick={() => adjustZoom(-0.1)}>−</button>
			<span class="badge">{Math.round(preferences.current.zoom * 100)}%</span>
			<button class="plain" aria-label="Vergrößern" onclick={() => adjustZoom(0.1)}>+</button>
			<div class="login-theme-actions">
				{#key page.params.code}
					<LoginButton
						user={session.ready || room ? session.user : null}
						{canLogin}
						code={page.params.code}
						{recheckLogin}
						onerror={(message) => session.error = message}
					/>
				{/key}
				<ThemeToggle />
			</div>
			<!-- Mounted in every state so the trigger reserves the slot and "Verlassen"
			     never jumps. The Lobby hides and disables it while its slot stays
			     reserved. Fallback props keep it disabled while there is no game. -->
			<ForfeitButton
				phase={game?.phase ?? 'finished'}
				turnPhase={game?.turnPhase ?? 'finished'}
				{isMyTurn}
				{me}
				hidden={room?.phase === 'lobby'}
				onIntent={send}
			/>
			{#if room}
				<button class="plain" onclick={leave} disabled={leaving} aria-busy={leaving}>
					{leaving ? 'Verlassen …' : 'Verlassen'}
				</button>
			{/if}
		</div>
	</header>

	{#if session.error}
		<div class="error-banner">
			<span>{session.error}</span>
			{#if !room}
				<button class="plain" onclick={() => window.location.reload()}>Erneut versuchen</button>
			{:else}
				<button class="plain" onclick={() => session.clearError()}>Schließen</button>
			{/if}
		</div>
	{/if}

	{#if session.loginRequired}
		<p class="muted pad">Bitte melde dich an, um den Raum zu öffnen.</p>
	{:else if !room && !session.error}
		<p class="muted pad">Raum wird geladen …</p>
	{:else if room?.phase === 'lobby'}
		<div class="pad">
			<Lobby
				{room}
				onIntent={send}
				onJoin={handleJoin}
				joining={joining || leaving || session.checking || !session.ready}
				canInvite={!!session.user?.canInvite}
				online={presence.online}
				sent={presence.sent}
				error={presence.error}
				onInvite={(userId) => presence.invite(userId)}
				onCancel={(inviteId) => presence.cancel(inviteId)}
				onDismissError={() => presence.clearError()}
			/>
		</div>
	{:else if room && game}
		<div class="game" style="zoom: {preferences.current.zoom};">
			<main class="board-area">
				<Board {game} {isMyTurn} {isDebtor} {debtor} {me} {selectedSeat} onIntent={send} />
			</main>
			<aside class="side">
				<section class="card">
					<div class="row between">
						<h3>Spieler</h3>
						{#if me}<span class="badge">{formatMoney(me.cash)}</span>{/if}
					</div>
					<PlayersList
						{game}
						{me}
						{selectedSeat}
						kickVotes={room.kickVotes}
						onVotekick={(userId) => send({ type: 'votekick', targetId: userId })}
						onSelect={(seat) => (selectedSeat = selectedSeat === seat ? null : seat)}
					/>
				</section>

				{#if me && game.phase === 'playing'}
					<details class="card" bind:open={estateOpen}>
						<summary>Bauen und Verwalten</summary>
						<EstatePanel {game} {me} {isMyTurn} {isDebtor} onIntent={send} />
					</details>

					{#if !me.bankrupt}
						<details class="card">
							<summary>Autopilot{#if me.autopilot?.active}<span class="badge">aktiv</span>{/if}</summary>
							<AutopilotPanel {game} {me} onIntent={send} />
						</details>
					{/if}

					{#if !me.bankrupt}
						<section class="card">
							<div class="row between">
								<h3>Handel</h3>
								<button class="plain" onclick={() => tradeUI.openPanel()}>Handeln</button>
							</div>
							<p class="muted trade-hint">
								Tausche Felder, Bargeld und Pannenhilfen mit mehreren Spielern.
							</p>
						</section>
					{/if}
				{/if}

				<section class="card">
					<h3>Ereignisprotokoll</h3>
					<EventLog events={game.events} />
				</section>
			</aside>
		</div>
		{#if game.phase === 'finished'}
			<GameOver {game} />
		{/if}
		<CardPopups {game} {me} />
		{#if game.phase === 'playing'}
			<TradePopups {game} {me} onIntent={send} />
		{/if}
		{#if me && game.phase === 'playing' && !me.bankrupt && tradeUI.panelOpen}
			<TradePanel {game} {me} onIntent={send} />
		{/if}
		{#if me && game.phase === 'playing'}<AutopilotToast {game} {me} />{/if}
	{/if}
</div>

<style>
	.room {
		min-height: 100vh;
		display: flex;
		flex-direction: column;
	}

	.topbar {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.75rem;
		padding: 0.6rem 1rem;
		border-bottom: 1px solid var(--md-sys-color-outline-variant);
		background: var(--md-sys-color-surface-container);
		flex-wrap: wrap;
	}

	.login-theme-actions {
		display: inline-flex;
		flex-wrap: nowrap;
		white-space: nowrap;
		align-items: center;
		gap: inherit;
	}

	.brand {
		font-weight: 700;
		font-size: 16px;                                /* title-medium, tokens.css:169 */
		line-height: 24px;
		text-decoration: none;
		color: var(--md-sys-color-on-surface);
	}

	.code {
		font-size: 22px;                                /* title-large, tokens.css:168 */
		line-height: 28px;
		font-weight: 700;
		letter-spacing: 0.15em;
	}

	.badge.online {
		background: var(--cd-success-container);
		color: var(--cd-on-success-container);
	}

	.badge.offline {
		background: var(--md-sys-color-error-container);
		color: var(--md-sys-color-on-error-container);
	}

	.pad {
		padding: 1rem;
	}

	.game {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(300px, 380px);
		gap: 0.5rem;
		padding: 0.75rem 0.5rem 1rem;
		align-items: start;
		/* Keep the board and the side panel next to each other instead of
		   leaving a gap between them on wide screens. */
		max-width: calc(min(calc(100vh - 5.5rem), 1320px) + 380px + 0.5rem + 1rem);
		width: 100%;
		margin: 0 auto;
	}

	.board-area {
		min-width: 0;
	}

	.side {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}

	.side .card {
		margin-top: 0;
	}

	.between {
		justify-content: space-between;
	}

	.trade-hint {
		font-size: 0.8rem;
		margin: 0.15rem 0 0;
	}

	details summary {
		cursor: pointer;
		font-weight: 600;
		font-size: 16px;                                /* title-medium metrics, tokens.css:169 */
		line-height: 24px;
		color: var(--md-sys-color-on-surface);
	}

	details summary .badge {
		margin-left: 0.5rem;
		vertical-align: middle;
	}

	@media (max-width: 1100px) {
		.game {
			grid-template-columns: minmax(0, 1fr);
			max-width: calc(min(calc(100vh - 5.5rem), 1320px) + 1rem);
		}
	}
</style>
