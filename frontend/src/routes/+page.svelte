<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { session } from '#lib/session.svelte';
	import { isNamePending, presence } from '#lib/presence.svelte';
	import { preferences } from '#lib/prefs.svelte';
	import type { Invitation } from '#lib/types';
	import LoginButton from '#lib/components/LoginButton.svelte';
	import ThemeToggle from '#lib/components/ThemeToggle.svelte';
	import ColorSelect from '#lib/components/ColorSelect.svelte';
	import Invitations from '#lib/components/Invitations.svelte';
	import ActiveRoomBanner from '#lib/components/ActiveRoomBanner.svelte';

	let name = $state('');
	let nameInput = $state<HTMLInputElement | null>(null);
	let color = $state(preferences.current.color);
	let joinCode = $state('');
	let abandoning = $state(false);
	let active = false;
	let identity = '';
	const busy = $derived(session.loading || session.checking || abandoning);

	async function refresh() {
		if (session.loading || abandoning || !(await session.init()) || !active || !session.user) return;
		if (identity !== session.user.id) {
			identity = session.user.id;
			name = session.user.name;
		}
		if (session.user.canInvite) presence.connectStart(session.user.name, session.user.id);
		else presence.disconnectStart();
	}

	async function recheckLogin() {
		if (!session.canLogin || busy) return false;
		await refresh();
		return active && session.canLogin && !busy;
	}

	onMount(() => {
		active = true;
		void refresh();
		const onVisibility = () => {
			if (document.visibilityState === 'visible') refresh();
		};
		window.addEventListener('focus', refresh);
		document.addEventListener('visibilitychange', onVisibility);
		return () => {
			active = false;
			window.removeEventListener('focus', refresh);
			document.removeEventListener('visibilitychange', onVisibility);
			presence.disconnectStart();
			session.disconnect();
		};
	});

	// Publishing is explicit (button/Enter); typing never reaches the store.
	function commit() {
		if (!session.user?.canInvite) return;
		presence.commitName(name);
		// The button disables itself after the commit, so it would drop the focus.
		nameInput?.focus();
	}

	async function create() {
		preferences.update({ color });
		if ((await session.create(name, color)) && active && session.room) {
			await goto(`/room/${session.room.code}`);
		}
	}

	async function join() {
		if (!joinCode.trim()) return;
		preferences.update({ color });
		const joined = await session.join(joinCode.trim().toUpperCase(), name, color);
		if (joined && active && session.room) {
			await goto(`/room/${session.room.code}`);
		}
	}

	// "Wieder beitreten" is a plain navigation: the room page's load/reconnect
	// flow restores the seat.
	function rejoin() {
		if (session.activeRoom) void goto(`/room/${session.activeRoom.code}`);
	}

	async function abandon() {
		if (busy) return;
		abandoning = true;
		try {
			if (!(await session.abandonActiveRoom())) return;
		} finally {
			abandoning = false;
		}
		if (active) await refresh();
	}

	async function accept(invite: Invitation) {
		if (!session.user?.canInvite || busy) return;
		// Presence already owns the rejection banner, including disconnects.
		const accepted = await session.takeSeat(() =>
			presence.accept(invite.id, name || session.user?.name || '', color).catch(() => null)
		);
		if (accepted && active && session.room) {
			preferences.update({ color });
			await goto(`/room/${session.room.code}`);
		}
	}
</script>

