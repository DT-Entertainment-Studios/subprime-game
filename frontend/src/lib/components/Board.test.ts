import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/svelte';
import Board from './Board.svelte';
import type { BoardTile, GameState } from '#lib/types';

/** A minimal-but-complete 40-tile board (corners + buyable fields). */
function board(): BoardTile[] {
	const tiles: BoardTile[] = [];
	for (let index = 0; index < 40; index++) {
		if (index % 10 === 0) {
			const type = index === 0 ? 'go' : index === 10 ? 'jail' : index === 20 ? 'parking' : 'gotojail';
			tiles.push({ index, name: `Feld ${index}`, type });
		} else {
			tiles.push({
				index,
				name: index === 1 ? 'Zollgasse' : `Straße ${index}`,
				type: 'street',
				group: 'braun',
				price: 60,
				rents: [2, 10, 30, 90, 160, 250],
				build: 50,
				sell: 42
			});
		}
	}
	return tiles;
}

function game(): GameState {
	return {
		phase: 'playing',
		rules: {
			minPlayers: 2,
			maxPlayers: 8,
			startingCash: 1500,
			losSalary: 200,
			jailFine: 50,
			auctionSeconds: 15,
		},
		board: board(),
		players: [
			{
				id: 'user-0',
				name: 'Anton',
				color: 'blau',
				seat: 0,
				cash: 1500,
				liquidationValue: 1500,
				position: 0,
				inJail: false,
				jailAttempts: 0,
				jailCards: 0,
				bankrupt: false,
				connected: true,
				netWorth: 1500,
				stats: {
					rentCollected: 0,
					rentPaid: 0,
					propertiesBought: 0,
					propertiesSold: 0,
					housesBuilt: 0,
					trades: 0
				}
			}
		],
		tiles: Array.from({ length: 40 }, () => ({ owner: -1, houses: 0, mortgaged: false })),
		current: 0,
		debtor: -1,
		turnPhase: 'awaiting_roll',
		dice: [3, 4],
		doubles: 0,
		hasRolled: false,
		trades: [],
		events: [],
		winner: -1
	};
}

/** Two seats with fields 1–2 owned by seat 0, field 3 by seat 1. */
function focusGame(): GameState {
	const state = game();
	state.players.push({
		...state.players[0],
		id: 'user-1',
		name: 'Berta',
		seat: 1,
		netWorth: 2200
	});
	state.tiles = state.tiles.map((tile, index) => ({
		...tile,
		owner: index === 1 || index === 2 ? 0 : index === 3 ? 1 : -1
	}));
	return state;
}

function auctionGame(liquidationValue: number, cash = 20): GameState {
	const state = game();
	state.players[0].cash = cash;
	state.players[0].liquidationValue = liquidationValue;
	state.auction = {
		tile: 1,
		bid: 0,
		bidder: -1,
		minBid: 20,
		endsAt: new Date(Date.now() + 15_000).toISOString(),
		history: []
	};
	return state;
}

/**
 * The `board()` fixture puts every buyable tile in group 'braun', so the tile
 * at index 1 only counts as "completing" once all other 35 braun tiles are
 * owned by seat 0. Own those here, leaving the auction tile itself with the
 * bank, so `completesGroup` becomes true like the backend's wouldCompleteGroup.
 */
function completingAuctionGame(liquidationValue: number, cash = 20): GameState {
	const state = auctionGame(liquidationValue, cash);
	for (const tile of state.board) {
		if (tile.index !== state.auction!.tile && tile.group === 'braun') {
			state.tiles[tile.index].owner = 0;
		}
	}
	return state;
}

/** Two seats, one of them in debt; `debtorSeat` selects who owes. */
function debtGame(debtorSeat: number): GameState {
	const state = game();
	state.turnPhase = 'awaiting_debt';
	state.debtor = debtorSeat;
	state.players.push({
		...state.players[0],
		id: 'user-1',
		name: 'Berta',
		seat: 1,
		cash: -100,
		liquidationValue: 200
	});
	if (debtorSeat === 0) {
		state.players[0].cash = -100;
		state.players[0].liquidationValue = 200;
	}
	return state;
}

