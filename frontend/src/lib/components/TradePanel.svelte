<script lang="ts">
	import type { BoardTile, GameState, Intent, Player, TradeOffer, TradeTransfer } from '#lib/types';
	import { formatMoney, groupColor, groupLabel, isPreFirstRoll, STREET_GROUPS, tokenColor } from '#lib/format';
	import { CARD_COLOR, joinSeats, tradeTransferItem, tradeTransfersBySender } from '#lib/trade';
	import { tradeUI, type CashRow } from '#lib/trade-ui.svelte';
	import TradeChips from './TradeChips.svelte';
	import TradeDetails from './TradeDetails.svelte';
	import IconGasStation from '@tabler/icons-svelte/icons/gas-station';
	import IconBolt from '@tabler/icons-svelte/icons/bolt';
	import IconDroplet from '@tabler/icons-svelte/icons/droplet';
	import IconTool from '@tabler/icons-svelte/icons/tool';
	import IconX from '@tabler/icons-svelte/icons/x';

	let {
		game,
		me,
		onIntent
	}: {
		game: GameState;
		me: Player;
		onIntent: (intent: Intent) => void;
	} = $props();

	// The form draft (tradeUI.selectedSeats, tradeUI.tileTargets, tradeUI.cardTargets, tradeUI.cashRows,
	// tradeUI.counterTo) lives in the tradeUI store so it survives unmount on close.

	let panelEl: HTMLElement | undefined = $state();

	const partners = $derived(game.players.filter((p) => p.seat !== me.seat && !p.bankrupt));
	const openTrades = $derived(game.trades.filter((t) => t.status === 'open'));
	const participants = $derived(
		[me.seat, ...tradeUI.selectedSeats]
			.filter((seat) => game.players[seat] && !game.players[seat].bankrupt)
			.filter((seat, i, all) => all.indexOf(seat) === i)
			.sort((a, b) => a - b)
	);

	// The deal as it would be sent: every selected object becomes one directed
	// transfer, filtered against the current owners so a stale selection never
	// produces an invalid offer.
	const transfers = $derived.by(() => {
		const list: TradeTransfer[] = [];
		for (const [key, to] of Object.entries(tradeUI.tileTargets)) {
			const tile = Number(key);
			const state = game.tiles[tile];
			if (!state || state.houses > 0) continue;
			if (!participants.includes(state.owner) || !participants.includes(to)) continue;
			list.push({ from: state.owner, to, kind: 'tile', tile });
		}
		for (const [key, to] of Object.entries(tradeUI.cardTargets)) {
			const [fromRaw, slotRaw] = key.split(':');
			const from = Number(fromRaw);
			const slot = Number(slotRaw);
			if (!participants.includes(from) || !participants.includes(to)) continue;
			if (slot >= (game.players[from]?.jailCards ?? 0)) continue;
			list.push({ from, to, kind: 'card', cards: 1 });
		}
		for (const row of tradeUI.cashRows) {
			if (row.amount <= 0) continue;
			if (!participants.includes(row.from) || !participants.includes(row.to)) continue;
			list.push({ from: row.from, to: row.to, kind: 'cash', cash: row.amount });
		}
		return list;
	});

	// Seats that actually appear in a transfer (sender or recipient), unlike
	// the picker-selected participants above.
	const effectiveParticipants = $derived.by(() =>
		[...new Set(transfers.flatMap((t) => [t.from, t.to]))].sort((a, b) => a - b)
	);

	const cashTotals = $derived.by(() => {
		const totals: Record<number, number> = {};
		for (const row of tradeUI.cashRows) {
			if (row.amount > 0) totals[row.from] = (totals[row.from] ?? 0) + row.amount;
		}
		return totals;
	});

	const overspent = $derived(
		Object.entries(cashTotals)
			.map(([seat, sum]) => ({ seat: Number(seat), sum }))
			.filter(({ seat, sum }) => sum > (game.players[seat]?.cash ?? 0))
	);

	const preRoll = $derived(isPreFirstRoll(game));
	const canSubmit = $derived(
		participants.length >= 2 &&
			transfers.length > 0 &&
			overspent.length === 0 &&
			preRoll &&
			effectiveParticipants.includes(game.current) &&
			effectiveParticipants.includes(me.seat)
	);

	/** Why sending is currently blocked, or null when no transfer exists yet. */
	const sendHint = $derived.by(() => {
		if (transfers.length === 0) return null;
		if (!effectiveParticipants.includes(me.seat))
			return 'Du bist in diesem Angebot nicht beteiligt.';
		if (!effectiveParticipants.includes(game.current))
			return 'Der aktive Spieler muss im Angebot vorkommen.';
		if (!preRoll) return 'Senden kannst du nur vor dem ersten Wurf des aktiven Spielers.';
		return null;
	});

	interface TradeSection {
		key: string;
		label: string;
		color: string;
		icon: '' | 'gas' | 'bolt' | 'tool';
		tiles: BoardTile[];
		cards: number;
	}

	function tradeable(seat: number) {
		return game.board.filter((tile) => game.tiles[tile.index].owner === seat && game.tiles[tile.index].houses === 0);
	}

	/** All selectable trade objects of a seat, grouped by colour group. */
	function sectionsFor(seat: number): TradeSection[] {
		const owned = [...tradeable(seat)].sort((a, b) => a.index - b.index);
		const result: TradeSection[] = [];
		if (owned.some((t) => t.type === 'tankstelle')) {
			result.push({ key: 'tankstelle', label: groupLabel('tankstelle'), color: groupColor('tankstelle'), icon: 'gas', tiles: owned.filter((t) => t.type === 'tankstelle'), cards: 0 });
		}
		if (owned.some((t) => t.type === 'utility')) {
			result.push({ key: 'versorger', label: groupLabel('versorger'), color: groupColor('versorger'), icon: 'bolt', tiles: owned.filter((t) => t.type === 'utility'), cards: 0 });
		}
		for (const group of STREET_GROUPS) {
			const tiles = owned.filter((t) => t.group === group);
			if (tiles.length > 0) {
				result.push({ key: group, label: groupLabel(group), color: groupColor(group), icon: '', tiles, cards: 0 });
			}
		}
		const cards = game.players[seat]?.jailCards ?? 0;
		if (cards > 0) {
			result.push({ key: 'cards', label: 'Pannenhilfen', color: CARD_COLOR, icon: 'tool', tiles: [], cards });
		}
		return result;
	}

	function sectionCount(section: TradeSection, seat: number): { have: number; total: number } {
		let have = section.tiles.filter((t) => tradeUI.tileTargets[t.index] !== undefined).length;
		if (section.cards > 0) {
			for (let slot = 0; slot < section.cards; slot++) {
				if (tradeUI.cardTargets[`${seat}:${slot}`] !== undefined) have++;
			}
		}
		return { have, total: section.tiles.length + section.cards };
	}

	/** All co-players a payer may send something to. */
	function recipients(seat: number): Player[] {
		return participants
			.filter((s) => s !== seat)
			.map((s) => game.players[s])
			.filter((p): p is Player => Boolean(p));
	}

	function defaultRecipient(seat: number): number {
		return recipients(seat)[0]?.seat ?? -1;
	}

	function toggleSeat(seat: number): void {
		if (tradeUI.selectedSeats.includes(seat)) {
			tradeUI.selectedSeats = tradeUI.selectedSeats.filter((s) => s !== seat);
			// A seat leaving the deal must not stay selected as giver or recipient.
			for (const key of Object.keys(tradeUI.tileTargets)) {
				const tile = Number(key);
				if (tradeUI.tileTargets[key] === seat || game.tiles[tile]?.owner === seat) delete tradeUI.tileTargets[key];
			}
			for (const key of Object.keys(tradeUI.cardTargets)) {
				if (tradeUI.cardTargets[key] === seat || Number(key.split(':')[0]) === seat) delete tradeUI.cardTargets[key];
			}
			tradeUI.cashRows = tradeUI.cashRows.filter((row) => row.from !== seat && row.to !== seat);
		} else {
			tradeUI.selectedSeats = [...tradeUI.selectedSeats, seat];
		}
	}

	function toggleTile(seat: number, tile: number): void {
		const key = String(tile);
		if (tradeUI.tileTargets[key] === undefined) tradeUI.tileTargets[key] = defaultRecipient(seat);
		else delete tradeUI.tileTargets[key];
	}

	function toggleCard(seat: number, slot: number): void {
		const key = `${seat}:${slot}`;
		if (tradeUI.cardTargets[key] === undefined) tradeUI.cardTargets[key] = defaultRecipient(seat);
		else delete tradeUI.cardTargets[key];
	}

	function addCashRow(from: number): void {
		const to = availableCashRecipients(from)[0]?.seat;
		if (to === undefined) return;
		tradeUI.cashRows = [...tradeUI.cashRows, { id: tradeUI.nextCashId++, from, to, amount: 0 }];
	}

	/** Cash recipients not already used by another cash row of this payer. */
	function availableCashRecipients(from: number, exceptRow = -1): Player[] {
		return recipients(from).filter(
			(player) => !tradeUI.cashRows.some((row) => row.from === from && row.to === player.seat && row.id !== exceptRow)
		);
	}

	function removeCashRow(id: number): void {
		tradeUI.cashRows = tradeUI.cashRows.filter((row) => row.id !== id);
	}

	function parseAmount(raw: string): number {
		const parsed = Number(String(raw).replace(',', '.'));
		return Number.isFinite(parsed) ? Math.max(0, Math.trunc(parsed)) : 0;
	}

	function rowsFor(seat: number): CashRow[] {
		return tradeUI.cashRows.filter((row) => row.from === seat);
	}

	function waitingFor(trade: TradeOffer): number[] {
		return trade.participants.filter((seat) => !trade.accepted.includes(seat));
	}

	function resetForm(): void {
		tradeUI.resetDraft();
	}

	/**
	 * Prefills a counter-offer from an open offer: same participants and the
	 * same directions, so the countering player can adjust the deal instead of
	 * rebuilding it. Only objects that are still tradeable are carried over.
	 */
	function startCounter(trade: TradeOffer): void {
		if (!trade.participants.includes(me.seat)) return;
		resetForm();
		tradeUI.counterTo = trade.id;
		const active = trade.participants.filter((seat) => seat >= 0 && seat < game.players.length && !game.players[seat].bankrupt);
		tradeUI.selectedSeats = active.filter((seat) => seat !== me.seat);
		const cardCursor: Record<number, number> = {};
		for (const transfer of trade.transfers) {
			if (!active.includes(transfer.from) || !active.includes(transfer.to)) continue;
			switch (transfer.kind) {
				case 'tile': {
					const tile = transfer.tile ?? -1;
					const state = game.tiles[tile];
					if (state && state.owner === transfer.from && state.houses === 0) {
						tradeUI.tileTargets[String(tile)] = transfer.to;
					}
					break;
				}
				case 'card': {
					const have = game.players[transfer.from]?.jailCards ?? 0;
					for (let n = 0; n < (transfer.cards ?? 0); n++) {
						const slot = cardCursor[transfer.from] ?? 0;
						if (slot >= have) break;
						tradeUI.cardTargets[`${transfer.from}:${slot}`] = transfer.to;
						cardCursor[transfer.from] = slot + 1;
					}
					break;
				}
				case 'cash': {
					const amount = Math.max(0, transfer.cash ?? 0);
					const existing = tradeUI.cashRows.find((row) => row.from === transfer.from && row.to === transfer.to);
					if (existing) existing.amount += amount;
					else tradeUI.cashRows = [...tradeUI.cashRows, { id: tradeUI.nextCashId++, from: transfer.from, to: transfer.to, amount }];
					break;
				}
			}
		}
	}

	// Consumes a counter request that was opened from a popup.
	$effect(() => {
		const request = tradeUI.counterRespond;
		if (!request) return;
		tradeUI.counterRespond = null;
		const trade = game.trades.find((t) => t.id === request);
		if (trade && trade.status === 'open') startCounter(trade);
	});

	function close(): void {
		tradeUI.panelOpen = false;
		tradeUI.counterRespond = null;
	}

	function backdrop(event: MouseEvent): void {
		if (event.target === event.currentTarget) close();
	}

	function submit(): void {
		if (!canSubmit) return;
		onIntent({
			type: 'propose_trade',
			trade: {
				transfers,
				...(tradeUI.counterTo ? { counterTo: tradeUI.counterTo } : {})
			}
		});
		// The draft is intentionally kept: never auto-clear on send.
	}

	// The modal owns the viewport while it is open, like the tile card.
	$effect(() => {
		panelEl?.focus();
		document.body.style.overflow = 'hidden';
		return () => {
			document.body.style.overflow = '';
		};
	});
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} />

