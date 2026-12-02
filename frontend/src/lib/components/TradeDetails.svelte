<script lang="ts">
	import type { GameState, TradeOffer } from '#lib/types';
	import { joinSeats, tradeTransferItem, tradeTransfersBySender } from '#lib/trade';
	import TradeChips from './TradeChips.svelte';

	let { game, trade }: { game: GameState; trade: TradeOffer } = $props();

	const groups = $derived.by(() =>
		tradeTransfersBySender(trade.transfers).map((group) => ({
			...group,
			player: game.players[group.seat] ?? null,
			rows: group.transfers
				.map((transfer) => ({
					to: game.players[transfer.to] ?? null,
					item: tradeTransferItem(game, transfer)
				}))
				.filter((row) => row.to && row.item)
		}))
	);

	const waiting = $derived(trade.participants.filter((seat) => !trade.accepted.includes(seat)));
</script>

{#if groups.length > 0}
	<div class="details">
		{#each groups as group (group.seat)}
			{#if group.player}
				<div class="side">
					<p class="muted"><strong>{group.player.name}</strong> gibt</p>
					{#each group.rows as row, i (i)}
						{#if row.to && row.item}
							<div class="transfer">
								<span class="to muted">an {row.to.name}</span>
								<TradeChips items={[row.item]} />
							</div>
						{/if}
					{/each}
				</div>
			{/if}
		{/each}
	</div>
{/if}

{#if trade.status === 'open'}
	<p class="acceptance muted">
		{trade.accepted.length} von {trade.participants.length} einverstanden{#if waiting.length > 0}
			· wartet auf {joinSeats(game, waiting)}{/if}
	</p>
{/if}

<style>
	.details {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
		gap: 0.5rem 0.9rem;
		margin: 0.35rem 0 0.25rem;
	}

	.side p {
		margin: 0 0 0.25rem;
		font-size: 11px; /* label-small metrics, tokens.css:176 */
		line-height: 16px;
	}

	.transfer {
		display: flex;
		align-items: flex-start;
		flex-wrap: wrap;
		gap: 0.2rem 0.35rem;
		margin-bottom: 0.2rem;
	}

	.to {
		font-size: 11px; /* label-small metrics, tokens.css:176 */
		line-height: 16px;
		padding-top: 0.15rem;
	}

	.acceptance {
		margin: 0.1rem 0 0.2rem;
		font-size: 11px; /* label-small metrics, tokens.css:176 */
		line-height: 16px;
	}
</style>
