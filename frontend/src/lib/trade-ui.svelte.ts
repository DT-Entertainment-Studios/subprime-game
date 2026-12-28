// Shared trade UI state: popups and the trade panel talk to each other.
// The Handel form draft lives here so it survives the panel unmounting
// on close and reopening within the same room session.

/** One directed cash row of the trade form draft. */
export interface CashRow {
	id: number;
	from: number;
	to: number;
	amount: number;
}

class TradeUI {
	/** Whether the centered trade modal is open. */
	panelOpen = $state(false);
	/** Id of an open offer the trade panel should prefill as counter-offer. */
	counterRespond = $state<string | null>(null);
	/** Picker-selected co-player seats of the draft (the viewer is always part). */
	selectedSeats = $state<number[]>([]);
	/** Tile index (as string) to recipient seat of the draft. */
	tileTargets = $state<Record<string, number>>({});
	/** Card slot key ("seat:slot") to recipient seat of the draft. */
	cardTargets = $state<Record<string, number>>({});
	/** Cash rows of the draft. */
	cashRows = $state<CashRow[]>([]);
	/** Id of the open offer the draft counter-proposes, or null for a fresh draft. */
	counterTo = $state<string | null>(null);
	// Plain counter, intentionally not reset by resetDraft(). Ids only
	// need uniqueness within the app lifetime (each key and removal).
	nextCashId = 0;

	/** Clears the trade form draft. The cash row id counter keeps increasing. */
	resetDraft(): void {
		this.selectedSeats = [];
		this.tileTargets = {};
		this.cardTargets = {};
		this.cashRows = [];
		this.counterTo = null;
	}

	/** Opens the trade modal. An existing draft is kept. */
	openPanel(): void {
		this.panelOpen = true;
	}

	/**
	 * Requests the trade panel to open and prefill a counter-offer for the
	 * given offer id. The panel consumes and clears the request.
	 */
	requestCounter(tradeId: string): void {
		this.counterRespond = tradeId;
		this.panelOpen = true;
	}
}

export const tradeUI = new TradeUI();