<!-- The backdrop only closes on click; keyboard users close with Escape or the
     close button, so the pointer-only interaction is intentional here. -->
<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="backdrop" onclick={backdrop}>
	<div
		class="panel"
		bind:this={panelEl}
		role="dialog"
		aria-modal="true"
		aria-label={tradeUI.counterTo ? 'Gegenangebot' : 'Handel'}
		tabindex="-1"
	>
		<header class="panel-head">
			<div class="titles">
				<h2>{tradeUI.counterTo ? 'Gegenangebot' : 'Handel'}</h2>
				<p class="muted hint">
					{#if tradeUI.counterTo}
						Du arbeitest ein offenes Angebot um. Beim Absenden wird es ersetzt und alle anderen müssen erneut zustimmen.
					{:else}
						Tausche Felder, Bargeld und Pannenhilfen mit beliebig vielen Spielern. Jeder ausgewählte Gegenstand braucht einen Empfänger.
					{/if}
				</p>
			</div>
			<button class="plain close" aria-label="Handel schließen" onclick={close}>
				<IconX stroke={2} />
			</button>
		</header>

		{#if openTrades.length > 0}
			<section class="offers">
				<h3>Offene Angebote</h3>
				{#each openTrades as trade (trade.id)}
					<div class="offer">
						<div class="row between">
							<strong>{game.players[trade.from]?.name ?? '?'}</strong>
							<span class="muted">{joinSeats(game, trade.participants)}</span>
						</div>
						<TradeDetails {game} {trade} />
						{#if trade.participants.includes(me.seat)}
							{#if trade.from === me.seat}
								<div class="row between">
									<p class="muted waiting">Wartet auf die Zustimmung von {joinSeats(game, waitingFor(trade))}.</p>
									<button class="plain" onclick={() => onIntent({ type: 'respond_trade', tradeId: trade.id, accept: false })}>
										Angebot zurückziehen
									</button>
								</div>
							{:else if trade.accepted.includes(me.seat)}
								<p class="muted waiting">Du hast zugestimmt. Wartet auf {joinSeats(game, waitingFor(trade))}.</p>
							{:else}
								<div class="row">
									<button class="plain" onclick={() => onIntent({ type: 'respond_trade', tradeId: trade.id, accept: false })}>Ablehnen</button>
									<button class="plain" onclick={() => startCounter(trade)}>Gegenangebot</button>
									<button class="primary" disabled={!preRoll || !trade.participants.includes(game.current)} onclick={() => onIntent({ type: 'respond_trade', tradeId: trade.id, accept: true })}>Annehmen</button>
								</div>
							{/if}
						{:else}
							<p class="muted waiting">Du bist an diesem Angebot nicht beteiligt.</p>
						{/if}
					</div>
				{/each}
			</section>
		{/if}

		<section class="builder">
			<h3>Neues Angebot</h3>
			{#if sendHint}<p class="muted hint">{sendHint}</p>{/if}
			{#if partners.length === 0}
				<p class="muted">Keine Mitspieler verfügbar.</p>
			{:else}
				<fieldset class="fresh-form">
				<div class="participant-picker">
					<span class="picker-label">Beteiligte</span>
					{#each partners as player (player.seat)}
						<label class="seat-check">
							<input
								type="checkbox"
								checked={tradeUI.selectedSeats.includes(player.seat)}
								onchange={() => toggleSeat(player.seat)}
							/>
							<span class="seat-dot" style="background: {tokenColor(player.color)}"></span>
							<span>{player.name}</span>
						</label>
					{/each}
				</div>

				{#if participants.length < 2}
					<p class="muted hint">Wähle mindestens einen Mitspieler aus.</p>
				{:else}
					<div class="sides">
						{#each participants as seat (seat)}
							{@const owner = game.players[seat]}
							{#if owner}
								{@render payerBlock(owner)}
							{/if}
						{/each}
					</div>

					{#each overspent as { seat, sum } (seat)}
						<p class="warn">
							{game.players[seat]?.name}: {formatMoney(sum)} übersteigt das verfügbare Bargeld ({formatMoney(game.players[seat]?.cash)}).
						</p>
					{/each}

					{#if transfers.length > 0}
						<section class="preview">
							<h4>Vorschau</h4>
							{#each tradeTransfersBySender(transfers) as group (group.seat)}
								<div class="preview-group">
									<span class="preview-from">{game.players[group.seat]?.name ?? '?'} gibt</span>
									{#each group.transfers as transfer, i (i)}
										{@const item = tradeTransferItem(game, transfer)}
										{#if item}
											<span class="preview-to">an {game.players[transfer.to]?.name ?? '?'}:</span>
											<TradeChips items={[item]} />
										{/if}
									{/each}
								</div>
							{/each}
						</section>
					{/if}
				{/if}
				</fieldset>

				<div class="row foot">
					<button class="plain" onclick={resetForm}>Zurücksetzen</button>
					<button class="plain" onclick={close}>Schließen</button>
					<button class="primary" disabled={!canSubmit} onclick={submit}>
						{tradeUI.counterTo ? 'Gegenangebot senden' : 'Angebot senden'}
					</button>
				</div>
			{/if}
		</section>
	</div>
</div>

{#snippet payerBlock(owner: Player)}
	<div class="payer">
		<header class="payer-head">
			<strong>{owner.name}</strong>
			{#if owner.seat === me.seat}<span class="pill">du</span>{/if}
			<span class="badge cash">{formatMoney(owner.cash)}</span>
		</header>

		{#each sectionsFor(owner.seat) as section (section.key)}
			{@const picked = sectionCount(section, owner.seat)}
			<section class="obj-group" style="--accent: {section.color}">
				<header>
					{#if section.icon === 'gas'}
						<span class="badge icon"><IconGasStation stroke={2} /></span>
					{:else if section.icon === 'bolt'}
						<span class="badge icon"><IconBolt stroke={2} /></span>
					{:else if section.icon === 'tool'}
						<span class="badge icon"><IconTool stroke={2} /></span>
					{:else}
						<span class="badge swatch"></span>
					{/if}
					<strong>{section.label}</strong>
					<span class="count">{picked.have}/{picked.total}</span>
				</header>
				<ul>
					{#each section.tiles as tile (tile.index)}
						<li>
							<div class="line">
								<label class="check">
									<input
										type="checkbox"
										checked={tradeUI.tileTargets[tile.index] !== undefined}
										onchange={() => toggleTile(owner.seat, tile.index)}
									/>
									{#if tile.type === 'utility'}
										<span class="badge icon small" title={groupLabel('versorger')}>
											{#if tile.name.includes('Wasser')}<IconDroplet stroke={2} />{:else}<IconBolt stroke={2} />{/if}
										</span>
									{:else if tile.type === 'tankstelle'}
										<span class="badge icon small" title={groupLabel('tankstelle')}><IconGasStation stroke={2} /></span>
									{:else}
										<span class="mini-swatch" style="background: {section.color}"></span>
									{/if}
									<span class="check-label">{tile.name}</span>
									<span class="price muted">{formatMoney(tile.price ?? 0)}</span>
								</label>
								{#if tradeUI.tileTargets[tile.index] !== undefined}
									<span class="to-label">an</span>
									<select
										class="recipient"
										aria-label="Empfänger für {tile.name}"
										value={tradeUI.tileTargets[tile.index]}
										onchange={(e) => (tradeUI.tileTargets[tile.index] = Number(e.currentTarget.value))}
									>
										{#each recipients(owner.seat) as player (player.seat)}
											<option value={player.seat}>{player.name}</option>
										{/each}
									</select>
								{/if}
							</div>
						</li>
					{/each}
					{#if section.cards > 0}
						{#each Array(section.cards) as _, slot (slot)}
							<li>
								<div class="line">
									<label class="check">
										<input
											type="checkbox"
											checked={tradeUI.cardTargets[`${owner.seat}:${slot}`] !== undefined}
											onchange={() => toggleCard(owner.seat, slot)}
										/>
										<span class="badge icon small pass" title="Pannenhilfe"><IconTool stroke={2} /></span>
										<span class="check-label">Pannenhilfe {section.cards > 1 ? slot + 1 : ''}</span>
									</label>
									{#if tradeUI.cardTargets[`${owner.seat}:${slot}`] !== undefined}
										<span class="to-label">an</span>
										<select
											class="recipient"
											aria-label="Empfänger für Pannenhilfe {section.cards > 1 ? slot + 1 : ''}"
											value={tradeUI.cardTargets[`${owner.seat}:${slot}`]}
											onchange={(e) => (tradeUI.cardTargets[`${owner.seat}:${slot}`] = Number(e.currentTarget.value))}
										>
											{#each recipients(owner.seat) as player (player.seat)}
												<option value={player.seat}>{player.name}</option>
											{/each}
										</select>
									{/if}
								</div>
							</li>
						{/each}
					{/if}
				</ul>
			</section>
		{:else}
			<p class="muted empty">– nichts zu tauschen –</p>
		{/each}

		{#each rowsFor(owner.seat) as row, i (row.id)}
			{#if i === 0}<p class="cash-label">Bargeld</p>{/if}
			<div class="cash-row">
				<input
					type="text"
					inputmode="numeric"
					pattern="[0-9]*"
					value={row.amount || ''}
					aria-label="Bargeldbetrag von {owner.name}"
					oninput={(e) => {
						const input = e.currentTarget;
						const amount = parseAmount(input.value);
						row.amount = amount;
						input.value = amount > 0 ? String(amount) : '';
					}}
				/>
				<span class="to-label">an</span>
				<select
					aria-label="Empfänger für Bargeld von {owner.name}"
					value={row.to}
					onchange={(e) => (row.to = Number(e.currentTarget.value))}
				>
					{#each availableCashRecipients(owner.seat, row.id) as player (player.seat)}
						<option value={player.seat}>{player.name}</option>
					{/each}
				</select>
				<button class="plain remove" aria-label="Bargeldposition entfernen" onclick={() => removeCashRow(row.id)}>
					<IconX stroke={2} />
				</button>
			</div>
		{/each}
		<button
			class="plain add"
			disabled={availableCashRecipients(owner.seat).length === 0}
			onclick={() => addCashRow(owner.seat)}
		>
			+ Bargeld
		</button>
	</div>
{/snippet}

<style>
	.backdrop {
		position: fixed;
		inset: 0;
		z-index: 60;
		display: flex;
		align-items: center;
		justify-content: center;
		padding: 1rem;
		background: color-mix(in srgb, var(--md-sys-color-scrim) 52%, transparent);
	}

	.panel {
		width: min(76rem, 96vw);
		max-height: min(56rem, 92vh);
		overflow-y: auto;
		outline: none;
		padding: 1rem 1.2rem 1.1rem;
		background: var(--md-sys-color-surface-container);
		border: 1px solid var(--md-sys-color-outline-variant);
		border-radius: var(--md-sys-shape-corner-large);
		box-shadow: 0 var(--md-sys-elevation-4) calc(var(--md-sys-elevation-5) * 3)
			color-mix(in srgb, var(--md-sys-color-shadow) 32%, transparent);
	}

	.panel-head {
		display: flex;
		align-items: flex-start;
		gap: 0.75rem;
		margin-bottom: 0.5rem;
	}

	.titles {
		flex: 1;
		min-width: 0;
	}

	.titles h2 {
		margin-bottom: 0.15rem;
	}

	.hint {
		font-size: 0.8rem;
		margin: 0.1rem 0 0.35rem;
	}

	.close {
		width: 2rem;
		height: 2rem;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		padding: 0;
		flex: 0 0 auto;
	}

	.close :global(svg) {
		width: 1rem;
		height: 1rem;
	}

	h3 {
		font-size: 15px;
		font-weight: 600;
		margin: 0.5rem 0 0.35rem;
	}

	h4 {
		margin: 0.35rem 0 0.3rem;
		font-size: 14px; /* title-small, tokens.css:170 */
		line-height: 20px;
		font-weight: 500;
	}

	.fresh-form {
		border: 0;
		margin: 0;
		padding: 0;
		min-width: 0;
	}

	.offers {
		margin-bottom: 0.5rem;
	}

	.offer {
		background: var(--md-sys-color-surface);
		border: 1px solid var(--md-sys-color-outline-variant);
		border-radius: var(--md-sys-shape-corner-small);
		padding: 0.45rem 0.55rem;
		margin-bottom: 0.4rem;
	}

	.waiting {
		font-size: 0.76rem;
		margin: 0.1rem 0 0;
	}

	.participant-picker {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 0.35rem 0.75rem;
		padding: 0.45rem 0.55rem;
		background: var(--md-sys-color-surface);
		border: 1px solid var(--md-sys-color-outline-variant);
		border-radius: var(--md-sys-shape-corner-small);
		margin-bottom: 0.5rem;
	}

	.picker-label {
		font-size: 12px; /* label-medium, tokens.css:175 */
		font-weight: 600;
		color: var(--md-sys-color-on-surface-variant);
	}

	.seat-check {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		margin: 0;
		font-size: 14px;
		color: var(--md-sys-color-on-surface);
		cursor: pointer;
	}

	.seat-check input {
		width: auto;
	}

	.seat-dot {
		width: 0.7rem;
		height: 0.7rem;
		border-radius: 50%;
		background: var(--md-sys-color-primary);
		flex: 0 0 auto;
	}

	.sides {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(20rem, 1fr));
		gap: 0.75rem;
		margin: 0.5rem 0;
		align-items: start;
	}

	.payer {
		border: 1px solid var(--md-sys-color-outline-variant);
		border-radius: var(--md-sys-shape-corner-medium);
		background: var(--md-sys-color-surface-container-low, var(--md-sys-color-surface));
		padding: 0.5rem 0.55rem;
	}

	.payer-head {
		display: flex;
		align-items: center;
		gap: 0.4rem;
		margin-bottom: 0.35rem;
	}

	.payer-head .cash {
		margin-left: auto;
	}

	.pill {
		background: var(--md-sys-color-primary-container);
		color: var(--md-sys-color-on-primary-container);
		border-radius: var(--md-sys-shape-corner-full);
		font-size: 0.68rem;
		font-weight: 700;
		padding: 0.05rem 0.45rem;
	}

	.obj-group {
		border: 1px solid var(--md-sys-color-outline-variant);
		border-radius: var(--md-sys-shape-corner-small);
		overflow: hidden;
		background: var(--md-sys-color-surface);
		margin-bottom: 0.35rem;
	}

	.obj-group header {
		display: flex;
		align-items: center;
		gap: 0.35rem;
		padding: 0.25rem 0.4rem;
		background: color-mix(in srgb, var(--accent) 26%, var(--md-sys-color-surface-container));
		border-bottom: 1px solid color-mix(in srgb, var(--accent) 45%, var(--md-sys-color-outline));
		font-size: 0.76rem;
	}

	.obj-group ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}

	.obj-group li {
		padding: 0.22rem 0.4rem;
		border-top: 1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 32%, transparent);
	}

	.count {
		margin-left: auto;
	}

	.line {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 0.3rem;
	}

	.badge {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		border: 1px solid color-mix(in srgb, var(--md-sys-color-shadow) 28%, transparent);
		flex: 0 0 auto;
		padding: 0;
	}

	.badge.icon {
		width: 1.05rem;
		height: 1.05rem;
		border-radius: 50%;
		background: var(--accent);
		color: var(--cd-ral9016);
	}

	.badge.icon :global(svg) {
		width: 0.7rem;
		height: 0.7rem;
	}

	.badge.swatch {
		width: 0.85rem;
		height: 0.85rem;
		border-radius: var(--md-sys-shape-corner-extra-small);
		background: var(--accent);
	}

	.badge.icon.small {
		width: 0.95rem;
		height: 0.95rem;
	}

	.check {
		display: flex;
		align-items: center;
		gap: 0.3rem;
		font-size: 12px; /* label-medium, tokens.css:175 */
		line-height: 16px;
		font-weight: 500;
		color: var(--md-sys-color-on-surface);
		flex: 1 1 11rem;
		min-width: 0;
		margin: 0;
	}

	.check input {
		width: auto;
	}

	.check-label {
		flex: 1 1 auto;
		min-width: 0;
	}

	.price {
		font-size: 0.7rem;
		white-space: nowrap;
	}

	.to-label {
		font-size: 11px; /* label-small, tokens.css:176 */
		color: var(--md-sys-color-on-surface-variant);
		white-space: nowrap;
	}

	.recipient,
	.cash-row select {
		width: auto;
		max-width: 10rem;
		padding: 0.2rem 0.35rem;
		font-size: 12px; /* label-medium, tokens.css:175 */
		line-height: 16px;
	}

	.mini-swatch {
		width: 0.7rem;
		height: 0.7rem;
		border-radius: var(--md-sys-shape-corner-extra-small);
		border: 1px solid color-mix(in srgb, var(--md-sys-color-shadow) 28%, transparent);
		flex: 0 0 auto;
	}

	.empty {
		font-size: 0.78rem;
	}

	.cash-row {
		display: grid;
		grid-template-columns: minmax(4.5rem, 1fr) auto minmax(6rem, 1fr) auto;
		align-items: center;
		gap: 0.3rem;
		margin-top: 0.3rem;
	}

	.cash-label {
		margin: 0.4rem 0 0;
		font-size: 11px; /* label-small, tokens.css:176 */
		line-height: 16px;
		color: var(--md-sys-color-on-surface-variant);
	}

	.cash-row input {
		padding: 0.3rem 0.4rem;
		font-size: 13px;
	}

	.remove {
		width: 1.7rem;
		height: 1.7rem;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		padding: 0;
	}

	.remove :global(svg) {
		width: 0.8rem;
		height: 0.8rem;
	}

	.add {
		margin-top: 0.35rem;
		font-size: 12px;
		padding: 0.25rem 0.6rem;
	}

	.warn {
		color: var(--md-sys-color-error);
		font-size: 0.8rem;
		margin: 0.2rem 0;
	}

	.preview {
		border: 1px solid var(--md-sys-color-outline-variant);
		border-radius: var(--md-sys-shape-corner-small);
		background: var(--md-sys-color-surface);
		padding: 0.35rem 0.55rem 0.45rem;
		margin: 0.5rem 0;
	}

	.preview-group {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 0.25rem 0.4rem;
		margin-bottom: 0.25rem;
	}

	.preview-from {
		font-size: 12px; /* label-medium, tokens.css:175 */
		font-weight: 600;
	}

	.preview-to {
		font-size: 11px; /* label-small, tokens.css:176 */
		color: var(--md-sys-color-on-surface-variant);
	}

	.foot {
		margin-top: 0.5rem;
	}
</style>