describe('Board', () => {
	it('opens the tile detail card when a field is clicked', async () => {
		render(Board, { game: game(), isMyTurn: false, isDebtor: false, me: null, onIntent: () => {} });

		// 'Straße 5' carries no soft hyphen from breakName().
		fireEvent.click(screen.getByText('Straße 5'));

		const dialog = await screen.findByRole('dialog', { name: 'Feld Straße 5' });
		expect(dialog).toBeInTheDocument();
		expect(dialog.textContent).toContain('Mieten');
		expect(dialog.textContent).toContain('2 GE');
	});

	it('offers the Pannenhilfe action in the jail phase', () => {
		const state = game();
		state.turnPhase = 'awaiting_jail';
		state.players[0].inJail = true;
		state.players[0].jailCards = 1;
		render(Board, { game: state, isMyTurn: true, isDebtor: false, me: state.players[0], onIntent: () => {} });

		expect(screen.getByRole('button', { name: 'Pannenhilfe verwenden' })).toBeInTheDocument();
	});

	it('shows the roll button before the third jail attempt', () => {
		const state = game();
		state.turnPhase = 'awaiting_jail';
		state.players[0].inJail = true;
		state.players[0].jailAttempts = 2;
		state.players[0].jailCards = 1;
		render(Board, { game: state, isMyTurn: true, isDebtor: false, me: state.players[0], onIntent: () => {} });

		expect(screen.getByRole('button', { name: 'Startversuch (Pasch)' })).toBeInTheDocument();
	});

	it('offers card or payment after the third failed jail roll', async () => {
		const state = game();
		state.turnPhase = 'awaiting_jail';
		state.players[0].inJail = true;
		state.players[0].jailAttempts = 3;
		state.players[0].jailCards = 1;
		state.players[0].cash = 0;
		state.hasRolled = true;
		const onIntent = vi.fn();
		render(Board, { game: state, isMyTurn: true, isDebtor: false, me: state.players[0], onIntent });

		expect(screen.queryByRole('button', { name: 'Startversuch (Pasch)' })).toBeNull();
		expect(screen.getByRole('button', { name: 'Pannenhilfe verwenden' })).toBeEnabled();
		// Forced-pay semantics at the pause: payment is not cash-gated.
		expect(screen.getByRole('button', { name: 'Reparatur 50 GE' })).toBeEnabled();

		await fireEvent.click(screen.getByRole('button', { name: 'Pannenhilfe verwenden' }));
		expect(onIntent).toHaveBeenCalledWith({ type: 'jail_option', option: 'card' });
		await fireEvent.click(screen.getByRole('button', { name: 'Reparatur 50 GE' }));
		expect(onIntent).toHaveBeenCalledWith({ type: 'jail_option', option: 'pay' });
	});

	it('keeps the debt confirmation in two reserved grid tracks', async () => {
		const state = game();
		state.turnPhase = 'awaiting_debt';
		state.players[0].cash = -50;
		const onIntent = vi.fn();
		render(Board, {
			game: state,
			isMyTurn: true,
			isDebtor: true,
			debtor: state.players[0],
			me: state.players[0],
			onIntent
		});

		const trigger = screen.getByRole('button', { name: 'Aufgeben' });
		const cancel = screen.getByText('Abbrechen');
		const confirm = screen.getByText('Ja, aufgeben');
		const warning = screen.getByText(/Wirklich aufgeben\?/);
		expect(trigger).not.toHaveClass('slot-hidden');
		expect(trigger).toHaveClass('toggle');
		expect(cancel).toHaveClass('slot-hidden', 'toggle');
		expect(cancel).toBeDisabled();
		expect(cancel).toHaveAttribute('aria-hidden', 'true');
		expect(cancel).toHaveAttribute('tabindex', '-1');
		expect(confirm).toHaveClass('slot-hidden', 'confirm');
		expect(confirm).toBeDisabled();
		expect(warning).toHaveAttribute('aria-hidden', 'true');
		// Track 1 overlays the toggle buttons; track 2 holds the confirmation.
		expect(trigger.parentElement).toBe(cancel.parentElement);
		expect(cancel.parentElement).toBe(confirm.parentElement);
		expect(trigger.parentElement).toHaveClass('debt-actions');

		await fireEvent.click(trigger);

		expect(screen.queryByRole('button', { name: 'Aufgeben' })).toBeNull();
		expect(screen.getByRole('button', { name: 'Abbrechen' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Ja, aufgeben' })).toBeInTheDocument();
		expect(warning).not.toHaveAttribute('aria-hidden');

		await fireEvent.click(screen.getByRole('button', { name: 'Ja, aufgeben' }));
		expect(onIntent).toHaveBeenCalledWith({ type: 'give_up' });
	});

	it('bids in 20-steps with separate minus and plus buttons', async () => {
		const state = game();
		state.auction = {
			tile: 1,
			bid: 0,
			bidder: -1,
			minBid: 20,
			endsAt: new Date(Date.now() + 15_000).toISOString(),
			history: []
		};
		const onIntent = vi.fn();
		render(Board, { game: state, isMyTurn: false, isDebtor: false, me: state.players[0], onIntent });

		const minus = screen.getByRole('button', { name: 'Gebot um 20 senken' });
		const plus = screen.getByRole('button', { name: 'Gebot um 20 erhöhen' });
		expect(minus).toBeDisabled();

		await fireEvent.click(plus);
		expect(minus).toBeEnabled();
		await fireEvent.click(screen.getByRole('button', { name: 'Bieten' }));

		expect(onIntent).toHaveBeenCalledWith({ type: 'bid', amount: 40 });
	});

	it('allows a bid above cash when the liquidation value covers it', async () => {
		const state = auctionGame(200);
		const onIntent = vi.fn();
		render(Board, { game: state, isMyTurn: false, isDebtor: false, me: state.players[0], onIntent });

		const plus = screen.getByRole('button', { name: 'Gebot um 20 erhöhen' });
		await fireEvent.click(plus);
		await fireEvent.click(plus); // 60 GE, above the 20 GE cash balance
		expect(plus).toBeEnabled();
		await fireEvent.click(screen.getByRole('button', { name: 'Bieten' }));

		expect(onIntent).toHaveBeenCalledWith({ type: 'bid', amount: 60 });
		expect(screen.getByText(/Verkauf und Hypotheken zählen mit/)).toBeInTheDocument();
	});

	it('limits the +20 step by liquidation value, not by cash', async () => {
		const state = auctionGame(40);
		render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: false,
			me: state.players[0],
			onIntent: () => {}
		});

		const plus = screen.getByRole('button', { name: 'Gebot um 20 erhöhen' });
		expect(plus).toBeEnabled();
		await fireEvent.click(plus); // bid 40, liquidation value exhausted
		expect(plus).toBeDisabled();
		expect(screen.queryByText(/vervollständigt deine Farbgruppe/)).toBeNull();
	});

	it('caps a group-completing bid at the affordable 120 % price (120 GE -> 100 GE)', async () => {
		const state = completingAuctionGame(120);
		const onIntent = vi.fn();
		render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: false,
			me: state.players[0],
			onIntent
		});

		const plus = screen.getByRole('button', { name: 'Gebot um 20 erhöhen' });
		const submit = screen.getByRole('button', { name: 'Bieten' });
		for (let step = 0; step < 4; step++) await fireEvent.click(plus); // 20 -> 40 -> 60 -> 80 -> 100

		expect(screen.getByText('100 GE')).toBeInTheDocument();
		expect(plus).toBeDisabled(); // a 120 GE bid would cost 144 GE
		expect(submit).toBeEnabled();
		expect(screen.getByText(/vervollständigt deine Farbgruppe/)).toBeInTheDocument();

		await fireEvent.click(submit);
		expect(onIntent).toHaveBeenCalledWith({ type: 'bid', amount: 100 });
	});

	it('caps a group-completing bid at 80 GE when liquidation is 119 GE', async () => {
		const state = completingAuctionGame(119);
		render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: false,
			me: state.players[0],
			onIntent: () => {}
		});

		const plus = screen.getByRole('button', { name: 'Gebot um 20 erhöhen' });
		for (let step = 0; step < 3; step++) await fireEvent.click(plus); // 20 -> 40 -> 60 -> 80

		expect(screen.getByText('80 GE')).toBeInTheDocument();
		expect(plus).toBeDisabled(); // cannot reach 100 GE
	});

	it('hides bid controls when a group-completing bid cannot cover the minimum', () => {
		const state = completingAuctionGame(20); // maxBid floor(20/24)*20 = 0
		render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: false,
			me: state.players[0],
			onIntent: () => {}
		});

		expect(screen.queryByRole('button', { name: 'Bieten' })).toBeNull();
		expect(screen.getByText('Du kannst gerade nicht bieten.')).toBeInTheDocument();
	});

	it('hides bid controls when a raised current bid exceeds the group-completing cap', () => {
		const state = completingAuctionGame(120); // maxBid 100
		state.auction!.bid = 100; // bidStep = 120 > maxBid
		state.auction!.bidder = 1; // a different seat so the bidder guard does not trigger
		render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: false,
			me: state.players[0],
			onIntent: () => {}
		});

		expect(screen.queryByRole('button', { name: 'Bieten' })).toBeNull();
		expect(screen.getByText('Du kannst gerade nicht bieten.')).toBeInTheDocument();
	});

	it('disables Bieten with no intent when the selected bid exceeds a shrunken cap', async () => {
		const first = completingAuctionGame(200); // maxBid 160
		const onIntent = vi.fn();
		const { rerender } = render(Board, {
			game: first,
			isMyTurn: false,
			isDebtor: false,
			me: first.players[0],
			onIntent
		});

		const plus = screen.getByRole('button', { name: 'Gebot um 20 erhöhen' });
		for (let step = 0; step < 5; step++) await fireEvent.click(plus); // bidAmount = 120

		// A fresh top-level game with a lower cap; bidAmount persists inside the component.
		const second = completingAuctionGame(120); // maxBid 100
		await rerender({
			game: second,
			isMyTurn: false,
			isDebtor: false,
			me: second.players[0],
			onIntent
		});

		const submit = screen.getByRole('button', { name: 'Bieten' });
		expect(submit).toBeDisabled();
		await fireEvent.click(submit);
		expect(onIntent).not.toHaveBeenCalled();
	});

	it('hides bid controls when the liquidation value is below the minimum bid', () => {
		const state = auctionGame(10, 10);
		render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: false,
			me: state.players[0],
			onIntent: () => {}
		});

		expect(screen.queryByRole('button', { name: 'Bieten' })).toBeNull();
		expect(screen.getByText('Du kannst gerade nicht bieten.')).toBeInTheDocument();
	});

	it('names a foreign debtor and reports the blocked game', () => {
		const state = debtGame(1);
		render(Board, {
			game: state,
			isMyTurn: true,
			isDebtor: false,
			me: state.players[0],
			debtor: state.players[1],
			onIntent: () => {}
		});

		expect(screen.getByText(/Berta muss Schulden begleichen/)).toBeInTheDocument();
		expect(screen.getByText(/Das Spiel ist blockiert/)).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Aufgeben' })).toBeNull();
	});

	it('offers the two-step give-up only to the debtor', async () => {
		const state = debtGame(0);
		render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: true,
			me: state.players[0],
			debtor: state.players[0],
			onIntent: () => {}
		});

		expect(screen.getByText(/Du hast 100 GE Schulden/)).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Aufgeben' }));
		expect(screen.getByText(/Wirklich aufgeben/)).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Ja, aufgeben' })).toBeInTheDocument();
	});

	it('resets the give-up confirmation when the debtor changes', async () => {
		const state = debtGame(0);
		const { rerender } = render(Board, {
			game: state,
			isMyTurn: false,
			isDebtor: true,
			me: state.players[0],
			debtor: state.players[0],
			onIntent: () => {}
		});

		await fireEvent.click(screen.getByRole('button', { name: 'Aufgeben' }));
		expect(screen.getByRole('button', { name: 'Ja, aufgeben' })).toBeInTheDocument();

		await rerender({
			game: state,
			isMyTurn: true,
			isDebtor: false,
			me: state.players[0],
			debtor: state.players[1],
			onIntent: () => {}
		});

		expect(screen.queryByRole('button', { name: 'Ja, aufgeben' })).toBeNull();
		expect(screen.queryByText(/Wirklich aufgeben/)).toBeNull();
		expect(screen.getByText(/Berta muss Schulden begleichen/)).toBeInTheDocument();
	});
});

