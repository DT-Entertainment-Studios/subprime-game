package game

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// assertTradeArrays verifies that a marshalled trade carries its transfer and
// participant lists as JSON arrays rather than null, which used to crash clients.
func assertTradeArrays(t *testing.T, label string, offer TradeOffer) {
	t.Helper()
	data, err := json.Marshal(offer)
	if err != nil {
		t.Fatalf("json.Marshal(%s) error = %v", label, err)
	}
	for _, field := range []string{`"transfers":[`, `"participants":[`, `"accepted":[`} {
		if !bytes.Contains(data, []byte(field)) {
			t.Errorf("%s missing %s in %s", label, field, data)
		}
	}
	if bytes.Contains(data, []byte("null")) {
		t.Errorf("%s contains null in %s", label, data)
	}
}

func TestTradeListsSerializeAsArrays(t *testing.T) {
	g, _ := newTestGame(t, 2)
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	var offer TradeOffer
	for _, tr := range g.Trades {
		if tr.ID == id {
			offer = *tr
		}
	}
	assertTradeArrays(t, "offer", offer)

	var snapshot TradeOffer
	for _, tr := range g.State().Trades {
		if tr.ID == id {
			snapshot = tr
		}
	}
	assertTradeArrays(t, "snapshot", snapshot)
}

func TestTradeCashOnlyCanBeAccepted(t *testing.T) {
	g, _ := newTestGame(t, 2)
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade() error = %v", err)
	}
	if g.Players[0].Cash != 1490 || g.Players[1].Cash != 1510 {
		t.Errorf("cash = %d/%d, want 1490/1510", g.Players[0].Cash, g.Players[1].Cash)
	}
}

func TestTradeWithCompletelyEmptySideCanBeAccepted(t *testing.T) {
	g, _ := newTestGame(t, 2)
	// Player 0 gives nothing at all; player 1 pays 5 for the privilege.
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(1, 0, 5)}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade() error = %v", err)
	}
	if g.Players[0].Cash != 1505 || g.Players[1].Cash != 1495 {
		t.Errorf("cash = %d/%d, want 1505/1495", g.Players[0].Cash, g.Players[1].Cash)
	}
}

func TestTradeCounterListsSerializeAsArrays(t *testing.T) {
	g, _ := newTestGame(t, 2)
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	counterID, err := g.ProposeTrade(1, TradeInput{
		Transfers: []TradeTransfer{tradeCash(0, 1, 15)},
		CounterTo: id,
	})
	if err != nil {
		t.Fatalf("ProposeTrade() counter error = %v", err)
	}
	var counter TradeOffer
	for _, tr := range g.State().Trades {
		if tr.ID == counterID {
			counter = tr
		}
	}
	assertTradeArrays(t, "counter", counter)
}

func TestProposerCanWithdrawTrade(t *testing.T) {
	g, _ := newTestGame(t, 2)
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	if err := g.RespondTrade(0, id, false); err != nil {
		t.Fatalf("RespondTrade() withdraw error = %v", err)
	}
	if g.openTradeByID(id) != nil {
		t.Error("offer is still open after the proposer withdrew it")
	}
	e := lastEvent(g, "trade")
	if e == nil || !strings.Contains(e.Text, "zieht den Handelsvorschlag zurück") {
		t.Errorf("withdraw event = %+v, want the withdrawal notice", e)
	}
}

func TestTradeAcceptLogsTransferredAssets(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Players[0].JailCards = []string{"chance-jail-free"}
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1),
		tradeCash(1, 0, 25),
		tradeCard(0, 1),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade() error = %v", err)
	}
	e := lastEvent(g, "trade")
	if e == nil {
		t.Fatal("no trade event after acceptance")
	}
	for _, want := range []string{"Zollgasse", "25 GE", "1 Pannenhilfe", "an B"} {
		if !strings.Contains(e.Text, want) {
			t.Errorf("trade event %q does not mention %q", e.Text, want)
		}
	}
}
