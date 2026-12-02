// Shared helpers to describe trade objects (tiles, cash, workshop passes)
// with label, colour and icon so both the trade panel and the popups render
// them the same way.

import type { GameState, TradeTransfer } from './types';
import { formatMoney, groupColor } from './format';

/** Marker colour for workshop passes, matching the Werkstatt field accent. */
export const CARD_COLOR = '#a15c00';
/** Neutral colour for the cash chip, matching the Steuer field accent. */
export const CASH_COLOR = '#546e7a';

export interface TradeItem {
	kind: 'tile' | 'cash' | 'card';
	label: string;
	/** Swatch / badge colour as CSS value. */
	color: string;
	/** Icon key for entries that read better with a glyph than a swatch. */
	icon: '' | 'gas' | 'bolt' | 'droplet' | 'coin' | 'tool';
	title: string;
}

/** Display item of one board tile, or null for an unknown index. */
function tileItem(game: GameState, index: number): TradeItem | null {
	const tile = game.board[index];
	if (!tile) return null;
	return {
		kind: 'tile',
		label: tile.name,
		color: groupColor(tile.group),
		icon:
			tile.type === 'tankstelle'
				? 'gas'
				: tile.type === 'utility'
					? tile.name.includes('Wasser')
						? 'droplet'
						: 'bolt'
					: '',
		title:
			tile.type === 'tankstelle'
				? 'Tankstelle'
				: tile.type === 'utility'
					? 'Versorger'
					: tile.group
						? 'Straßenfarbe'
						: tile.name
	};
}

function cashItem(cash: number): TradeItem | null {
	if (cash <= 0) return null;
	return {
		kind: 'cash',
		label: formatMoney(cash),
		color: CASH_COLOR,
		icon: 'coin',
		title: 'Bargeld'
	};
}

function cardItem(cards: number): TradeItem | null {
	if (cards <= 0) return null;
	return {
		kind: 'card',
		label: cards === 1 ? '1 Pannenhilfe' : `${cards} Pannenhilfen`,
		color: CARD_COLOR,
		icon: 'tool',
		title: 'Pannenhilfe — kommst gratis aus der Werkstatt'
	};
}

/** Builds the display items of one trade side, tiles in board order. */
export function tradeSideItems(
	game: GameState,
	tiles: number[] | null | undefined,
	cards: number,
	cash: number
): TradeItem[] {
	const items: TradeItem[] = [];
	for (const index of [...(tiles ?? [])].sort((a, b) => a - b)) {
		const item = tileItem(game, index);
		if (item) items.push(item);
	}
	const cashEntry = cashItem(cash);
	if (cashEntry) items.push(cashEntry);
	const cardEntry = cardItem(cards);
	if (cardEntry) items.push(cardEntry);
	return items;
}

/** Builds the display item of a single directed transfer. */
export function tradeTransferItem(game: GameState, transfer: TradeTransfer): TradeItem | null {
	switch (transfer.kind) {
		case 'tile':
			return tileItem(game, transfer.tile ?? -1);
		case 'cash':
			return cashItem(transfer.cash ?? 0);
		case 'card':
			return cardItem(transfer.cards ?? 0);
	}
}

export interface TradeTransferGroup {
	/** Seat that gives the assets of this group. */
	seat: number;
	transfers: TradeTransfer[];
}

/** Groups transfers by payer, in seat order, keeping the transfer order. */
export function tradeTransfersBySender(transfers: TradeTransfer[]): TradeTransferGroup[] {
	const groups = new Map<number, TradeTransfer[]>();
	for (const transfer of transfers) {
		const list = groups.get(transfer.from);
		if (list) list.push(transfer);
		else groups.set(transfer.from, [transfer]);
	}
	return [...groups.entries()]
		.sort((a, b) => a[0] - b[0])
		.map(([seat, list]) => ({ seat, transfers: list }));
}

/** Joins seats as "A", "A und B" or "A, B und C". */
export function joinSeats(game: GameState, seats: number[]): string {
	const names = seats
		.map((seat) => game.players[seat]?.name)
		.filter((name): name is string => Boolean(name));
	if (names.length === 0) return '';
	if (names.length === 1) return names[0];
	return `${names.slice(0, -1).join(', ')} und ${names[names.length - 1]}`;
}