<div class="home">
	<header class="topbar">
		<strong class="brand">Subprime</strong>
		<div class="row">
			<LoginButton
				user={session.ready ? session.user : null}
				canLogin={session.canLogin && !busy}
				{recheckLogin}
				onerror={(message) => session.error = message}
			/>
			<ThemeToggle />
		</div>
	</header>

	<main class="content">
		<section class="hero">
			<h1>Subprime</h1>
			<p class="muted">
				Das selbst gehostete Online-Brettspiel für Immobilienhaie: klassisches 40-Felder-Brett,
				echtes Geld (in GE) und die Subprime-Hausregeln – Nutzungsanteil für die Versorger,
				doppelter Preis für die letzte Straße einer Farbgruppe und keine krummen Deals.
			</p>
			{#if session.loginRequired}
				<p>Bitte melde dich an, um zu spielen.</p>
			{/if}
		</section>

		{#if session.error}
			<div class="error-banner">
				<span>{session.error}</span>
				<button class="plain" onclick={() => session.clearError()}>Schließen</button>
			</div>
		{/if}

		{#if session.ready && session.user}
			{#if session.user.canInvite}
				{#if presence.error}
					<div class="error-banner">
						<span>{presence.error}</span>
						<button class="plain" onclick={() => presence.clearError()}>Schließen</button>
					</div>
				{/if}
				<Invitations
					disabled={busy || !!session.activeRoom}
					invites={presence.invites}
					notice={presence.notice}
					onAccept={accept}
					onDecline={(invite) => presence.decline(invite.id)}
					onDismissNotice={() => presence.dismissNotice()}
				/>
			{/if}

			<section class="card">
				<h2 id="name-heading">Anzeigename</h2>
				<div class="name-row">
					<input
						id="name"
						type="text"
						maxlength="24"
						aria-labelledby="name-heading"
						bind:this={nameInput}
						bind:value={name}
						placeholder="Dein Name"
						onkeydown={(event) => {
							// Enter during IME composition confirms the character, not the name.
							if (event.isComposing || event.key !== 'Enter') return;
							event.preventDefault();
							commit();
						}}
					/>
					{#if session.user.canInvite}
						<button
							type="button"
							class="plain"
							disabled={!isNamePending(name, presence.publishedName)}
							onclick={commit}
						>
							Namen übernehmen
						</button>
					{/if}
				</div>
				<label for="color">Spielfarbe</label>
				<ColorSelect id="color" bind:value={color} />
			</section>

			{#if session.activeRoom}
				<ActiveRoomBanner
					room={session.activeRoom}
					leaving={abandoning}
					onRejoin={rejoin}
					onAbandon={abandon}
				/>
			{/if}

			<div class="columns">
				{#if session.user.canCreate}
					<section class="card">
						<h2>Neuen Raum eröffnen</h2>
						<button
							class={session.activeRoom ? 'primary' : 'cta'}
							disabled={busy || session.activeRoom !== null}
							onclick={create}
						>
							Raum erstellen
						</button>
					</section>
				{/if}

				<section class="card">
					<h2>Raum beitreten</h2>
					<div class="stack">
						<div>
							<label for="code">Raumcode</label>
							<input
								id="code"
								type="text"
								maxlength="6"
								placeholder="ABCDEF"
								style="text-transform: uppercase; letter-spacing: 0.15em;"
								bind:value={joinCode}
							/>
						</div>
						<button
							class={session.user.canCreate || session.activeRoom ? 'primary' : 'cta'}
							disabled={busy || session.activeRoom !== null || !joinCode.trim()}
							onclick={join}
						>
							Beitreten
						</button>
					</div>
				</section>
			</div>
		{/if}

		<section class="card">
			<h2>So läuft es</h2>
			<ul class="hints">
				<li>2–8 Spieler pro Raum, Startgeld 1500 GE, zufällige Sitzordnung.</li>
				<li>Vor dem Würfeln bauen und handeln, danach Feld auswerten.</li>
				<li>Abgelehnte Felder werden versteigert (Gebote in 20er-Schritten).</li>
				<li>Karten zahlen an die Bank; nur zwei Klassiker bewegen Geld zwischen Spielern.</li>
				<li>Auktionsgebote dürfen bis zu deinem Liquidationswert gehen (Bargeld plus Verkaufs- und Hypothekenwerte). Gewinnst du über dein Bargeld hinaus, stehst du sofort in der Schuldenphase.</li>
				<li>Schulden blockieren das Spiel für alle, auch wenn der Schuldner nicht am Zug ist. Er liquidiert Felder, bis das Konto wieder stimmt; reicht der Liquidationswert nicht, scheidet er automatisch aus. Aufgeben geht bei Schulden über das Schuldenpanel, sonst im eigenen Zug über die Kopfzeile – jeweils mit Bestätigung.</li>
				<li>Wer ausscheidet, ist raus – wer zuletzt übrig bleibt, gewinnt.</li>
			</ul>
		</section>
	</main>
</div>

<style>
	.topbar {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem;
		justify-content: space-between;
		align-items: center;
		padding: 0.6rem 1rem;
		border-bottom: 1px solid var(--md-sys-color-outline-variant);
		background: var(--md-sys-color-surface-container);
	}

	.topbar .row {
		flex-wrap: nowrap;
		white-space: nowrap;
	}

	.brand {
		font-weight: 700;
		font-size: 16px; /* title-medium metrics, tokens.css:169 */
		line-height: 24px;
	}

	.content {
		max-width: 62rem;
		margin: 0 auto;
		padding: 1.5rem 1rem 3rem;
		display: flex;
		flex-direction: column;
		gap: 1rem;
	}

	/* .content already spaces its cards with `gap`; the global .card + .card
	   margin would double that gap before the name card when invites show. */
	.content > .card {
		margin-top: 0;
	}

	.hero h1 {
		font-size: 36px; /* display-small, tokens.css:164 */
		line-height: 44px;
		font-weight: 400;
	}

	.columns {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
		gap: 1rem;
	}

	/* Input grows, the commit button sits beside it on wide screens and wraps below on narrow. */
	.name-row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		max-width: 30rem;
	}

	.name-row input {
		flex: 1 1 12rem;
		min-width: 0;
	}

	.name-row button {
		flex: 0 0 auto;
	}

	.hints {
		margin: 0;
		padding-left: 1.2rem;
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
	}
</style>
