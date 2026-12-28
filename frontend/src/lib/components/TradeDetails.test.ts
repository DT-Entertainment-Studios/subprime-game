import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import TradeDetails from './TradeDetails.svelte';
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

function game(): GameState {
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
		board: [
			{ index: 0, name: 'Los', type: 'go' },
			{
				index: 1,
				name: 'Zollgasse',
				type: 'street',
				group: 'braun',
				price: 60,
				rents: [2, 10, 30, 90, 160, 250],
				build: 50,
				sell: 42
			}
		],
		players: [player(0, 'Anton'), player(1, 'Berta'), player(2, 'Cäsar')],
		tiles: [
			{ owner: -1, houses: 0, mortgaged: false },
			{ owner: 0, houses: 0, mortgaged: false }
		],
		current: 0,
		debtor: -1,
		turnPhase: 'awaiting_roll',
		dice: [1, 2],
		doubles: 0,
		hasRolled: false,
		trades: [],
		events: [],
		winner: -1
	};
}

function offer(): TradeOffer {
	return {
		id: 'trade-1',
		from: 0,
		transfers: [
			{ from: 0, to: 1, kind: 'tile', tile: 1 },
			{ from: 0, to: 2, kind: 'cash', cash: 50 },
			{ from: 1, to: 0, kind: 'card', cards: 1 }
		],
		participants: [0, 1, 2],
		accepted: [0],
		status: 'open',
		createdAt: '2026-01-01T00:00:00Z'
	};
}

describe('TradeDetails', () => {
	it('groups the transfers by giver and names every recipient', () => {
		render(TradeDetails, { game: game(), trade: offer() });

		expect(screen.getByText('Anton')).toBeTruthy();
		expect(screen.getByText('Berta')).toBeTruthy();
		expect(screen.getByText('an Berta')).toBeTruthy();
		expect(screen.getByText('an Cäsar')).toBeTruthy();
		expect(screen.getByText('Zollgasse')).toBeTruthy();
		expect(screen.getByText('50 GE')).toBeTruthy();
		expect(screen.getByText('1 Pannenhilfe')).toBeTruthy();
	});

	it('shows how many participants already agreed and who is missing', () => {
		render(TradeDetails, { game: game(), trade: offer() });

		expect(screen.getByText(/1 von 3 einverstanden/)).toBeTruthy();
		expect(screen.getByText(/wartet auf Berta und Cäsar/)).toBeTruthy();
	});

	it('hides the acceptance line once the offer is closed', () => {
		render(TradeDetails, {
			game: game(),
			trade: { ...offer(), status: 'accepted', accepted: [0, 1, 2] }
		});

		expect(screen.queryByText(/einverstanden/)).toBeNull();
	});
});
