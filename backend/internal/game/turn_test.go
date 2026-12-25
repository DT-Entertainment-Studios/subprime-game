package game

import "testing"

func TestAdvanceTurnIncrementsTurn(t *testing.T) {
	g, _ := newTestGame(t, 3)
	if got := g.Turn; got != 1 {
		t.Fatalf("initial Turn = %d, want 1", got)
	}
	g.advanceTurn()
	if got := g.Turn; got != 2 {
		t.Errorf("Turn after first advanceTurn = %d, want 2", got)
	}
	g.advanceTurn()
	if got := g.Turn; got != 3 {
		t.Errorf("Turn after second advanceTurn = %d, want 3", got)
	}
}

func TestRolledThisTurnLifecycle(t *testing.T) {
	g, _ := newTestGame(t, 2)
	if g.rolledThisTurn {
		t.Fatal("rolledThisTurn = true at a fresh turn, want false")
	}
	if !g.isPreFirstRoll() {
		t.Error("isPreFirstRoll() = false at a fresh awaiting_roll turn, want true")
	}
	if g.State().HasRolled {
		t.Error("snapshot HasRolled = true at a fresh turn, want false")
	}

	// A real double: land on the player's own tile so no purchase decision
	// interrupts the re-roll window.
	g.Tiles[3].Owner = 0
	g.Players[0].Position = 1
	setDice(g, 1, 1)
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.Current != 0 || g.TurnPhase != TurnAwaitingRoll {
		t.Fatalf("current/phase = %d/%q after a double, want 0/awaiting_roll", g.Current, g.TurnPhase)
	}
	if !g.rolledThisTurn {
		t.Error("rolledThisTurn = false after a double re-roll, want true (preserved)")
	}
	if g.isPreFirstRoll() {
		t.Error("isPreFirstRoll() = true in the re-roll window, want false")
	}
	if !g.State().HasRolled {
		t.Error("snapshot HasRolled = false after a roll, want true")
	}

	g.advanceTurn()
	if g.rolledThisTurn {
		t.Error("rolledThisTurn = true after advanceTurn, want false")
	}
	if g.State().HasRolled {
		t.Error("snapshot HasRolled = true after advanceTurn, want false")
	}
}

func TestBankruptStampsEliminatedAt(t *testing.T) {
	g, _ := newTestGame(t, 3)
	// Current is 0; bankrupting the non-current seat 1 keeps two active players
	// so the game does not finish and the turn counter stays put.
	g.bankrupt(1, map[int]int{})
	if got := g.Players[1].EliminatedAt; got != g.Turn {
		t.Errorf("EliminatedAt = %d, want current Turn %d", got, g.Turn)
	}
	if got := g.Turn; got != 1 {
		t.Errorf("Turn = %d, want 1 (bankruptcy must not advance the turn)", got)
	}
}

func TestSameTurnBankruptciesShareEliminatedAt(t *testing.T) {
	g, _ := newTestGame(t, 4)
	// Current is 0; bankrupt two non-current seats, leaving 0 and 3 active so
	// the game continues. Both bankruptcies happen within the same turn.
	g.bankrupt(1, map[int]int{})
	g.bankrupt(2, map[int]int{})
	a, b := g.Players[1].EliminatedAt, g.Players[2].EliminatedAt
	if a != b {
		t.Errorf("EliminatedAt = %d/%d, want equal for the same turn", a, b)
	}
}

func TestLaterTurnBankruptcyHasGreaterEliminatedAt(t *testing.T) {
	g, _ := newTestGame(t, 4)
	g.bankrupt(1, map[int]int{})
	first := g.Players[1].EliminatedAt
	g.advanceTurn()
	g.bankrupt(3, map[int]int{})
	second := g.Players[3].EliminatedAt
	if second <= first {
		t.Errorf("later EliminatedAt = %d, want > first %d", second, first)
	}
}