describe('Board seat focus', () => {
	const state = focusGame();
	const props = (selectedSeat: number | null) => ({
		game: state,
		isMyTurn: false,
		isDebtor: false,
		me: null,
		selectedSeat,
		onIntent: () => {}
	});

	function tileAt(container: HTMLElement, index: number): HTMLElement {
		return container.querySelector<HTMLElement>(`.tile[data-index="${index}"]`) as HTMLElement;
	}

	it('highlights only the selected seat’s fields and fades every other field', () => {
		const { container } = render(Board, props(0));

		expect(tileAt(container, 1)).toHaveClass('highlighted');
		expect(tileAt(container, 2)).toHaveClass('highlighted');
		expect(tileAt(container, 1)).not.toHaveClass('faded');
		expect(tileAt(container, 3)).toHaveClass('faded');
		expect(tileAt(container, 4)).toHaveClass('faded'); // unowned
		expect(tileAt(container, 3)).not.toHaveClass('highlighted');

		for (const tile of container.querySelectorAll('.tile')) {
			expect(tile.classList.contains('faded') && tile.classList.contains('highlighted')).toBe(false);
		}
		for (const untouched of ['.road', '.center', '.panel']) {
			expect(container.querySelector(untouched)).not.toHaveClass('faded');
		}
	});

	it('renders no flags without a selection', () => {
		const { container } = render(Board, props(null));

		expect(container.querySelectorAll('.tile.faded')).toHaveLength(0);
		expect(container.querySelectorAll('.tile.highlighted')).toHaveLength(0);
	});

	it('moves the flags when the selected seat changes', async () => {
		const { container, rerender } = render(Board, props(0));

		await rerender(props(1));

		expect(tileAt(container, 3)).toHaveClass('highlighted');
		expect(tileAt(container, 1)).toHaveClass('faded');
		expect(tileAt(container, 2)).toHaveClass('faded');
		expect(tileAt(container, 3)).not.toHaveClass('faded');
	});

	it('keeps a faded field clickable', async () => {
		const { container } = render(Board, props(0));
		expect(tileAt(container, 3)).toHaveClass('faded');

		await fireEvent.click(screen.getByText('Straße 3'));

		const dialog = await screen.findByRole('dialog', { name: 'Feld Straße 3' });
		expect(dialog).toBeInTheDocument();
	});
});
