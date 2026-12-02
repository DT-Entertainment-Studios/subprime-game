import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import TradePanel from './TradePanel.svelte';
import { tradeUI } from '#lib/trade-ui.svelte';
import type { GameState, Player, TradeOffer } from '#lib/types';

function player(seat: number, name: string, jailCards = 0): Player {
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
		jailCards,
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
		players: [player(0, 'Anton'), player(1, 'Berta', 1), player(2, 'Cäsar')],
		tiles: [
			{ owner: -1, houses: 0, mortgaged: false },
			{ owner: 0, houses: 0, mortgaged: false }
		],
		current: 0,
		debtor: -1,
		turnPhase: 'awaiting_roll',
		dice: [1, 2],
		doubles: 0,
		trades,
		events: [],
		winner: -1
	};
}

function openOffer(): TradeOffer {
	return {
		id: 'trade-1',
		from: 0,
		transfers: [
			{ from: 0, to: 1, kind: 'tile', tile: 1 },
			{ from: 0, to: 2, kind: 'cash', cash: 50 }
		],
		participants: [0, 1, 2],
		accepted: [0],
		status: 'open',
		createdAt: '2026-01-01T00:00:00Z'
	};
}

beforeEach(() => {
	tradeUI.panelOpen = false;
	tradeUI.counterRespond = null;
});

describe('TradePanel', () => {
	it('sends one directed transfer per selected item and cash row', async () => {
		const onIntent = vi.fn();
		const g = game();
		render(TradePanel, { game: g, me: g.players[0], onIntent });

		await fireEvent.click(screen.getByRole('checkbox', { name: 'Berta' }));
		await fireEvent.click(screen.getByRole('checkbox', { name: 'Cäsar' }));
		await fireEvent.click(screen.getByRole('checkbox', { name: /Zollgasse/ }));

		// Every selected object needs a recipient; the tile goes to Cäsar.
		await fireEvent.change(screen.getByLabelText('Empfänger für Zollgasse'), {
			target: { value: '2' }
		});

		// Cash may be split across several recipients, but only once per person.
		const addCash = screen.getAllByRole('button', { name: '+ Bargeld' });
		expect(addCash).toHaveLength(3);
		await fireEvent.click(addCash[0]);
		await fireEvent.click(addCash[0]);

		const amounts = screen.getAllByLabelText('Bargeldbetrag von Anton');
		expect(amounts).toHaveLength(2);
		await fireEvent.input(amounts[0], { target: { value: '100' } });
		await fireEvent.input(amounts[1], { target: { value: '50' } });

		await fireEvent.click(screen.getByRole('button', { name: 'Angebot senden' }));

		expect(onIntent).toHaveBeenCalledTimes(1);
		expect(onIntent.mock.calls[0][0]).toEqual({
			type: 'propose_trade',
			trade: {
				transfers: [
					{ from: 0, to: 2, kind: 'tile', tile: 1 },
					{ from: 0, to: 1, kind: 'cash', cash: 100 },
					{ from: 0, to: 2, kind: 'cash', cash: 50 }
				]
			}
		});
	});

	it('adds only one cash row per recipient and sanitises the amount', async () => {
		const onIntent = vi.fn();
		const g = game();
		render(TradePanel, { game: g, me: g.players[0], onIntent });

		await fireEvent.click(screen.getByRole('checkbox', { name: 'Berta' }));
		await fireEvent.click(screen.getByRole('checkbox', { name: 'Cäsar' }));

		const addCash = screen.getAllByRole('button', { name: '+ Bargeld' })[0];
		await fireEvent.click(addCash);
		await fireEvent.click(addCash);

		// Anton has exactly two partners, so a third cash row is impossible.
		expect(addCash).toBeDisabled();

		const amounts = screen.getAllByLabelText('Bargeldbetrag von Anton') as HTMLInputElement[];
		await fireEvent.input(amounts[0], { target: { value: '-25' } });
		expect(amounts[0].value).toBe('');
		await fireEvent.input(amounts[0], { target: { value: '12.75' } });
		expect(amounts[0].value).toBe('12');
	});

	it('lets the proposer withdraw their own offer', async () => {
		const onIntent = vi.fn();
		const g = game([openOffer()]);
		render(TradePanel, { game: g, me: g.players[0], onIntent });

		await fireEvent.click(screen.getByRole('button', { name: 'Angebot zurückziehen' }));

		expect(onIntent).toHaveBeenCalledWith({
			type: 'respond_trade',
			tradeId: 'trade-1',
			accept: false
		});
	});

	it('lets a participant accept a multi-player offer', async () => {
		const onIntent = vi.fn();
		const g = game([openOffer()]);
		render(TradePanel, { game: g, me: g.players[1], onIntent });

		expect(screen.getByText(/1 von 3 einverstanden/)).toBeTruthy();
		await fireEvent.click(screen.getByRole('button', { name: 'Annehmen' }));

		expect(onIntent).toHaveBeenCalledWith({
			type: 'respond_trade',
			tradeId: 'trade-1',
			accept: true
		});
	});

	it('prefills a counter-offer with the original participants and transfers', async () => {
		tradeUI.counterRespond = 'trade-1';
		const onIntent = vi.fn();
		const g = game([openOffer()]);
		render(TradePanel, { game: g, me: g.players[1], onIntent });

		await waitFor(() =>
			expect((screen.getByRole('checkbox', { name: 'Anton' }) as HTMLInputElement).checked).toBe(true)
		);
		expect((screen.getByRole('checkbox', { name: 'Cäsar' }) as HTMLInputElement).checked).toBe(true);
		expect((screen.getByRole('checkbox', { name: /Zollgasse/ }) as HTMLInputElement).checked).toBe(
			true
		);
		expect(screen.getByRole('button', { name: 'Gegenangebot senden' })).toBeTruthy();
		expect(tradeUI.counterRespond).toBeNull();

		await fireEvent.click(screen.getByRole('button', { name: 'Gegenangebot senden' }));

		expect(onIntent).toHaveBeenCalledWith({
			type: 'propose_trade',
			trade: {
				transfers: [
					{ from: 0, to: 1, kind: 'tile', tile: 1 },
					{ from: 0, to: 2, kind: 'cash', cash: 50 }
				],
				counterTo: 'trade-1'
			}
		});
	});
});

describe('TradePanel jail-card wording', () => {
	it('renders the Pannenhilfe section and card labels', async () => {
		const state = game();
		state.players[0].jailCards = 2;
		render(TradePanel, { game: state, me: state.players[0], onIntent: () => {} });

		await fireEvent.click(screen.getByRole('checkbox', { name: 'Berta' }));

		expect(screen.getAllByText('Pannenhilfen').length).toBeGreaterThan(0);
		expect(screen.getAllByTitle('Pannenhilfe').length).toBeGreaterThan(0);
		expect(screen.getByText('Pannenhilfe 1')).toBeInTheDocument();
		expect(screen.getByText('Pannenhilfe 2')).toBeInTheDocument();
	});
});
