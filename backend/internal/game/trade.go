package game

import (
	"fmt"
	"slices"
	"strings"
)

// TradeTransferKind is the asset kind moved by one directed transfer.
type TradeTransferKind string

const (
	TradeTile TradeTransferKind = "tile"
	TradeCash TradeTransferKind = "cash"
	TradeCard TradeTransferKind = "card"
)

// TradeTransfer moves one asset from one player to another within a trade.
// Tile is a board index, Cash an amount in GE and Cards the number of workshop
// passes — only the field matching Kind is set.
type TradeTransfer struct {
	From  int               `json:"from"`
	To    int               `json:"to"`
	Kind  TradeTransferKind `json:"kind"`
	Tile  int               `json:"tile,omitempty"`
	Cash  int               `json:"cash,omitempty"`
	Cards int               `json:"cards,omitempty"`
}

// TradeInput is a trade proposal submitted by a client. CounterTo optionally
// references an open offer this proposal supersedes (a counter-proposal).
type TradeInput struct {
	Transfers []TradeTransfer `json:"transfers"`
	CounterTo string          `json:"counterTo,omitempty"`
}

// ProposeTrade validates and stores a trade offer (Spec.md §4.8).
func (g *Game) ProposeTrade(from int, in TradeInput) (string, error) {
	if g.Phase != PhasePlaying {
		return "", g.fail("game_over", "Das Spiel ist beendet.")
	}
	if !g.active(from) {
		return "", g.fail("not_permitted", "Dieser Handel ist nicht möglich.")
	}
	transfers := append([]TradeTransfer(nil), in.Transfers...)
	if len(transfers) == 0 {
		return "", g.fail("invalid_trade", "Der Handel ist leer.")
	}
	participants, err := g.validateTransfers(from, transfers)
	if err != nil {
		return "", err
	}

	var superseded *TradeOffer
	if in.CounterTo != "" {
		// A counter-proposal supersedes one specific open offer the proposer
		// takes part in. Who sends the counter does not matter — the offer is
		// replaced either way and every participant is asked again.
		superseded = g.openTradeByID(in.CounterTo)
		if superseded == nil || !g.isParticipant(superseded, from) {
			return "", g.fail("trade_not_found", "Das zu konternde Angebot ist nicht mehr offen.")
		}
		if !g.isPreFirstRoll() {
			return "", g.fail("wrong_phase", "Der aktive Spieler kann erst vor dem Würfeln handeln.")
		}
		if !g.involvesCurrent(participants) {
			return "", g.fail("not_your_turn", "Du bist nicht am Zug.")
		}
	} else {
		// Fresh creation mirrors the counter gate: phase first, then the
		// current player must be among the transfer participants. Any
		// proposer who takes part (validateTransfers) may send.
		if !g.isPreFirstRoll() {
			return "", g.fail("wrong_phase", "Der aktive Spieler kann erst vor dem Würfeln handeln.")
		}
		if !g.involvesCurrent(participants) {
			return "", g.fail("not_your_turn", "Du bist nicht am Zug.")
		}
		for _, t := range g.Trades {
			if t.Status == TradeOpen && sameParticipants(t.Participants, participants) {
				return "", g.fail("trade_pending", "Mit diesen Spielern liegt bereits ein offenes Angebot.")
			}
		}
	}

	id := fmt.Sprintf("trade-%d", len(g.Trades)+1)
	offer := &TradeOffer{
		ID:           id,
		From:         from,
		Transfers:    transfers,
		Participants: participants,
		Accepted:     []int{from},
		Status:       TradeOpen,
		CreatedAt:    g.clock(),
	}
	g.Trades = append(g.Trades, offer)
	if superseded != nil {
		superseded.Status = TradeCountered
		g.logf("trade", from, 0, "%s kontert das Angebot von %s mit einem Gegengebot.", g.Players[from].Name, g.Players[superseded.From].Name)
	}
	g.logf("trade", from, 0, "%s schlägt %s einen Handel vor.", g.Players[from].Name, g.joinNames(g.others(participants, from)))
	for _, seat := range participants {
		if seat == from {
			continue
		}
		g.stopAutopilot(seat, AutopilotStopTradeOffer, fmt.Sprintf(
			"%s schaltet den Autopilot aus: eingegangenes Tauschangebot.",
			g.Players[seat].Name,
		))
	}
	return id, nil
}

