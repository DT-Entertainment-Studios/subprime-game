import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/svelte';
import TradePopups from './TradePopups.svelte';
import type { GameState, Player, TradeOffer } from '#lib/types';

function player(seat: number, name: string): Player {
	return {
		id: `user-${seat}`,
		name,
		color: 'blau',
		seat,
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
	};
}

function offer(over: Partial<TradeOffer> = {}): TradeOffer {
	return {
		id: 'trade-1',
		from: 0,
		transfers: [{ from: 0, to: 1, kind: 'cash', cash: 50 }],
		participants: [0, 1],
		accepted: [0],
		status: 'open',
		createdAt: '2026-01-01T00:00:00Z',
		...over
	};
}

function game(trades: TradeOffer[] = []): GameState {
	return {
		phase: 'playing',
		rules: {
			minPlayers: 2,
			maxPlayers: 8,
			startingCash: 1500,
			losSalary: 200,
			jailFine: 50,
			auctionSeconds: 15
		},
		board: [{ index: 0, name: 'Los', type: 'go' }],
		players: [player(0, 'Anton'), player(1, 'Berta'), player(2, 'Cäsar')],
		tiles: [{ owner: -1, houses: 0, mortgaged: false }],
		current: 0,
		debtor: -1,
		turnPhase: 'awaiting_roll',
		dice: [1, 2],
		doubles: 0,
		hasRolled: false,
		trades,
		events: [],
		winner: -1
	};
}

/** Renders the baseline snapshot first, then the snapshot carrying the offer. */
async function renderWithOffer(g: GameState, meSeat: number) {
	const onIntent = vi.fn();
	const { rerender } = render(TradePopups, {
		game: { ...g, trades: [] },
		me: g.players[meSeat],
		onIntent
	});
	await rerender({ game: g, me: g.players[meSeat], onIntent });
	return onIntent;
}

describe('TradePopups turn gating', () => {
	it('enables accept in the participant pre-roll window', async () => {
		const onIntent = await renderWithOffer(game([offer()]), 1);

		await fireEvent.click(screen.getByRole('button', { name: 'Annehmen' }));

		expect(onIntent).toHaveBeenCalledWith({
			type: 'respond_trade',
			tradeId: 'trade-1',
			accept: true
		});
	});

	it('disables accept after the first roll but keeps reject and the counter entry enabled', async () => {
		const g = game([offer()]);
		g.hasRolled = true;
		await renderWithOffer(g, 1);

		expect(screen.getByRole('button', { name: 'Annehmen' })).toBeDisabled();
		expect(screen.getByRole('button', { name: 'Gegenangebot' })).toBeEnabled();
		expect(screen.getByRole('button', { name: 'Ablehnen' })).toBeEnabled();
	});

	it('disables accept when the current player is not a participant', async () => {
		const g = game([offer()]);
		g.current = 2;
		await renderWithOffer(g, 1);

		expect(screen.getByRole('button', { name: 'Annehmen' })).toBeDisabled();
		expect(screen.getByRole('button', { name: 'Ablehnen' })).toBeEnabled();
	});

	it('keeps withdraw enabled after the first roll', async () => {
		const g = game([offer()]);
		g.hasRolled = true;
		await renderWithOffer(g, 0);

		expect(screen.getByRole('button', { name: 'Zurückziehen' })).toBeEnabled();
	});
});