// openTradeByID returns the still-open offer with the given id.
func (g *Game) openTradeByID(id string) *TradeOffer {
	for _, t := range g.Trades {
		if t.ID == id && t.Status == TradeOpen {
			return t
		}
	}
	return nil
}

// isParticipant reports whether the player takes part in the offer.
func (g *Game) isParticipant(offer *TradeOffer, player int) bool {
	return slices.Contains(offer.Participants, player)
}

// involvesCurrent reports whether the active player takes part in a trade.
func (g *Game) involvesCurrent(participants []int) bool {
	return slices.Contains(participants, g.Current)
}

func sameParticipants(a, b []int) bool {
	return slices.Equal(a, b)
}

// others returns all participants except player, keeping the sorted order.
func (g *Game) others(participants []int, player int) []int {
	result := make([]int, 0, len(participants))
	for _, seat := range participants {
		if seat != player {
			result = append(result, seat)
		}
	}
	return result
}

// joinNames renders seats as "A", "A und B" or "A, B und C".
func (g *Game) joinNames(seats []int) string {
	names := make([]string, 0, len(seats))
	for _, seat := range seats {
		if seat >= 0 && seat < len(g.Players) {
			names = append(names, g.Players[seat].Name)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " und " + names[len(names)-1]
}

// describeTransfers renders the asset movements of a trade for the event log.
func (g *Game) describeTransfers(transfers []TradeTransfer) string {
	parts := make([]string, 0, len(transfers))
	for _, tr := range transfers {
		giver := g.Players[tr.From].Name
		recipient := g.Players[tr.To].Name
		switch tr.Kind {
		case TradeTile:
			parts = append(parts, fmt.Sprintf("%s gibt %s an %s", giver, g.tile(tr.Tile).Name, recipient))
		case TradeCash:
			parts = append(parts, fmt.Sprintf("%s gibt %d GE an %s", giver, tr.Cash, recipient))
		case TradeCard:
			card := "Pannenhilfe"
			if tr.Cards != 1 {
				card = "Pannenhilfen"
			}
			parts = append(parts, fmt.Sprintf("%s gibt %d %s an %s", giver, tr.Cards, card, recipient))
		}
	}
	return strings.Join(parts, ", ")
}

// validateTransfers checks every transfer against the current state and
// returns the sorted participant set. The proposer must take part in the deal.
func (g *Game) validateTransfers(proposer int, transfers []TradeTransfer) ([]int, error) {
	seenTiles := map[int]bool{}
	cashOut := map[int]int{}
	cardsOut := map[int]int{}
	participants := map[int]bool{}
	for _, tr := range transfers {
		if tr.From < 0 || tr.From >= len(g.Players) || tr.To < 0 || tr.To >= len(g.Players) {
			return nil, g.fail("invalid_trade", "Unbekannter Spieler.")
		}
		if tr.From == tr.To {
			return nil, g.fail("invalid_trade", "Ein Spieler kann nicht mit sich selbst handeln.")
		}
		if !g.active(tr.From) || !g.active(tr.To) {
			return nil, g.fail("not_permitted", "Ein Beteiligter ist nicht mehr im Spiel.")
		}
		participants[tr.From] = true
		participants[tr.To] = true
		switch tr.Kind {
		case TradeTile:
			if tr.Cash != 0 || tr.Cards != 0 {
				return nil, g.fail("invalid_trade", "Ein Feldtransfer darf nur ein Feld enthalten.")
			}
			if tr.Tile < 0 || tr.Tile >= len(g.Tiles) {
				return nil, g.fail("invalid_trade", "Unbekanntes Feld.")
			}
			if seenTiles[tr.Tile] {
				return nil, g.fail("invalid_trade", "Ein Feld darf nur einmal im Handel stehen.")
			}
			seenTiles[tr.Tile] = true
			if g.Tiles[tr.Tile].Owner != tr.From {
				return nil, g.fail("invalid_trade", "Nicht alle Felder gehören dem abgebenden Spieler.")
			}
			if g.Tiles[tr.Tile].Houses > 0 {
				return nil, g.fail("invalid_trade", "Bebaute Felder können nicht gehandelt werden.")
			}
			if !g.tile(tr.Tile).Buyable() {
				return nil, g.fail("invalid_trade", "Dieses Feld ist nicht handelbar.")
			}
		case TradeCash:
			if tr.Cash <= 0 || tr.Tile != 0 || tr.Cards != 0 {
				return nil, g.fail("invalid_trade", "Ungültiger Bargeldtransfer.")
			}
			cashOut[tr.From] += tr.Cash
		case TradeCard:
			if tr.Cards <= 0 || tr.Tile != 0 || tr.Cash != 0 {
				return nil, g.fail("invalid_trade", "Ungültiger Pannenhilfentransfer.")
			}
			cardsOut[tr.From] += tr.Cards
		default:
			return nil, g.fail("invalid_trade", "Unbekannte Handelsart.")
		}
	}
	for seat, sum := range cashOut {
		if sum > g.Players[seat].Cash {
			return nil, g.fail("insufficient_cash", "So viel Bargeld besitzt %s nicht.", g.Players[seat].Name)
		}
	}
	for seat, sum := range cardsOut {
		if sum > len(g.Players[seat].JailCards) {
			return nil, g.fail("invalid_trade", "%s besitzt nicht so viele Pannenhilfen.", g.Players[seat].Name)
		}
	}
	if !participants[proposer] {
		return nil, g.fail("invalid_trade", "Der Vorschlagende muss am Handel beteiligt sein.")
	}
	seats := make([]int, 0, len(participants))
	for seat := range participants {
		seats = append(seats, seat)
	}
	slices.Sort(seats)
	return seats, nil
}

// applyTransfers moves every asset atomically. State was validated beforehand.
func (g *Game) applyTransfers(transfers []TradeTransfer) {
	for _, tr := range transfers {
		switch tr.Kind {
		case TradeTile:
			g.Tiles[tr.Tile].Owner = tr.To
		case TradeCash:
			g.Players[tr.From].Cash -= tr.Cash
			g.Players[tr.To].Cash += tr.Cash
		case TradeCard:
			from := g.Players[tr.From]
			to := g.Players[tr.To]
			moved := append([]string(nil), from.JailCards[:tr.Cards]...)
			from.JailCards = from.JailCards[tr.Cards:]
			to.JailCards = append(to.JailCards, moved...)
		}
	}
}

// RespondTrade accepts or declines an open offer. The proposal is applied once
// every participant has accepted; a single decline ends it.
func (g *Game) RespondTrade(player int, id string, accept bool) error {
	if g.Phase != PhasePlaying {
		return g.fail("game_over", "Das Spiel ist beendet.")
	}
	var offer *TradeOffer
	for _, t := range g.Trades {
		if t.ID == id {
			offer = t
			break
		}
	}
	if offer == nil || offer.Status != TradeOpen {
		return g.fail("trade_not_found", "Dieses Angebot ist nicht mehr offen.")
	}
	if !g.isParticipant(offer, player) {
		return g.fail("not_permitted", "Dieses Angebot richtet sich an andere Spieler.")
	}
	if !accept {
		offer.Status = TradeDeclined
		if player == offer.From {
			g.logf("trade", player, 0, "%s zieht den Handelsvorschlag zurück.", g.Players[player].Name)
		} else {
			g.logf("trade", player, 0, "%s lehnt den Handel ab.", g.Players[player].Name)
		}
		return nil
	}
	if _, err := g.validateTransfers(offer.From, offer.Transfers); err != nil {
		return err
	}
	if !g.isPreFirstRoll() {
		return g.fail("wrong_phase", "Der aktive Spieler kann erst vor dem Würfeln handeln.")
	}
	if !g.involvesCurrent(offer.Participants) {
		return g.fail("not_your_turn", "Du bist nicht am Zug.")
	}
	if slices.Contains(offer.Accepted, player) {
		return nil
	}
	offer.Accepted = append(offer.Accepted, player)
	if len(offer.Accepted) < len(offer.Participants) {
		g.logf("trade", player, 0, "%s stimmt dem Handel zu (%d/%d).", g.Players[player].Name, len(offer.Accepted), len(offer.Participants))
		return nil
	}

	g.applyTransfers(offer.Transfers)
	for _, seat := range offer.Participants {
		g.Players[seat].Stats.Trades++
	}
	offer.Status = TradeAccepted
	g.logf("trade", offer.From, 0, "%s einigen sich auf den Handel: %s.", g.joinNames(offer.Participants), g.describeTransfers(offer.Transfers))
	return nil
}
