package game

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/DT-Entertainment-Studios/subprime-game/backend/internal/board"
	"github.com/DT-Entertainment-Studios/subprime-game/backend/internal/rng"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time          { return c.now }
func (c *testClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newTestGame(t *testing.T, count int) (*Game, *testClock) {
	t.Helper()
	cat, err := board.New()
	if err != nil {
		t.Fatalf("board.New() error = %v", err)
	}
	players := make([]*Player, count)
	colors := []string{"rot", "blau", "gruen", "gelb", "rosa", "orange", "lila", "schwarz"}
	for i := range players {
		players[i] = &Player{ID: string(rune('a' + i)), Name: string(rune('A' + i)), Color: colors[i]}
	}
	clock := &testClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	g, err := New(cat, players, Options{
		Rand: rand.New(rand.NewSource(7)),
		Now:  clock.Now,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return g, clock
}

func setDice(g *Game, a, b int) {
	g.dice = func() (int, int) { return a, b }
}

func assertRuleCode(t *testing.T, err error, code string) {
	t.Helper()
	re, ok := err.(*RuleError)
	if !ok {
		t.Fatalf("error = %v (%T), want *RuleError with code %q", err, err, code)
	}
	if re.Code != code {
		t.Errorf("error code = %q, want %q", re.Code, code)
	}
}

func TestTaxFields(t *testing.T) {
	t.Run("percentage tax takes a share of the cash", func(t *testing.T) {
		g, _ := newTestGame(t, 2)
		setDice(g, 1, 3) // 0 -> 4, Einkommensteuer (10 %)
		if err := g.Roll(0); err != nil {
			t.Fatalf("Roll() error = %v", err)
		}
		if got := g.Players[0].Cash; got != 1350 {
			t.Errorf("cash = %d, want 1350 after paying 10 %% of 1500", got)
		}
	})

	t.Run("fixed tax keeps its flat amount", func(t *testing.T) {
		g, _ := newTestGame(t, 2)
		g.Players[0].Position = 35
		setDice(g, 1, 2) // 35 -> 38, Zusatzsteuer (100 GE)
		if err := g.Roll(0); err != nil {
			t.Fatalf("Roll() error = %v", err)
		}
		if got := g.Players[0].Cash; got != 1400 {
			t.Errorf("cash = %d, want 1400 after paying 100 GE", got)
		}
	})
}

func TestNewDefaultsToCryptoRand(t *testing.T) {
	cat, err := board.New()
	if err != nil {
		t.Fatalf("board.New() error = %v", err)
	}
	players := []*Player{
		{ID: "a", Name: "A", Color: "rot"},
		{ID: "b", Name: "B", Color: "blau"},
	}
	g, err := New(cat, players, Options{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if g.rand == nil {
		t.Fatal("New() default rand source is nil")
	}
	if _, ok := g.rand.(rng.Crypto); !ok {
		t.Fatalf("New() default rand source = %T, want rng.Crypto", g.rand)
	}
}

func TestRentLadders(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 0
	g.Tiles[15].Owner = 0
	g.Tiles[12].Owner = 1
	g.Tiles[28].Owner = 1
	g.Dice = [2]int{3, 4}
	g.Tiles[11].Owner = 0
	g.Tiles[13].Owner = 0
	g.Tiles[14].Owner = 0

	tests := []struct {
		name  string
		index int
		setup func()
		want  int
	}{
		{name: "single street", index: 1, want: 2},
		{name: "complete group doubles unbuilt rent", index: 1, setup: func() { g.Tiles[3].Owner = 0 }, want: 4},
		{name: "one house", index: 1, setup: func() { g.Tiles[1].Houses = 1 }, want: 10},
		{name: "hotel", index: 1, setup: func() { g.Tiles[1].Houses = 5 }, want: 250},
		{name: "tankstelle with two owned", index: 5, want: 50},
		{name: "utility with both owned", index: 12, want: 70},
		{name: "mortgaged street", index: 13, setup: func() { g.Tiles[13].Mortgaged = true }, want: 0},
		{name: "owner in jail", index: 14, setup: func() { g.Players[0].InJail = true }, want: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.setup != nil {
				tc.setup()
			}
			if got := g.rentAmount(tc.index); got != tc.want {
				t.Errorf("rentAmount(%d) = %d, want %d", tc.index, got, tc.want)
			}
		})
	}
}

func TestUtilityShare(t *testing.T) {
	tests := []struct {
		name        string
		utilityOwn  int // player index, Bank for unowned
		rent        int
		wantOwner   int
		wantUtility int
		wantEvents  int
	}{
		{name: "to player rounds down", utilityOwn: 1, rent: 15, wantOwner: 1514, wantUtility: 1501, wantEvents: 1},
		{name: "unowned utility keeps full rent", utilityOwn: Bank, rent: 15, wantOwner: 1515, wantUtility: 1500, wantEvents: 0},
		{name: "same owner keeps the share", utilityOwn: 0, rent: 15, wantOwner: 1515, wantUtility: 1500, wantEvents: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, _ := newTestGame(t, 3)
			g.Tiles[11].Owner = 0 // Gartenstraße, rosa
			g.Tiles[12].Owner = tc.utilityOwn
			g.chargeRent(2, 0, 11, tc.rent)
			if got := g.Players[0].Cash; got != tc.wantOwner {
				t.Errorf("owner cash = %d, want %d", got, tc.wantOwner)
			}
			if got := g.Players[1].Cash; got != tc.wantUtility {
				t.Errorf("utility cash = %d, want %d", got, tc.wantUtility)
			}
			if got := countEvents(g, "utility_share"); got != tc.wantEvents {
				t.Errorf("utility_share events = %d, want %d", got, tc.wantEvents)
			}
		})
	}
}

func TestUtilityShareMortgageAndJail(t *testing.T) {
	tests := []struct {
		name        string
		street      int
		utility     int
		utilityOwn  int
		mortgaged   bool
		ownerInJail bool
		wantOwner   int
		wantUtility int
	}{
		{name: "electricity mortgaged", street: 11, utility: 12, utilityOwn: 1, mortgaged: true, wantOwner: 1515, wantUtility: 1500},
		{name: "electricity owner in jail", street: 11, utility: 12, utilityOwn: 1, ownerInJail: true, wantOwner: 1515, wantUtility: 1500},
		{name: "water mortgaged", street: 21, utility: 28, utilityOwn: 1, mortgaged: true, wantOwner: 1515, wantUtility: 1500},
		{name: "water owner in jail", street: 21, utility: 28, utilityOwn: 1, ownerInJail: true, wantOwner: 1515, wantUtility: 1500},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, _ := newTestGame(t, 3)
			g.Tiles[tc.street].Owner = 0
			g.Tiles[tc.utility].Owner = tc.utilityOwn
			g.Tiles[tc.utility].Mortgaged = tc.mortgaged
			if tc.utilityOwn != Bank {
				g.Players[tc.utilityOwn].InJail = tc.ownerInJail
			}
			g.chargeRent(2, 0, tc.street, 15)
			if got := g.Players[0].Cash; got != tc.wantOwner {
				t.Errorf("owner cash = %d, want %d", got, tc.wantOwner)
			}
			if got := g.Players[1].Cash; got != tc.wantUtility {
				t.Errorf("utility cash = %d, want %d", got, tc.wantUtility)
			}
			if got := countEvents(g, "utility_share"); got != 0 {
				t.Errorf("utility_share events = %d, want 0", got)
			}
		})
	}
}

func TestUtilityShareGroups(t *testing.T) {
	tests := []struct {
		name      string
		street    int
		utility   int
		wantShare int
	}{
		{name: "rosa pays electricity", street: 11, utility: 12, wantShare: 1},
		{name: "orange pays electricity", street: 16, utility: 12, wantShare: 1},
		{name: "rot pays water", street: 21, utility: 28, wantShare: 1},
		{name: "gelb pays water", street: 26, utility: 28, wantShare: 1},
		{name: "hellblau pays nothing", street: 6, utility: 12, wantShare: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, _ := newTestGame(t, 3)
			g.Tiles[tc.street].Owner = 0
			g.Tiles[tc.utility].Owner = 1
			g.chargeRent(2, 0, tc.street, 15)
			if got := g.Players[1].Cash - 1500; got != tc.wantShare {
				t.Errorf("share = %d, want %d", got, tc.wantShare)
			}
		})
	}
}

func TestPurchaseDoublePrice(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[3].Owner = 0
	g.offerPurchase(0, 1)
	if g.Pending == nil || !g.Pending.Doubled || g.Pending.Price != 120 {
		t.Fatalf("pending = %+v, want doubled 120", g.Pending)
	}
	if err := g.Buy(0); err != nil {
		t.Fatalf("Buy() error = %v", err)
	}
	if got := g.Players[0].Cash; got != 1380 {
		t.Errorf("cash = %d, want 1380", got)
	}
	if g.Tiles[1].Owner != 0 {
		t.Errorf("owner = %d, want 0", g.Tiles[1].Owner)
	}
}

func TestUnaffordablePurchaseWaitsForPlayer(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[0].Cash = 10
	g.Tiles[6].Owner = 0
	g.offerPurchase(0, 1)
	if g.Auction != nil {
		t.Fatal("auction must not start automatically")
	}
	if g.Pending == nil || g.Pending.Price != 60 || g.TurnPhase != TurnAwaitingPurchase {
		t.Fatalf("pending = %+v phase = %q, want offer for 60/awaiting_purchase", g.Pending, g.TurnPhase)
	}
	if err := g.Buy(0); err == nil {
		t.Fatal("Buy() = nil, want error while cash is short")
	}
	if err := g.Build(0, 6); err == nil {
		t.Fatal("Build() = nil, want error during a purchase decision")
	}
	if err := g.Mortgage(0, 6); err != nil {
		t.Fatalf("Mortgage() error = %v", err)
	}
	if got := g.Players[0].Cash; got != 60 {
		t.Fatalf("cash after mortgage = %d, want 60", got)
	}
	if err := g.Buy(0); err != nil {
		t.Fatalf("Buy() error = %v", err)
	}
	if g.Tiles[1].Owner != 0 {
		t.Errorf("owner = %d, want 0", g.Tiles[1].Owner)
	}
	if g.Auction != nil {
		t.Error("auction started although the player bought the tile")
	}
}

func TestAuction(t *testing.T) {
	tests := []struct {
		name      string
		bid       int
		ownsBrown bool
		wantOwner int
		wantCash  int
		wantBank  bool
	}{
		{name: "regular win", bid: 100, wantOwner: 1, wantCash: 1400},
		{name: "below catalog price", bid: 40, wantOwner: 1, wantCash: 1460},
		{name: "completing group pays 120 percent", bid: 60, ownsBrown: true, wantOwner: 1, wantCash: 1428},
		{name: "no bid stays with bank", bid: 0, wantBank: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, clock := newTestGame(t, 2)
			if tc.ownsBrown {
				g.Tiles[3].Owner = 1
			}
			g.offerPurchase(0, 1)
			if err := g.Decline(0); err != nil {
				t.Fatalf("Decline() error = %v", err)
			}
			if g.Auction == nil {
				t.Fatal("auction not started")
			}
			if tc.bid > 0 {
				if err := g.Bid(1, tc.bid); err != nil {
					t.Fatalf("Bid() error = %v", err)
				}
			}
			clock.Advance(16 * time.Second)
			if !g.Tick(clock.Now()) {
				t.Fatal("Tick() = false, want true")
			}
			if tc.wantBank {
				if g.Tiles[1].Owner != Bank {
					t.Errorf("owner = %d, want bank", g.Tiles[1].Owner)
				}
				return
			}
			if g.Tiles[1].Owner != tc.wantOwner {
				t.Errorf("owner = %d, want %d", g.Tiles[1].Owner, tc.wantOwner)
			}
			if got := g.Players[1].Cash; got != tc.wantCash {
				t.Errorf("cash = %d, want %d", got, tc.wantCash)
			}
			if g.pendingAuctionWin != nil {
				t.Errorf("pendingAuctionWin = %+v, want nil (immediate transfer)", g.pendingAuctionWin)
			}
		})
	}
}

func TestAuctionBidValidation(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, g *Game)
		player  int
		amount  int
		wantErr bool
	}{
		{name: "zero bid", player: 1, amount: 0, wantErr: true},
		{name: "not a multiple of 20", player: 1, amount: 70, wantErr: true},
		{name: "own bid", setup: func(t *testing.T, g *Game) {
			if err := g.Bid(1, 60); err != nil {
				t.Fatalf("Bid(1, 60) error = %v", err)
			}
		}, player: 1, amount: 80, wantErr: true},
		{name: "bid must exceed current bid", setup: func(t *testing.T, g *Game) {
			if err := g.Bid(1, 60); err != nil {
				t.Fatalf("Bid(1, 60) error = %v", err)
			}
		}, player: 0, amount: 60, wantErr: true},
		{name: "below catalog price is allowed", player: 1, amount: 40},
		{name: "minimum bid is allowed", player: 1, amount: 20},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, _ := newTestGame(t, 2)
			g.offerPurchase(0, 1)
			if err := g.Decline(0); err != nil {
				t.Fatalf("Decline() error = %v", err)
			}
			if tc.setup != nil {
				tc.setup(t, g)
			}
			err := g.Bid(tc.player, tc.amount)
			if tc.wantErr && err == nil {
				t.Errorf("Bid(%d, %d) = nil, want error", tc.player, tc.amount)
			}
			if !tc.wantErr && err != nil {
				t.Errorf("Bid(%d, %d) error = %v", tc.player, tc.amount, err)
			}
		})
	}
}

func TestAuctionBidResetsTimer(t *testing.T) {
	tests := []struct {
		name    string
		elapsed time.Duration // time between auction start and the bid
	}{
		{name: "more than five seconds remaining", elapsed: 5 * time.Second},
		{name: "less than five seconds remaining", elapsed: 12 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, clock := newTestGame(t, 2)
			g.offerPurchase(0, 1)
			if err := g.Decline(0); err != nil {
				t.Fatalf("Decline() error = %v", err)
			}
			if g.Auction == nil {
				t.Fatal("auction not started")
			}
			clock.Advance(tc.elapsed)
			if err := g.Bid(1, 100); err != nil {
				t.Fatalf("Bid() error = %v", err)
			}
			want := clock.Now().Add(time.Duration(g.Rules.AuctionSeconds) * time.Second)
			if !g.Auction.EndsAt.Equal(want) {
				t.Errorf("EndsAt = %v, want %v (%d s left after every bid)", g.Auction.EndsAt, want, g.Rules.AuctionSeconds)
			}
		})
	}
}

func TestMortgageAndSale(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	if err := g.Mortgage(0, 1); err != nil {
		t.Fatalf("Mortgage() error = %v", err)
	}
	if got := g.Players[0].Cash; got != 1530 {
		t.Errorf("cash after mortgage = %d, want 1530", got)
	}
	if err := g.Unmortgage(0, 1); err != nil {
		t.Fatalf("Unmortgage() error = %v", err)
	}
	if got := g.Players[0].Cash; got != 1494 {
		t.Errorf("cash after unmortgage = %d, want 1494", got)
	}
	if err := g.SellToBank(0, 1); err != nil {
		t.Fatalf("SellToBank() error = %v", err)
	}
	if got := g.Players[0].Cash; got != 1536 {
		t.Errorf("cash after sale = %d, want 1536", got)
	}
	if g.Tiles[1].Owner != Bank {
		t.Errorf("owner = %d, want bank", g.Tiles[1].Owner)
	}
}

func TestMortgageRequiresBuildingFreeGroup(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[3].Owner = 0
	g.Tiles[3].Houses = 1
	if err := g.Mortgage(0, 1); err == nil {
		t.Error("Mortgage() = nil, want error while group has buildings")
	}
}

func TestSellToBankRequiresBuildingFreeGroup(t *testing.T) {
	for _, houses := range []int{1, 5} {
		t.Run(fmt.Sprintf("sibling_houses_%d", houses), func(t *testing.T) {
			g, _ := newTestGame(t, 2)
			g.Tiles[1].Owner = 0
			g.Tiles[3].Owner = 0
			g.Tiles[3].Houses = houses
			cash := g.Players[0].Cash

			err := g.SellToBank(0, 1)
			if err == nil {
				t.Fatal("SellToBank() = nil, want error while group has buildings")
			}
			re, ok := err.(*RuleError)
			if !ok {
				t.Fatalf("SellToBank() error = %v (%T), want *RuleError", err, err)
			}
			if re.Code != "has_buildings" {
				t.Errorf("error code = %q, want %q", re.Code, "has_buildings")
			}
			if re.Message != "Die Farbgruppe muss frei von Gebäuden sein." {
				t.Errorf("error message = %q, want %q", re.Message, "Die Farbgruppe muss frei von Gebäuden sein.")
			}
			if g.Tiles[1].Owner != 0 {
				t.Errorf("owner = %d, want 0", g.Tiles[1].Owner)
			}
			if got := g.Players[0].Cash; got != cash {
				t.Errorf("cash = %d, want unchanged %d", got, cash)
			}
		})
	}
}

func TestEvenBuilding(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[3].Owner = 0
	if err := g.Build(0, 1); err != nil {
		t.Fatalf("first Build() error = %v", err)
	}
	if err := g.Build(0, 1); err == nil {
		t.Error("second Build() on same tile = nil, want error")
	}
	if err := g.Build(0, 3); err != nil {
		t.Fatalf("Build() on other tile error = %v", err)
	}
	if err := g.Build(0, 1); err != nil {
		t.Fatalf("Build() back on first tile error = %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := g.Build(0, 3); err != nil {
			t.Fatalf("Build() tile 3 iteration %d error = %v", i, err)
		}
		if err := g.Build(0, 1); err != nil {
			t.Fatalf("Build() tile 1 iteration %d error = %v", i, err)
		}
	}
	if err := g.Build(0, 3); err != nil {
		t.Fatalf("Build() tile 3 error = %v", err)
	}
	// Both tiles now have four houses.
	if err := g.Build(0, 1); err != nil {
		t.Fatalf("hotel Build() error = %v", err)
	}
	if g.Tiles[1].Houses != 5 {
		t.Fatalf("houses = %d, want hotel", g.Tiles[1].Houses)
	}
	cashBefore := g.Players[0].Cash
	if err := g.SellBuilding(0, 1); err != nil {
		t.Fatalf("SellBuilding() error = %v", err)
	}
	if g.Tiles[1].Houses != 4 {
		t.Errorf("houses = %d, want 4", g.Tiles[1].Houses)
	}
	if got := g.Players[0].Cash - cashBefore; got != 25 {
		t.Errorf("refund = %d, want 25", got)
	}
}

func TestEvenSelling(t *testing.T) {
	g, _ := newTestGame(t, 2)
	for _, idx := range []int{6, 8, 9} {
		g.Tiles[idx].Owner = 0
	}

	// Uneven group 2/2/1: only a street on the maximum level (2) may be sold.
	g.Tiles[6].Houses = 2
	g.Tiles[8].Houses = 2
	g.Tiles[9].Houses = 1
	cashBefore := g.Players[0].Cash
	if err := g.SellBuilding(0, 9); err == nil {
		t.Error("SellBuilding(0, 9) from the lowest level = nil, want error")
	} else if re, ok := err.(*RuleError); !ok || re.Code != "even_sell" {
		t.Errorf("SellBuilding(0, 9) error = %v (%T), want *RuleError with code even_sell", err, err)
	}
	if got := g.Players[0].Cash; got != cashBefore {
		t.Errorf("cash after rejected sale = %d, want %d", got, cashBefore)
	}
	if got := g.Tiles[9].Houses; got != 1 {
		t.Errorf("houses on tile 9 after rejected sale = %d, want 1", got)
	}
	if err := g.SellBuilding(0, 6); err != nil {
		t.Fatalf("SellBuilding(0, 6) error = %v", err)
	}
	if got := g.Tiles[6].Houses; got != 1 {
		t.Errorf("houses on tile 6 = %d, want 1", got)
	}
	if got := g.Players[0].Cash - cashBefore; got != 25 {
		t.Errorf("refund = %d, want 25", got)
	}

	// Hotel group 5/4/4: the hotel counts as level 5 and must be sold first.
	g.Tiles[6].Houses = 5
	g.Tiles[8].Houses = 4
	g.Tiles[9].Houses = 4
	cashBefore = g.Players[0].Cash
	if err := g.SellBuilding(0, 8); err == nil {
		t.Error("SellBuilding(0, 8) from level 4 next to a hotel = nil, want error")
	} else if re, ok := err.(*RuleError); !ok || re.Code != "even_sell" {
		t.Errorf("SellBuilding(0, 8) error = %v (%T), want *RuleError with code even_sell", err, err)
	}
	if got := g.Players[0].Cash; got != cashBefore {
		t.Errorf("cash after rejected hotel-group sale = %d, want %d", got, cashBefore)
	}
	if got := g.Tiles[8].Houses; got != 4 {
		t.Errorf("houses on tile 8 after rejected sale = %d, want 4", got)
	}
	if err := g.SellBuilding(0, 6); err != nil {
		t.Fatalf("SellBuilding(0, 6) hotel sale error = %v", err)
	}
	if got := g.Tiles[6].Houses; got != 4 {
		t.Errorf("houses on tile 6 after hotel sale = %d, want 4", got)
	}
	if got := g.Players[0].Cash - cashBefore; got != 25 {
		t.Errorf("hotel refund = %d, want 25", got)
	}
}

func TestDebtInsteadOfBankruptcy(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[1].Houses = 1
	// Extra liquid assets keep the debt coverable, so it must enter the debt
	// phase instead of triggering automatic bankruptcy.
	g.Tiles[37].Owner = 0
	g.Tiles[39].Owner = 0
	g.Players[0].Cash = 5
	received := g.settle(0, map[int]int{1: 500})
	if g.Players[0].Bankrupt {
		t.Fatal("player went bankrupt instead of into debt")
	}
	if got := g.Players[0].Cash; got != -495 {
		t.Errorf("cash = %d, want -495", got)
	}
	if got := received[1]; got != 500 {
		t.Errorf("creditor received = %d, want 500", got)
	}
	if g.Players[1].Cash != 2000 {
		t.Errorf("creditor cash = %d, want 2000", g.Players[1].Cash)
	}
	if g.Tiles[1].Owner != 0 || g.Tiles[1].Houses != 1 {
		t.Errorf("tile changed: %+v", g.Tiles[1])
	}
	if g.Debtor != 0 {
		t.Errorf("debtor = %d, want 0", g.Debtor)
	}
	if g.TurnPhase == TurnAwaitingDebt {
		t.Errorf("turn phase changed inside settle to %q", g.TurnPhase)
	}
	g.debtCheckpoint()
	if g.TurnPhase != TurnAwaitingDebt {
		t.Errorf("turn phase = %q, want %q after checkpoint", g.TurnPhase, TurnAwaitingDebt)
	}
}

func TestMultiCreditorDebt(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[39].Owner = 0 // coverable debt, not automatic bankruptcy
	g.Players[0].Cash = 11
	received := g.settle(0, map[int]int{1: 50, 2: 50})
	if got := g.Players[0].Cash; got != -89 {
		t.Errorf("debtor cash = %d, want -89", got)
	}
	if received[1] != 50 || received[2] != 50 {
		t.Errorf("shares = %d/%d, want 50/50", received[1], received[2])
	}
	if g.Players[1].Cash != 1550 || g.Players[2].Cash != 1550 {
		t.Errorf("creditor cash = %d/%d, want 1550/1550", g.Players[1].Cash, g.Players[2].Cash)
	}
	if g.Debtor != 0 {
		t.Errorf("debtor = %d, want 0", g.Debtor)
	}
}

func TestDebtBlocksPlayAndMortgageClearsIt(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 1 // Zollgasse, rent 2
	g.Tiles[3].Owner = 0 // Münzgasse, mortgage value 30
	g.Players[0].Cash = 1
	setDice(g, 1, 0) // lands on 1, cannot cover the rent
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.Current != 0 || g.TurnPhase != TurnAwaitingDebt {
		t.Fatalf("current = %d phase = %q, want 0/awaiting_debt", g.Current, g.TurnPhase)
	}
	if got := g.Players[0].Cash; got != -1 {
		t.Errorf("cash = %d, want -1", got)
	}
	if err := g.Roll(0); err == nil {
		t.Error("Roll() while in debt = nil, want error")
	}
	if err := g.Mortgage(0, 3); err != nil {
		t.Fatalf("Mortgage() error = %v", err)
	}
	if got := g.Players[0].Cash; got != 29 {
		t.Errorf("cash after mortgage = %d, want 29", got)
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestAdvanceTurnStartsDebtPhase(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[1].Cash = -5
	g.advanceTurn()
	if g.Current != 1 || g.TurnPhase != TurnAwaitingDebt {
		t.Errorf("current = %d phase = %q, want 1/awaiting_debt", g.Current, g.TurnPhase)
	}
	if g.Debtor != 1 {
		t.Errorf("debtor = %d, want 1", g.Debtor)
	}
}

func TestGiveUpWhenInDebt(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[1].Houses = 1
	g.Players[0].Cash = -10
	g.Debtor = 0
	g.TurnPhase = TurnAwaitingDebt
	if err := g.GiveUp(0); err != nil {
		t.Fatalf("GiveUp() error = %v", err)
	}
	if !g.Players[0].Bankrupt {
		t.Error("player is not bankrupt after giving up")
	}
	if g.Tiles[1].Owner != Bank || g.Tiles[1].Houses != 0 {
		t.Errorf("tile not returned to bank: %+v", g.Tiles[1])
	}
	if g.Phase != PhaseFinished || g.Winner != 1 {
		t.Errorf("phase = %q winner = %d, want finished/1", g.Phase, g.Winner)
	}
}

func TestGiveUpRequiresDebt(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[0].Cash = 10
	if err := g.GiveUp(0); err == nil {
		t.Error("GiveUp() without debt = nil, want error")
	}
}

func TestForfeitWithoutDebt(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Players[0].Cash = 700
	g.Tiles[1].Owner = 0
	g.Tiles[1].Houses = 2
	g.Tiles[3].Owner = 0
	g.Tiles[3].Mortgaged = true
	if err := g.Forfeit(0); err != nil {
		t.Fatalf("Forfeit() error = %v", err)
	}
	if !g.Players[0].Bankrupt {
		t.Error("player is not bankrupt after forfeiting")
	}
	if got := g.Players[0].Cash; got != 0 {
		t.Errorf("cash = %d, want 0", got)
	}
	for _, idx := range []int{1, 3} {
		if g.Tiles[idx].Owner != Bank || g.Tiles[idx].Houses != 0 {
			t.Errorf("tile %d not returned to bank: %+v", idx, g.Tiles[idx])
		}
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestForfeitDuringPurchaseDiscardsOffer(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Players[0].Cash = 100
	setDice(g, 1, 0)
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.TurnPhase != TurnAwaitingPurchase || g.Pending == nil {
		t.Fatalf("turn phase = %q pending = %+v, want awaiting_purchase with an offer", g.TurnPhase, g.Pending)
	}
	if err := g.Forfeit(0); err != nil {
		t.Fatalf("Forfeit() error = %v", err)
	}
	if g.Pending != nil {
		t.Errorf("pending = %+v after forfeiting, want nil", g.Pending)
	}
	if g.Auction != nil {
		t.Errorf("auction = %+v after forfeiting, want nil", g.Auction)
	}
	if g.Tiles[1].Owner != Bank {
		t.Errorf("tile 1 owner = %d, want bank", g.Tiles[1].Owner)
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestForfeitDuringJail(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Players[0].InJail = true
	g.Players[0].JailAttempts = 1
	g.TurnPhase = TurnAwaitingJail
	if err := g.Forfeit(0); err != nil {
		t.Fatalf("Forfeit() error = %v", err)
	}
	if !g.Players[0].Bankrupt {
		t.Error("player is not bankrupt after forfeiting")
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestForfeitEndsGame(t *testing.T) {
	g, _ := newTestGame(t, 2)
	if err := g.Forfeit(0); err != nil {
		t.Fatalf("Forfeit() error = %v", err)
	}
	if g.Phase != PhaseFinished || g.Winner != 1 {
		t.Errorf("phase = %q winner = %d, want finished/1", g.Phase, g.Winner)
	}
	if g.TurnPhase != TurnFinished {
		t.Errorf("turn phase = %q, want %q", g.TurnPhase, TurnFinished)
	}
	if g.Pending != nil {
		t.Errorf("pending = %+v after the game ended, want nil", g.Pending)
	}
}

func TestForfeitConsumesExtraTurn(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.extraTurn = true
	g.TurnPhase = TurnAwaitingPurchase
	g.Pending = &PendingPurchase{Tile: 1, Price: 60}
	if err := g.Forfeit(0); err != nil {
		t.Fatalf("Forfeit() error = %v", err)
	}
	if g.Current != 1 {
		t.Errorf("current = %d, want 1 (the double must not grant a reroll)", g.Current)
	}
}

func TestForfeitLapsesTrades(t *testing.T) {
	g, _ := newTestGame(t, 3)
	if _, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeCash(0, 1, 10),
		tradeCash(1, 0, 5),
	}}); err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	if err := g.Forfeit(0); err != nil {
		t.Fatalf("Forfeit() error = %v", err)
	}
	if len(g.Trades) != 1 || g.Trades[0].Status != TradeLapsed {
		t.Errorf("trades = %+v, want one lapsed offer", g.Trades)
	}
}

func TestForfeitRejectsInvalidPhase(t *testing.T) {
	tests := []struct {
		name   string
		player int
		setup  func(g *Game)
		code   string
	}{
		{
			name:   "debt phase",
			player: 0,
			setup: func(g *Game) {
				g.Players[0].Cash = -10
				g.TurnPhase = TurnAwaitingDebt
			},
			code: "wrong_phase",
		},
		{
			name:   "auction",
			player: 0,
			setup: func(g *Game) {
				g.TurnPhase = TurnAuction
				g.Auction = &Auction{Tile: 1, MinBid: 10}
			},
			code: "wrong_phase",
		},
		{
			name:   "not the current player",
			player: 1,
			setup:  func(g *Game) {},
			code:   "not_your_turn",
		},
		{
			name:   "finished game",
			player: 0,
			setup:  func(g *Game) { g.Phase = PhaseFinished },
			code:   "game_over",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, _ := newTestGame(t, 3)
			tc.setup(g)
			err := g.Forfeit(tc.player)
			re, ok := err.(*RuleError)
			if !ok {
				t.Fatalf("Forfeit() error = %v (%T), want *RuleError", err, err)
			}
			if re.Code != tc.code {
				t.Errorf("code = %q, want %q", re.Code, tc.code)
			}
		})
	}
}

func TestLeaveDuringPurchaseClearsOffer(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Players[0].Connected = false
	setDice(g, 1, 0)
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.TurnPhase != TurnAwaitingPurchase || g.Pending == nil {
		t.Fatalf("turn phase = %q pending = %+v, want awaiting_purchase with an offer", g.TurnPhase, g.Pending)
	}
	if err := g.Leave(0); err != nil {
		t.Fatalf("Leave() error = %v", err)
	}
	if g.Pending != nil {
		t.Errorf("pending = %+v after leaving, want nil", g.Pending)
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestCardBankPayoutAndRecycling(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Decks[board.DeckChest].Draw = []string{"chest-bank-error", "chest-doctor"}
	g.drawAndApply(0, board.DeckChest, 0)
	if got := g.Players[0].Cash; got != 1700 {
		t.Errorf("cash = %d, want 1700", got)
	}
	draw := g.Decks[board.DeckChest].Draw
	if len(draw) != 2 || draw[len(draw)-1] != "chest-bank-error" {
		t.Errorf("deck = %v, want used card at bottom", draw)
	}
}

func TestCardEventCarriesDeck(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Decks[board.DeckChest].Draw = []string{"chest-bank-error"}
	g.drawAndApply(0, board.DeckChest, 0)
	var card *Event
	for i := range g.Events {
		if g.Events[i].Type == "card" {
			card = &g.Events[i]
		}
	}
	if card == nil {
		t.Fatal("no card event logged")
	}
	if card.Deck != board.DeckChest {
		t.Errorf("deck = %q, want %q", card.Deck, board.DeckChest)
	}
}

func TestCardAdvanceLos(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[0].Position = 36
	g.Decks[board.DeckChance].Draw = []string{"chance-advance-los"}
	g.drawAndApply(0, board.DeckChance, 0)
	if g.Players[0].Position != 0 {
		t.Errorf("position = %d, want 0", g.Players[0].Position)
	}
	if got := g.Players[0].Cash; got != 1700 {
		t.Errorf("cash = %d, want 1700", got)
	}
}

func TestMoveEventsCarryDirection(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.moveForward(0, 3, false)
	if got := g.Events[len(g.Events)-1].Type; got != "move" {
		t.Errorf("forward move event = %q, want move", got)
	}
	g.moveBackward(0, 3)
	if got := g.Events[len(g.Events)-1].Type; got != "move_back" {
		t.Errorf("backward move event = %q, want move_back", got)
	}
	if got := g.Players[0].Position; got != 0 {
		t.Errorf("position = %d, want 0", got)
	}
}

func TestJailFreeCardKeptAndUsed(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Decks[board.DeckChest].Draw = []string{"chest-jail-free"}
	g.drawAndApply(0, board.DeckChest, 0)
	if len(g.Players[0].JailCards) != 1 {
		t.Fatalf("jail cards = %d, want 1", len(g.Players[0].JailCards))
	}
	for _, id := range g.Decks[board.DeckChest].Draw {
		if id == "chest-jail-free" {
			t.Error("jail-free card was returned while held")
		}
	}
	g.sendToJail(0)
	g.TurnPhase = TurnAwaitingJail
	setDice(g, 1, 2)
	if err := g.JailOption(0, JailOptionCard); err != nil {
		t.Fatalf("JailOption(card) error = %v", err)
	}
	if len(g.Players[0].JailCards) != 0 {
		t.Errorf("jail cards = %d, want 0", len(g.Players[0].JailCards))
	}
	if g.Players[0].InJail {
		t.Error("player still in jail")
	}
}

func TestJailThirdAttemptCostsFine(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[0].InJail = true
	g.Players[0].Position = 10
	g.Players[0].JailAttempts = 2
	g.Tiles[13].Owner = 0
	g.TurnPhase = TurnAwaitingJail
	setDice(g, 1, 2)
	if err := g.JailOption(0, JailOptionRoll); err != nil {
		t.Fatalf("JailOption(roll) error = %v", err)
	}
	if got := g.Players[0].Cash; got != 1450 {
		t.Errorf("cash = %d, want 1450", got)
	}
	if g.Players[0].Position != 13 {
		t.Errorf("position = %d, want 13", g.Players[0].Position)
	}
	if g.Current != 1 {
		t.Errorf("current = %d, want 1", g.Current)
	}
}

func TestJailAllowsMortgageToRaiseFine(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[0].InJail = true
	g.Players[0].Position = 10
	g.Players[0].Cash = 30
	g.Tiles[1].Owner = 0
	g.TurnPhase = TurnAwaitingJail
	if err := g.Mortgage(0, 1); err != nil {
		t.Fatalf("Mortgage() in jail error = %v", err)
	}
	if got := g.Players[0].Cash; got != 60 {
		t.Fatalf("cash after mortgage = %d, want 60", got)
	}
	setDice(g, 1, 2)
	if err := g.JailOption(0, JailOptionPay); err != nil {
		t.Fatalf("JailOption(pay) error = %v", err)
	}
	if g.Players[0].InJail {
		t.Error("player still in jail after paying the fine")
	}
	if got := g.Players[0].Cash; got != 10 {
		t.Errorf("cash after fine = %d, want 10", got)
	}
}

func TestJailDoubleMovesWithoutExtraTurn(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[0].InJail = true
	g.Players[0].Position = 10
	g.Tiles[14].Owner = 0
	g.TurnPhase = TurnAwaitingJail
	setDice(g, 2, 2)
	if err := g.JailOption(0, JailOptionRoll); err != nil {
		t.Fatalf("JailOption(roll) error = %v", err)
	}
	if g.Players[0].Position != 14 {
		t.Errorf("position = %d, want 14", g.Players[0].Position)
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestRollAndBuyAdvancesTurn(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Decks[board.DeckChest].Draw = []string{"chest-bank-error"}
	setDice(g, 1, 1)
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.Current != 0 || g.TurnPhase != TurnAwaitingRoll {
		t.Fatalf("double should grant another turn, current = %d phase = %q", g.Current, g.TurnPhase)
	}
	setDice(g, 1, 2)
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.TurnPhase != TurnAwaitingPurchase {
		t.Fatalf("turn phase = %q, want awaiting_purchase", g.TurnPhase)
	}
	if err := g.Buy(0); err != nil {
		t.Fatalf("Buy() error = %v", err)
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestRentInJailPaysNothing(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 1
	g.Players[1].InJail = true
	g.Players[0].Position = 0
	setDice(g, 1, 2) // lands on 3? 0+3 = 3, owned by nobody; use direct charge
	g.chargeRent(0, 1, 1, g.rentAmount(1))
	if g.Players[0].Cash != 1500 || g.Players[1].Cash != 1500 {
		t.Errorf("rent was charged while owner in jail: %d/%d", g.Players[0].Cash, g.Players[1].Cash)
	}
}

func tradeTile(from, to, tile int) TradeTransfer {
	return TradeTransfer{From: from, To: to, Kind: TradeTile, Tile: tile}
}

func tradeCash(from, to, amount int) TradeTransfer {
	return TradeTransfer{From: from, To: to, Kind: TradeCash, Cash: amount}
}

func tradeCard(from, to int) TradeTransfer {
	return TradeTransfer{From: from, To: to, Kind: TradeCard, Cards: 1}
}

func TestTradeAccept(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 1
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1), tradeTile(1, 0, 5),
		tradeCash(0, 1, 20), tradeCash(1, 0, 10),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade() error = %v", err)
	}
	if g.Tiles[1].Owner != 1 || g.Tiles[5].Owner != 0 {
		t.Errorf("tiles not transferred: %d/%d", g.Tiles[1].Owner, g.Tiles[5].Owner)
	}
	if g.Players[0].Cash != 1490 || g.Players[1].Cash != 1510 {
		t.Errorf("cash = %d/%d, want 1490/1510", g.Players[0].Cash, g.Players[1].Cash)
	}
}

func TestTradeThreePlayers(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 1
	g.Tiles[15].Owner = 2
	g.Players[1].JailCards = []string{"chance-jail-free"}

	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1),
		tradeCash(0, 2, 50),
		tradeCash(1, 2, 100),
		tradeTile(2, 0, 15),
		tradeCard(1, 0),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	offer := g.openTradeByID(id)
	if offer == nil {
		t.Fatal("offer is not open")
	}
	if !slices.Equal(offer.Participants, []int{0, 1, 2}) {
		t.Errorf("participants = %v, want [0 1 2]", offer.Participants)
	}

	// A single acceptance must not move anything.
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade(1) error = %v", err)
	}
	if g.Tiles[1].Owner != 0 || g.Players[0].Cash != 1500 {
		t.Fatal("trade was applied before every participant accepted")
	}

	if err := g.RespondTrade(2, id, true); err != nil {
		t.Fatalf("RespondTrade(2) error = %v", err)
	}
	if offer.Status != TradeAccepted {
		t.Errorf("status = %q, want accepted", offer.Status)
	}
	if g.Tiles[1].Owner != 1 || g.Tiles[5].Owner != 1 || g.Tiles[15].Owner != 0 {
		t.Errorf("tiles = %d/%d/%d, want 1/1/0", g.Tiles[1].Owner, g.Tiles[5].Owner, g.Tiles[15].Owner)
	}
	if g.Players[0].Cash != 1450 || g.Players[1].Cash != 1400 || g.Players[2].Cash != 1650 {
		t.Errorf("cash = %d/%d/%d, want 1450/1400/1650", g.Players[0].Cash, g.Players[1].Cash, g.Players[2].Cash)
	}
	if len(g.Players[0].JailCards) != 1 || len(g.Players[1].JailCards) != 0 {
		t.Errorf("cards = %d/%d, want 1/0", len(g.Players[0].JailCards), len(g.Players[1].JailCards))
	}
	for seat := range g.Players {
		if g.Players[seat].Stats.Trades != 1 {
			t.Errorf("player %d trades = %d, want 1", seat, g.Players[seat].Stats.Trades)
		}
	}
}

func TestTradeDeclineByOneParticipant(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[1].Owner = 0
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1),
		tradeCash(1, 2, 10),
		tradeCash(2, 0, 20),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade(1) error = %v", err)
	}
	if err := g.RespondTrade(2, id, false); err != nil {
		t.Fatalf("RespondTrade(2) error = %v", err)
	}
	if g.openTradeByID(id) != nil {
		t.Error("offer is still open after a decline")
	}
	if g.Tiles[1].Owner != 0 {
		t.Errorf("tile owner = %d, want 0", g.Tiles[1].Owner)
	}
}

func TestTradeRejectsBuiltTile(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[3].Owner = 0
	g.Tiles[1].Houses = 1
	if _, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeTile(0, 1, 1)}}); err == nil {
		t.Error("ProposeTrade() = nil, want error for built tile")
	}
}

func TestTradeRejectsOverspending(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Players[0].Cash = 150
	if _, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeCash(0, 1, 100),
		tradeCash(0, 2, 100),
	}}); err == nil {
		t.Error("ProposeTrade() = nil, want error for cash over the payer's balance")
	}
}

func TestTradeRejectsDuplicateTile(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	if _, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1),
		tradeTile(0, 1, 1),
	}}); err == nil {
		t.Error("ProposeTrade() = nil, want error for a duplicated tile")
	}
}

func TestTradeRequiresProposerParticipant(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[1].Owner = 0
	_, err := g.ProposeTrade(2, TradeInput{Transfers: []TradeTransfer{tradeTile(0, 1, 1)}})
	assertRuleCode(t, err, "invalid_trade")
}

func TestTradePendingWithSameParticipants(t *testing.T) {
	g, _ := newTestGame(t, 3)
	if _, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}}); err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	// The current player proposing again (still pre-roll) reaches the
	// duplicate-offer check. The fresh participant window also admits
	// non-current proposers pre-roll (see TestFreshTradeParticipantWindow).
	_, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeCash(0, 1, 5),
	}})
	assertRuleCode(t, err, "trade_pending")
}

func TestTradeLapsesOnRoll(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[5].Owner = 1
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(1, 0, 5),
		tradeCash(0, 1, 10),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	setDice(g, 1, 2)
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	for _, tr := range g.Trades {
		if tr.ID == id && tr.Status != TradeLapsed {
			t.Errorf("status = %q, want lapsed", tr.Status)
		}
	}
}

func TestTradeAllowedWhileInJail(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 1
	g.Players[0].InJail = true
	g.Players[0].Position = 10
	g.TurnPhase = TurnAwaitingJail

	// The jailed active player may propose a trade before the jail roll.
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1), tradeTile(1, 0, 5),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() in jail error = %v", err)
	}
	// ... and the opponent may answer it.
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade() in jail error = %v", err)
	}
	if g.Tiles[1].Owner != 1 || g.Tiles[5].Owner != 0 {
		t.Errorf("tiles not transferred: %d/%d", g.Tiles[1].Owner, g.Tiles[5].Owner)
	}
	if !g.Players[0].InJail {
		t.Error("player left jail by trading")
	}
}

func TestTradeLapsesOnJailRoll(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[5].Owner = 1
	g.Players[0].InJail = true
	g.Players[0].Position = 10
	g.TurnPhase = TurnAwaitingJail
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(1, 0, 5),
		tradeCash(0, 1, 10),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	setDice(g, 1, 2)
	if err := g.JailOption(0, JailOptionRoll); err != nil {
		t.Fatalf("JailOption(roll) error = %v", err)
	}
	for _, tr := range g.Trades {
		if tr.ID == id && tr.Status != TradeLapsed {
			t.Errorf("status = %q, want lapsed", tr.Status)
		}
	}
}

func TestTradeCounterSupersedesOffer(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 1
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1), tradeTile(1, 0, 5), tradeCash(0, 1, 20),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	// The recipient counters with all transfers reversed.
	counterID, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{
		tradeTile(1, 0, 5), tradeTile(0, 1, 1), tradeCash(1, 0, 20),
	}, CounterTo: id})
	if err != nil {
		t.Fatalf("ProposeTrade() counter error = %v", err)
	}
	for _, tr := range g.Trades {
		if tr.ID == id && tr.Status != TradeCountered {
			t.Errorf("original status = %q, want countered", tr.Status)
		}
	}
	if err := g.RespondTrade(1, id, true); err == nil {
		t.Error("RespondTrade() on countered offer = nil, want error")
	}
	if err := g.RespondTrade(0, counterID, true); err != nil {
		t.Fatalf("RespondTrade() counter error = %v", err)
	}
	if g.Tiles[1].Owner != 1 || g.Tiles[5].Owner != 0 {
		t.Errorf("tiles not transferred: %d/%d", g.Tiles[1].Owner, g.Tiles[5].Owner)
	}
}

func TestTradeCounterByParticipant(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 1
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1), tradeTile(1, 0, 5), tradeCash(2, 0, 10),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	counterID, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{
		tradeTile(1, 0, 5), tradeTile(0, 1, 1), tradeCash(0, 2, 20),
	}, CounterTo: id})
	if err != nil {
		t.Fatalf("counter by participant error = %v", err)
	}
	// Everyone but the countering player has to agree again.
	if err := g.RespondTrade(0, counterID, true); err != nil {
		t.Fatalf("RespondTrade(0) error = %v", err)
	}
	if err := g.RespondTrade(2, counterID, true); err != nil {
		t.Fatalf("RespondTrade(2) error = %v", err)
	}
	for _, tr := range g.Trades {
		if tr.ID == counterID && tr.Status != TradeAccepted {
			t.Errorf("counter status = %q, want accepted", tr.Status)
		}
	}
}

func TestTradeCounterMayChangeParticipants(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 1
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1), tradeTile(1, 0, 5), tradeCash(2, 0, 10),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	// The counter drops the third player and only involves the two owners.
	counterID, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{
		tradeTile(1, 0, 5), tradeTile(0, 1, 1),
	}, CounterTo: id})
	if err != nil {
		t.Fatalf("ProposeTrade() counter error = %v", err)
	}
	offer := g.openTradeByID(counterID)
	if offer == nil || !slices.Equal(offer.Participants, []int{0, 1}) {
		t.Fatalf("counter = %+v, want participants [0 1]", offer)
	}
	if err := g.RespondTrade(2, counterID, true); err == nil {
		t.Error("RespondTrade() by a dropped participant = nil, want error")
	}
	if err := g.RespondTrade(0, counterID, true); err != nil {
		t.Fatalf("RespondTrade(0) error = %v", err)
	}
	if offer.Status != TradeAccepted {
		t.Errorf("status = %q, want accepted", offer.Status)
	}
}

func TestTradeCounterRejectsForeignOffer(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Tiles[1].Owner = 0
	g.Tiles[5].Owner = 1
	id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{
		tradeTile(0, 1, 1), tradeTile(1, 0, 5),
	}})
	if err != nil {
		t.Fatalf("ProposeTrade() error = %v", err)
	}
	// A third player may not counter an offer he is not part of.
	if _, err := g.ProposeTrade(2, TradeInput{Transfers: []TradeTransfer{
		tradeCash(1, 2, 1),
	}, CounterTo: id}); err == nil {
		t.Error("ProposeTrade() counter by third player = nil, want error")
	}
	// An unknown counter id must not touch the open offer.
	if _, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{
		tradeCash(0, 1, 1),
	}, CounterTo: "missing"}); err == nil {
		t.Error("ProposeTrade() counter with unknown id = nil, want error")
	}
	for _, tr := range g.Trades {
		if tr.ID == id && tr.Status != TradeOpen {
			t.Errorf("status changed to %q", tr.Status)
		}
	}
}

func TestThreeDoublesSendToJail(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Decks[board.DeckChest].Draw = []string{"chest-bank-error", "chest-bank-error", "chest-bank-error"}
	setDice(g, 1, 1)
	for i := 0; i < 3; i++ {
		if err := g.Roll(0); err != nil {
			t.Fatalf("Roll() %d error = %v", i, err)
		}
	}
	if !g.Players[0].InJail || g.Players[0].Position != 10 {
		t.Errorf("player not in jail: %+v", g.Players[0])
	}
	if g.Current == 0 {
		t.Error("turn did not pass after third double")
	}
}

// --- Debt-focus / liquidation-value tests (splits A+B) ---

func TestLiquidationValue(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Players[0].Cash = 100
	g.Tiles[11].Owner = 0  // Sell 98, Build 100 (50 per house)
	g.Tiles[11].Houses = 2 // 2 * 50 = 100
	g.Tiles[39].Owner = 0  // Sell 280
	g.Tiles[37].Owner = 0  // Sell 245, Build 200 (100 per level)
	g.Tiles[37].Houses = 5 // hotel = 5 * 100 = 500
	g.Tiles[31].Owner = 0  // mortgaged -> 0
	g.Tiles[31].Mortgaged = true

	want := 100 + 2*50 + 98 + 280 + 5*100 + 245
	if got := g.liquidationValue(0); got != want {
		t.Errorf("liquidationValue(0) = %d, want %d", got, want)
	}
	if got := g.liquidationValue(1); got != 1500 {
		t.Errorf("liquidationValue(1) = %d, want 1500 (untouched seat)", got)
	}
	if got := g.liquidationValue(99); got != 0 {
		t.Errorf("liquidationValue(99) = %d, want 0", got)
	}
	g.Players[0].Cash = -50
	if got := g.liquidationValue(0); got != want-150 {
		t.Errorf("liquidationValue(0) with negative cash = %d, want %d", got, want-150)
	}
}

func TestBidUpToLiquidationValue(t *testing.T) {
	t.Run("limit is liquidation value", func(t *testing.T) {
		g, _ := newTestGame(t, 2)
		g.Players[1].Cash = 100
		g.Tiles[39].Owner = 1 // Sell 280 -> liquidation value 380
		g.offerPurchase(0, 1)
		if err := g.Decline(0); err != nil {
			t.Fatalf("Decline() error = %v", err)
		}
		if got := g.liquidationValue(1); got != 380 {
			t.Fatalf("liquidationValue(1) = %d, want 380", got)
		}
		if err := g.Bid(1, 400); err == nil {
			t.Error("Bid(400) above liquidation value = nil, want error")
		} else if re, ok := err.(*RuleError); !ok || re.Code != "insufficient_cash" {
			t.Errorf("Bid(400) error = %v (%T), want insufficient_cash", err, err)
		}
		if err := g.Bid(1, 380); err != nil {
			t.Fatalf("Bid(380) at liquidation value error = %v", err)
		}
		if g.Auction.Bidder != 1 || g.Auction.Bid != 380 {
			t.Errorf("auction = %+v, want bidder 1 at 380", g.Auction)
		}
	})
	t.Run("step and minimum unchanged", func(t *testing.T) {
		g, _ := newTestGame(t, 2)
		g.offerPurchase(0, 1)
		if err := g.Decline(0); err != nil {
			t.Fatalf("Decline() error = %v", err)
		}
		if err := g.Bid(1, 70); err == nil {
			t.Error("Bid(70) = nil, want invalid_bid")
		}
		if err := g.Bid(1, 20); err != nil {
			t.Errorf("Bid(20) minimum error = %v", err)
		}
	})
}

func TestAuctionWinnerDebtBlocksAndResumes(t *testing.T) {
	g, clock := newTestGame(t, 3)
	g.Players[2].Cash = 100
	g.Tiles[39].Owner = 2 // liquidation value 380, so 200 is bidable
	g.offerPurchase(0, 1)
	if err := g.Decline(0); err != nil {
		t.Fatalf("Decline() error = %v", err)
	}
	if err := g.Bid(2, 200); err != nil {
		t.Fatalf("Bid(2, 200) error = %v", err)
	}
	clock.Advance(16 * time.Second)
	if !g.Tick(clock.Now()) {
		t.Fatal("Tick() = false, want true (auction resolved)")
	}
	if g.Tiles[1].Owner != Bank {
		t.Errorf("tile owner = %d, want Bank while auction debt is open", g.Tiles[1].Owner)
	}
	if g.pendingAuctionWin == nil {
		t.Error("pendingAuctionWin = nil, want held-back win")
	}
	if got := g.Players[2].Cash; got != -100 {
		t.Errorf("winner cash = %d, want -100", got)
	}
	if g.Debtor != 2 {
		t.Errorf("debtor = %d, want 2", g.Debtor)
	}
	if g.TurnPhase != TurnAwaitingDebt || g.Current != 0 {
		t.Fatalf("phase = %q current = %d, want awaiting_debt/0", g.TurnPhase, g.Current)
	}
	if err := g.Roll(0); err == nil {
		t.Error("Roll(current) during foreign debt = nil, want error")
	}
	if err := g.Mortgage(2, 39); err != nil {
		t.Fatalf("Mortgage(debtor) error = %v", err)
	}
	if g.Tiles[1].Owner != 2 {
		t.Errorf("tile owner after settlement = %d, want winner 2", g.Tiles[1].Owner)
	}
	if g.pendingAuctionWin != nil {
		t.Errorf("pendingAuctionWin = %+v, want nil after settlement", g.pendingAuctionWin)
	}
	if g.Debtor != -1 {
		t.Errorf("debtor after clearing = %d, want -1", g.Debtor)
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll (one rotation)",
			g.Current, g.TurnPhase)
	}
	if lastEvent(g, "auction_debt") == nil {
		t.Error("auction_debt event missing")
	}
	if lastEvent(g, "auction_transfer") == nil {
		t.Error("auction_transfer event missing")
	}
}

func TestAuction120PercentDebt(t *testing.T) {
	tests := []struct {
		name     string
		cushion  bool
		wantDebt bool
	}{
		{name: "coverable enters debt phase", cushion: true, wantDebt: true},
		{name: "uncoverable bankrupts", cushion: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, clock := newTestGame(t, 3)
			g.Players[1].Cash = 178
			g.Tiles[3].Owner = 1  // completes the brown group with tile 1
			g.Tiles[39].Owner = 1 // cushion: makes the 220 bid legal under the 120% check
			g.offerPurchase(0, 1)
			if err := g.Decline(0); err != nil {
				t.Fatalf("Decline() error = %v", err)
			}
			if err := g.Bid(1, 220); err != nil {
				t.Fatalf("Bid(220) error = %v", err)
			}
			if !tc.cushion {
				g.Tiles[39].Owner = Bank // drop the cushion so the debt is uncoverable at resolution
			}
			clock.Advance(16 * time.Second)
			g.Tick(clock.Now())

			doubled := lastEvent(g, "double_price")
			if doubled == nil || doubled.Amount != 264 {
				t.Fatalf("double_price event = %+v, want amount 264 (120%% of 220)", doubled)
			}
			if tc.wantDebt {
				if g.Players[1].Bankrupt || g.Debtor != 1 {
					t.Fatalf("bankrupt = %v debtor = %d, want debt phase for 1", g.Players[1].Bankrupt, g.Debtor)
				}
				if got := g.Players[1].Cash; got != -86 {
					t.Errorf("winner cash = %d, want -86", got)
				}
				if g.Tiles[1].Owner != Bank {
					t.Errorf("tile owner = %d, want Bank while auction debt is open", g.Tiles[1].Owner)
				}
				if err := g.SellToBank(1, 39); err != nil {
					t.Fatalf("SellToBank(debtor, 39) error = %v", err)
				}
				if g.Tiles[1].Owner != 1 {
					t.Errorf("tile owner after settlement = %d, want winner 1", g.Tiles[1].Owner)
				}
				if g.pendingAuctionWin != nil {
					t.Errorf("pendingAuctionWin = %+v, want nil after settlement", g.pendingAuctionWin)
				}
			} else {
				if !g.Players[1].Bankrupt || g.Debtor != -1 {
					t.Fatalf("bankrupt = %v debtor = %d, want automatic elimination",
						g.Players[1].Bankrupt, g.Debtor)
				}
				if g.Tiles[1].Owner != Bank {
					t.Errorf("tile owner = %d, want Bank on automatic bankruptcy", g.Tiles[1].Owner)
				}
				if g.pendingAuctionWin != nil {
					t.Errorf("pendingAuctionWin = %+v, want nil on bankruptcy", g.pendingAuctionWin)
				}
			}
		})
	}
}

func TestBidCompletingGroupUsesEffectivePrice(t *testing.T) {
	newCompletingAuction := func(t *testing.T) *Game {
		t.Helper()
		g, _ := newTestGame(t, 2)
		g.Tiles[3].Owner = 1 // tile 3 (brown) plus tile 1 completes the group
		g.offerPurchase(0, 1)
		if err := g.Decline(0); err != nil {
			t.Fatalf("Decline() error = %v", err)
		}
		return g
	}

	t.Run("AC1 completing bid below effective price is rejected", func(t *testing.T) {
		g := newCompletingAuction(t)
		g.Players[1].Cash = 77 // liquidation 77+42 = 119 < 120 = 100*120/100
		if err := g.Bid(1, 100); err == nil {
			t.Error("Bid(100) = nil, want insufficient_cash (120% price)")
		} else if re, ok := err.(*RuleError); !ok || re.Code != "insufficient_cash" {
			t.Errorf("Bid(100) error = %v (%T), want insufficient_cash", err, err)
		}
		if g.Auction.Bidder != Bank || g.Auction.Bid != 0 || len(g.Auction.History) != 0 {
			t.Errorf("auction = %+v, want no bid recorded", g.Auction)
		}
	})

	t.Run("AC2 completing bid at effective price is accepted", func(t *testing.T) {
		g := newCompletingAuction(t)
		g.Players[1].Cash = 78 // liquidation 78+42 = 120 == 100*120/100
		if err := g.Bid(1, 100); err != nil {
			t.Fatalf("Bid(100) error = %v, want nil", err)
		}
		if g.Auction.Bidder != 1 || g.Auction.Bid != 100 {
			t.Errorf("auction = %+v, want bidder 1 at 100", g.Auction)
		}
	})

	t.Run("AC3 non-completing bid only needs the raw bid", func(t *testing.T) {
		g, _ := newTestGame(t, 2)
		g.Players[1].Cash = 100 // no tiles, so tile 1 does not complete a group
		g.offerPurchase(0, 1)
		if err := g.Decline(0); err != nil {
			t.Fatalf("Decline() error = %v", err)
		}
		if err := g.Bid(1, 100); err != nil {
			t.Fatalf("Bid(100) at liquidation value error = %v", err)
		}
		if g.Auction.Bidder != 1 || g.Auction.Bid != 100 {
			t.Errorf("auction = %+v, want bidder 1 at 100", g.Auction)
		}

		g2, _ := newTestGame(t, 2)
		g2.Players[1].Cash = 99
		g2.offerPurchase(0, 1)
		if err := g2.Decline(0); err != nil {
			t.Fatalf("Decline() error = %v", err)
		}
		if err := g2.Bid(1, 100); err == nil {
			t.Error("Bid(100) with cash 99 = nil, want insufficient_cash")
		} else if re, ok := err.(*RuleError); !ok || re.Code != "insufficient_cash" {
			t.Errorf("Bid(100) error = %v (%T), want insufficient_cash", err, err)
		}
	})
}

func TestAuctionDebtHoldsWonTileUntilPaid(t *testing.T) {
	g, clock := newTestGame(t, 3)
	g.Players[2].Cash = 100
	g.Tiles[39].Owner = 2
	g.offerPurchase(0, 1)
	if err := g.Decline(0); err != nil {
		t.Fatalf("Decline() error = %v", err)
	}
	if err := g.Bid(2, 200); err != nil {
		t.Fatalf("Bid(2, 200) error = %v", err)
	}
	clock.Advance(16 * time.Second)
	if !g.Tick(clock.Now()) {
		t.Fatal("Tick() = false, want true (auction resolved)")
	}
	if g.Debtor != 2 {
		t.Fatalf("debtor = %d, want 2", g.Debtor)
	}

	// The won tile stays Bank-owned and cannot cover its own auction bill.
	if err := g.Mortgage(2, 1); err == nil {
		t.Error("Mortgage(2, 1) during debt = nil, want error")
	} else if re, ok := err.(*RuleError); !ok || re.Code != "not_owner" {
		t.Errorf("Mortgage(2, 1) error = %v (%T), want *RuleError with code not_owner", err, err)
	}
	if g.Tiles[1].Owner != Bank || g.Players[2].Cash != -100 || g.Debtor != 2 {
		t.Errorf("state changed by Mortgage(2, 1): owner = %d cash = %d debtor = %d",
			g.Tiles[1].Owner, g.Players[2].Cash, g.Debtor)
	}
	if err := g.SellToBank(2, 1); err == nil {
		t.Error("SellToBank(2, 1) during debt = nil, want error")
	} else if re, ok := err.(*RuleError); !ok || re.Code != "not_owner" {
		t.Errorf("SellToBank(2, 1) error = %v (%T), want *RuleError with code not_owner", err, err)
	}
	if g.Tiles[1].Owner != Bank || g.Players[2].Cash != -100 || g.Debtor != 2 {
		t.Errorf("state changed by SellToBank(2, 1): owner = %d cash = %d debtor = %d",
			g.Tiles[1].Owner, g.Players[2].Cash, g.Debtor)
	}
	if lastEvent(g, "auction_debt") == nil {
		t.Error("auction_debt event missing")
	}

	// Liquidating a different property clears the debt and releases the tile.
	if err := g.Mortgage(2, 39); err != nil {
		t.Fatalf("Mortgage(2, 39) error = %v", err)
	}
	if g.Tiles[1].Owner != 2 {
		t.Errorf("tile owner after settlement = %d, want winner 2", g.Tiles[1].Owner)
	}
	if g.pendingAuctionWin != nil {
		t.Errorf("pendingAuctionWin = %+v, want nil after settlement", g.pendingAuctionWin)
	}
	if g.Current != 1 {
		t.Errorf("current = %d, want 1 after debt resume", g.Current)
	}
	if lastEvent(g, "auction_transfer") == nil {
		t.Error("auction_transfer event missing")
	}
}

func TestAuctionGiveUpKeepsWonTileAtBank(t *testing.T) {
	g, clock := newTestGame(t, 3)
	g.Players[2].Cash = 100
	g.Tiles[39].Owner = 2
	g.offerPurchase(0, 1)
	if err := g.Decline(0); err != nil {
		t.Fatalf("Decline() error = %v", err)
	}
	if err := g.Bid(2, 200); err != nil {
		t.Fatalf("Bid(2, 200) error = %v", err)
	}
	clock.Advance(16 * time.Second)
	if !g.Tick(clock.Now()) {
		t.Fatal("Tick() = false, want true (auction resolved)")
	}
	if g.Debtor != 2 {
		t.Fatalf("debtor = %d, want 2", g.Debtor)
	}
	if err := g.GiveUp(2); err != nil {
		t.Fatalf("GiveUp(2) error = %v", err)
	}
	if !g.Players[2].Bankrupt {
		t.Error("player 2 not bankrupt after give-up")
	}
	if g.Tiles[1].Owner != Bank {
		t.Errorf("tile owner = %d, want Bank after give-up", g.Tiles[1].Owner)
	}
	if g.pendingAuctionWin != nil {
		t.Errorf("pendingAuctionWin = %+v, want nil after give-up", g.pendingAuctionWin)
	}
}

func TestBirthdayCardForeignDebtSequential(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Decks[board.DeckChest].Draw = []string{"chest-birthday"}
	g.Players[1].Cash = 5
	g.Players[2].Cash = 5
	g.Tiles[39].Owner = 1 // coverable
	g.Tiles[37].Owner = 2 // coverable
	g.Players[0].Position = 10
	setDice(g, 3, 4) // lands on chest tile 17
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if got := g.Players[0].Cash; got != 1520 {
		t.Errorf("drawer cash = %d, want 1520 (10 from each of two payers)", got)
	}
	if got := g.Players[1].Cash; got != -5 || g.Players[2].Cash != -5 {
		t.Errorf("payer cash = %d/%d, want -5/-5", g.Players[1].Cash, g.Players[2].Cash)
	}
	if g.Debtor != 1 || len(g.debtQueue) != 1 || g.debtQueue[0] != 2 {
		t.Fatalf("focus = %d queue = %v, want 1 then 2 (seat order)", g.Debtor, g.debtQueue)
	}
	if g.Current != 0 || g.TurnPhase != TurnAwaitingDebt {
		t.Fatalf("current = %d phase = %q, want 0/awaiting_debt", g.Current, g.TurnPhase)
	}
	if err := g.Roll(0); err == nil {
		t.Error("Roll(current) while foreign debt open = nil, want error")
	}
	if err := g.Mortgage(1, 39); err != nil {
		t.Fatalf("Mortgage(debtor 1) error = %v", err)
	}
	if g.Debtor != 2 || g.Current != 0 {
		t.Fatalf("after first clearing: debtor = %d current = %d, want 2/0", g.Debtor, g.Current)
	}
	if err := g.Mortgage(2, 37); err != nil {
		t.Fatalf("Mortgage(debtor 2) error = %v", err)
	}
	if g.Debtor != -1 || len(g.debtQueue) != 0 {
		t.Errorf("after last clearing: debtor = %d queue = %v, want -1/empty", g.Debtor, g.debtQueue)
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll (resumed)",
			g.Current, g.TurnPhase)
	}
	if g.Dice != [2]int{3, 4} {
		t.Errorf("dice = %v, want [3 4] (interrupted turn preserved)", g.Dice)
	}
}

func TestUtilityShareForeignDebt(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Current = 2 // street owner is not active
	g.Players[0].Cash = 5
	g.Tiles[11].Owner = 0 // rosa street -> electricity utility
	g.Tiles[39].Owner = 0 // coverable
	g.Tiles[12].Owner = 1
	g.applyUtilityShare(0, 11, 100) // 10 GE share to player 1
	if got := g.Players[0].Cash; got != -5 {
		t.Errorf("street owner cash = %d, want -5", got)
	}
	if got := g.Players[1].Cash; got != 1510 {
		t.Errorf("utility owner cash = %d, want 1510", got)
	}
	if g.Debtor != 0 {
		t.Errorf("debtor = %d, want 0", g.Debtor)
	}
	if g.TurnPhase == TurnAwaitingDebt {
		t.Error("settle changed the phase before the checkpoint")
	}
	g.debtCheckpoint()
	if g.TurnPhase != TurnAwaitingDebt || g.Current != 2 {
		t.Fatalf("phase = %q current = %d, want awaiting_debt/2", g.TurnPhase, g.Current)
	}
	if err := g.Roll(2); err == nil {
		t.Error("Roll(current) while foreign debt open = nil, want error")
	}
	if err := g.Mortgage(0, 39); err != nil {
		t.Fatalf("Mortgage(foreign debtor) error = %v", err)
	}
	if g.Debtor != -1 || g.Current != 0 {
		t.Errorf("after clearing: debtor = %d current = %d, want -1/0", g.Debtor, g.Current)
	}
}

func TestAutoBankruptOnUndercoverableDebt(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Players[0].Cash = 5 // no assets -> liquidation value 5
	received := g.settle(0, map[int]int{1: 100})
	if !g.Players[0].Bankrupt {
		t.Error("undercoverable debtor was not eliminated automatically")
	}
	if received[1] != 100 || g.Players[1].Cash != 1600 {
		t.Errorf("creditor received = %d cash = %d, want 100/1600", received[1], g.Players[1].Cash)
	}
	if g.Debtor != -1 || len(g.debtQueue) != 0 {
		t.Errorf("debtor = %d queue = %v, want cleared", g.Debtor, g.debtQueue)
	}
	if g.Phase != PhaseFinished || g.Winner != 1 {
		t.Errorf("phase = %q winner = %d, want finished/1", g.Phase, g.Winner)
	}
	if n := countEvents(g, "turn"); n != 0 {
		t.Errorf("turn events = %d, want 0 (no completeTurn from elimination)", n)
	}
}

func TestForeignDebtorGiveUp(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Players[1].Cash = 5
	g.Tiles[39].Owner = 1
	g.settle(1, map[int]int{0: 100})
	g.debtCheckpoint()
	if g.Debtor != 1 || g.Current != 0 {
		t.Fatalf("debtor = %d current = %d, want 1/0", g.Debtor, g.Current)
	}
	if err := g.Roll(0); err == nil {
		t.Error("Roll(current) while debt open = nil, want error")
	}
	if err := g.Build(0, 1); err == nil {
		t.Error("Build(current) while debt open = nil, want error")
	}
	if err := g.GiveUp(1); err != nil {
		t.Fatalf("GiveUp(foreign debtor) error = %v", err)
	}
	if !g.Players[1].Bankrupt {
		t.Error("debtor was not eliminated")
	}
	if g.Debtor != -1 {
		t.Errorf("debtor after GiveUp = %d, want -1", g.Debtor)
	}
	if g.Current != 2 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 2/awaiting_roll", g.Current, g.TurnPhase)
	}
}

func TestDebtConsumesExtraTurn(t *testing.T) {
	g, _ := newTestGame(t, 3)
	g.Decks[board.DeckChest].Draw = []string{"chest-hospital"} // pay 100
	g.Players[0].Cash = 5
	g.Tiles[39].Owner = 0 // coverable
	setDice(g, 1, 1)      // double, lands on chest tile 2
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.Debtor != 0 || g.TurnPhase != TurnAwaitingDebt {
		t.Fatalf("debtor = %d phase = %q, want 0/awaiting_debt", g.Debtor, g.TurnPhase)
	}
	if !g.extraTurn || g.Dice != [2]int{1, 1} {
		t.Fatalf("extraTurn = %v dice = %v, want true/[1 1]", g.extraTurn, g.Dice)
	}
	if err := g.Mortgage(0, 39); err != nil {
		t.Fatalf("Mortgage() error = %v", err)
	}
	if g.extraTurn {
		t.Error("extra turn survived a settled debt")
	}
	if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
		t.Errorf("current = %d phase = %q, want 1/awaiting_roll (no reroll)", g.Current, g.TurnPhase)
	}
}

func TestDebtFocusClearedOnSeatRemoval(t *testing.T) {
	t.Run("focus debtor leaves", func(t *testing.T) {
		g, _ := newTestGame(t, 3)
		g.Players[1].Cash = 5
		g.Tiles[39].Owner = 1
		g.settle(1, map[int]int{0: 100})
		g.debtCheckpoint()
		if err := g.Leave(1); err != nil {
			t.Fatalf("Leave(focus debtor) error = %v", err)
		}
		if g.Debtor != -1 || len(g.debtQueue) != 0 {
			t.Errorf("debtor = %d queue = %v, want cleared", g.Debtor, g.debtQueue)
		}
		if g.Current != 2 || g.TurnPhase != TurnAwaitingRoll {
			t.Errorf("current = %d phase = %q, want 2/awaiting_roll", g.Current, g.TurnPhase)
		}
		setDice(g, 1, 2)
		if err := g.Roll(2); err != nil {
			t.Errorf("Roll(current) after resume error = %v", err)
		}
	})
	t.Run("queued debtor leaves", func(t *testing.T) {
		g, _ := newTestGame(t, 4)
		g.Players[1].Cash = 5
		g.Players[2].Cash = 5
		g.Tiles[39].Owner = 1
		g.Tiles[37].Owner = 2
		g.settle(1, map[int]int{0: 50})
		g.settle(2, map[int]int{0: 50})
		g.debtCheckpoint()
		if err := g.Leave(2); err != nil {
			t.Fatalf("Leave(queued debtor) error = %v", err)
		}
		if g.Debtor != 1 {
			t.Errorf("debtor = %d, want 1", g.Debtor)
		}
		for _, q := range g.debtQueue {
			if q == 2 {
				t.Error("removed seat still in debt queue")
			}
		}
		if g.TurnPhase != TurnAwaitingDebt {
			t.Errorf("phase = %q, want awaiting_debt while focus remains", g.TurnPhase)
		}
		if err := g.Mortgage(1, 39); err != nil {
			t.Fatalf("Mortgage(focus debtor) error = %v", err)
		}
		if g.Debtor != -1 || g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
			t.Errorf("debtor = %d current = %d phase = %q, want -1/1/awaiting_roll",
				g.Debtor, g.Current, g.TurnPhase)
		}
	})
	t.Run("current leaves without debt", func(t *testing.T) {
		g, _ := newTestGame(t, 3)
		if err := g.Leave(0); err != nil {
			t.Fatalf("Leave(current) error = %v", err)
		}
		if g.Current != 1 || g.TurnPhase != TurnAwaitingRoll || g.Debtor != -1 {
			t.Errorf("current = %d phase = %q debtor = %d, want 1/awaiting_roll/-1",
				g.Current, g.TurnPhase, g.Debtor)
		}
	})
	t.Run("current leaves while another seat owes", func(t *testing.T) {
		g, _ := newTestGame(t, 3)
		g.Players[1].Cash = 5
		g.Tiles[39].Owner = 1
		g.settle(1, map[int]int{0: 100})
		g.debtCheckpoint()
		if err := g.Leave(0); err != nil {
			t.Fatalf("Leave(current) error = %v", err)
		}
		if g.Current != 0 || g.Debtor != 1 || g.TurnPhase != TurnAwaitingDebt {
			t.Fatalf("current = %d debtor = %d phase = %q, want 0/1/awaiting_debt",
				g.Current, g.Debtor, g.TurnPhase)
		}
		if g.Pending != nil || !g.turnOver {
			t.Errorf("pending = %+v turnOver = %v, want nil/true", g.Pending, g.turnOver)
		}
		if n := countEvents(g, "turn"); n != 0 {
			t.Errorf("turn events = %d, want 0 (no completeTurn with open debt)", n)
		}
		if err := g.Mortgage(1, 39); err != nil {
			t.Fatalf("Mortgage(debtor) error = %v", err)
		}
		if g.Debtor != -1 || g.Current != 1 || g.TurnPhase != TurnAwaitingRoll {
			t.Errorf("debtor = %d current = %d phase = %q, want -1/1/awaiting_roll",
				g.Debtor, g.Current, g.TurnPhase)
		}
		if n := countEvents(g, "turn"); n != 1 {
			t.Errorf("turn events = %d, want exactly 1 resume", n)
		}
	})
}

func TestAutopilotGuardDuringDebt(t *testing.T) {
	g, clock := newTestGame(t, 3)
	enableAutopilot(t, g, 1, AutopilotSettings{BuyAlways: true})
	g.Auction = &Auction{
		Tile: 1, Bid: 20, Bidder: 0, MinBid: 20,
		EndsAt: clock.Now().Add(-time.Second), // already expired
	}
	g.Players[1].Cash = 5
	g.Tiles[39].Owner = 1
	g.settle(1, map[int]int{0: 100})
	g.debtCheckpoint() // the single autopilot stop for debt

	off := lastEvent(g, "autopilot_off")
	if off == nil || off.Player != 1 || off.Reason != AutopilotStopDebt {
		t.Fatalf("autopilot_off = %+v, want player 1 with reason debt", off)
	}
	before := countEvents(g, "autopilot_off")
	clock.Advance(16 * time.Second)
	if g.Tick(clock.Now()) {
		t.Error("Tick() during debt = true, want false")
	}
	if g.Auction == nil {
		t.Error("expired auction was resolved during debt")
	}
	if n := countEvents(g, "autopilot_off"); n != before {
		t.Errorf("autopilot_off events = %d, want %d (no second stop)", n, before)
	}
	if g.Players[1].Autopilot.Enabled {
		t.Error("debtor autopilot still enabled")
	}
}

func TestFreshTradeParticipantWindow(t *testing.T) {
	// Pre-roll, current excluded from the transfers: blocked.
	{
		g, _ := newTestGame(t, 3)
		_, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{tradeCash(1, 2, 10)}})
		assertRuleCode(t, err, "not_your_turn")
	}
	// Pre-roll, non-current proposer including the current player: allowed.
	{
		g, _ := newTestGame(t, 3)
		id, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{tradeCash(1, 0, 10)}})
		if err != nil {
			t.Fatalf("ProposeTrade() by non-current incl. current error = %v", err)
		}
		offer := g.openTradeByID(id)
		if offer == nil || !slices.Equal(offer.Participants, []int{0, 1}) || !slices.Equal(offer.Accepted, []int{1}) {
			t.Errorf("offer = %+v, want participants [0 1] accepted [1]", offer)
		}
	}
	// Pre-roll, current proposer: allowed.
	{
		g, _ := newTestGame(t, 3)
		if _, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}}); err != nil {
			t.Fatalf("ProposeTrade() by current pre-roll error = %v", err)
		}
	}
	// Fresh jail window, non-current proposer including the current player: allowed.
	{
		g, _ := newTestGame(t, 3)
		g.Players[0].InJail = true
		g.Players[0].Position = 10
		g.TurnPhase = TurnAwaitingJail
		g.rolledThisTurn = false
		if _, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{tradeCash(1, 0, 10)}}); err != nil {
			t.Fatalf("ProposeTrade() in fresh jail by non-current error = %v", err)
		}
	}
	// Post-roll, non-current proposer including the current player: blocked.
	{
		g, _ := newTestGame(t, 3)
		g.rolledThisTurn = true
		_, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{tradeCash(1, 0, 10)}})
		assertRuleCode(t, err, "wrong_phase")
	}
	// Post-roll, current excluded: wrong_phase. Deliberate precedence pin:
	// the fresh branch mirrors the counter branch (phase before turn), so a
	// request failing both conditions reports wrong_phase, not not_your_turn.
	{
		g, _ := newTestGame(t, 3)
		g.rolledThisTurn = true
		_, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{tradeCash(1, 2, 10)}})
		assertRuleCode(t, err, "wrong_phase")
	}
	// Duplicate pending across actors: a non-current-created offer blocks a
	// second offer for the same participant set by the current player.
	{
		g, _ := newTestGame(t, 3)
		if _, err := g.ProposeTrade(1, TradeInput{Transfers: []TradeTransfer{tradeCash(1, 0, 10)}}); err != nil {
			t.Fatalf("first ProposeTrade() error = %v", err)
		}
		_, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
		assertRuleCode(t, err, "trade_pending")
	}
}

func TestPostDoubleBlocksTradeBuildUnmortgage(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[3].Owner = 0
	g.Tiles[6].Owner = 0
	g.Tiles[6].Mortgaged = true
	g.Tiles[8].Owner = 0
	g.Players[0].Position = 1
	setDice(g, 1, 1) // 1 -> 3, the player's own tile: a double with no decision
	if err := g.Roll(0); err != nil {
		t.Fatalf("Roll() error = %v", err)
	}
	if g.Current != 0 || g.TurnPhase != TurnAwaitingRoll || !g.rolledThisTurn {
		t.Fatalf("after a double: current = %d phase = %q rolled = %v, want re-roll window", g.Current, g.TurnPhase, g.rolledThisTurn)
	}
	_, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
	assertRuleCode(t, err, "wrong_phase")                // AC2
	assertRuleCode(t, g.Build(0, 1), "wrong_phase")      // AC4
	assertRuleCode(t, g.Unmortgage(0, 6), "wrong_phase") // AC4
	// Money-window actions are unchanged (D5): mortgaging still works.
	if err := g.Mortgage(0, 8); err != nil {
		t.Fatalf("Mortgage() after a double error = %v, want nil (money window)", err)
	}
}

func TestBuildUnmortgageTurnWindows(t *testing.T) {
	g, _ := newTestGame(t, 2)
	g.Tiles[1].Owner = 0
	g.Tiles[3].Owner = 0
	g.Tiles[6].Owner = 0
	g.Tiles[6].Mortgaged = true
	// Non-current building is already blocked (AC3).
	assertRuleCode(t, g.Build(1, 1), "not_your_turn")
	// Current pre-roll building and unmortgaging still work (AC5).
	if err := g.Build(0, 1); err != nil {
		t.Fatalf("Build() pre-roll error = %v", err)
	}
	// In the workshop before the jail roll (attempts 0, not yet rolled) the
	// estate window is open as well (AC6a).
	g.Players[0].InJail = true
	g.Players[0].Position = 10
	g.TurnPhase = TurnAwaitingJail
	if err := g.Build(0, 3); err != nil {
		t.Fatalf("Build() in jail pre-roll error = %v", err)
	}
	if err := g.Unmortgage(0, 6); err != nil {
		t.Fatalf("Unmortgage() in jail pre-roll error = %v", err)
	}
}

func TestTradeAcceptCounterMatrix(t *testing.T) {
	newOffer := func(t *testing.T, n int) (*Game, string) {
		t.Helper()
		g, _ := newTestGame(t, n)
		id, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
		if err != nil {
			t.Fatalf("ProposeTrade() error = %v", err)
		}
		return g, id
	}

	// (a) Actor B accepts while current A is a participant pre-roll.
	g, id := newOffer(t, 2)
	if err := g.RespondTrade(1, id, true); err != nil {
		t.Fatalf("RespondTrade(accept) error = %v", err)
	}
	if g.Players[0].Cash != 1490 || g.Players[1].Cash != 1510 {
		t.Errorf("cash = %d/%d after accept, want 1490/1510", g.Players[0].Cash, g.Players[1].Cash)
	}

	// (b) Current C is not a participant: accept is blocked.
	g, id = newOffer(t, 3)
	g.Current = 2
	assertRuleCode(t, g.RespondTrade(1, id, true), "not_your_turn")

	// (c) Current participant but already rolled: accept is blocked. In live
	// play this is usually masked by lapseTrades on roll; set up directly.
	g, id = newOffer(t, 2)
	g.rolledThisTurn = true
	assertRuleCode(t, g.RespondTrade(1, id, true), "wrong_phase")

	// Counter (b): B is current pre-roll and counters an A-B offer with a new
	// B-C set (drops A, adds C) — allowed (D10).
	g, id = newOffer(t, 3)
	g.Current = 1
	counterID, err := g.ProposeTrade(1, TradeInput{
		Transfers: []TradeTransfer{tradeCash(1, 2, 10), tradeCash(2, 1, 5)},
		CounterTo: id,
	})
	if err != nil {
		t.Fatalf("counter dropping A on B's pre-roll turn error = %v", err)
	}
	if offer := g.openTradeByID(counterID); offer == nil || !slices.Equal(offer.Participants, []int{1, 2}) {
		t.Errorf("counter = %+v, want participants [1 2]", offer)
	}

	// Counter (c): B counters on A's pre-roll turn with a new set excluding A.
	g, id = newOffer(t, 3)
	_, err = g.ProposeTrade(1, TradeInput{
		Transfers: []TradeTransfer{tradeCash(1, 2, 10), tradeCash(2, 1, 5)},
		CounterTo: id,
	})
	assertRuleCode(t, err, "not_your_turn")

	// Counter (d): already rolled.
	g, id = newOffer(t, 2)
	g.rolledThisTurn = true
	_, err = g.ProposeTrade(1, TradeInput{
		Transfers: []TradeTransfer{tradeCash(1, 0, 5), tradeCash(0, 1, 5)},
		CounterTo: id,
	})
	assertRuleCode(t, err, "wrong_phase")

	// Counter (e): in fresh awaiting_jail, a counter whose NEW set contains
	// the jailed current player succeeds (AC6a).
	g, id = newOffer(t, 2)
	g.Players[0].InJail = true
	g.Players[0].Position = 10
	g.TurnPhase = TurnAwaitingJail
	g.rolledThisTurn = false
	counterID, err = g.ProposeTrade(1, TradeInput{
		Transfers: []TradeTransfer{tradeCash(1, 0, 5), tradeCash(0, 1, 5)},
		CounterTo: id,
	})
	if err != nil {
		t.Fatalf("counter in fresh awaiting_jail error = %v", err)
	}
	if offer := g.openTradeByID(counterID); offer == nil || !slices.Equal(offer.Participants, []int{0, 1}) {
		t.Errorf("jail counter = %+v, want participants [0 1]", offer)
	}

	// Reject/withdraw always work, even rolled or with a non-participant current.
	g, id = newOffer(t, 2)
	g.rolledThisTurn = true
	if err := g.RespondTrade(1, id, false); err != nil {
		t.Fatalf("decline while rolled error = %v", err)
	}
	g, id = newOffer(t, 3)
	g.Current = 2
	if err := g.RespondTrade(0, id, false); err != nil {
		t.Fatalf("withdraw with non-participant current error = %v", err)
	}
}

func TestJailThirdFailureChoicePause(t *testing.T) {
	newPaused := func(t *testing.T, cash int) *Game {
		t.Helper()
		g, _ := newTestGame(t, 2)
		g.Players[0].InJail = true
		g.Players[0].Position = 10
		g.Players[0].JailAttempts = 2
		g.Players[0].JailCards = []string{"chance-jail-free"}
		g.Players[0].Cash = cash
		g.Tiles[13].Owner = 0
		g.TurnPhase = TurnAwaitingJail
		setDice(g, 1, 2)
		if err := g.JailOption(0, JailOptionRoll); err != nil {
			t.Fatalf("JailOption(roll) error = %v", err)
		}
		// The turn pauses before any charge (AC9).
		if g.Players[0].Cash != cash {
			t.Fatalf("cash = %d at the pause, want unchanged %d", g.Players[0].Cash, cash)
		}
		if !g.Players[0].InJail || g.Players[0].JailAttempts != 3 || len(g.Players[0].JailCards) != 1 {
			t.Fatalf("pause state = %+v, want in jail with 3 attempts and the card held", g.Players[0])
		}
		if g.Current != 0 || g.TurnPhase != TurnAwaitingJail {
			t.Fatalf("current/phase at the pause = %d/%q, want 0/awaiting_jail", g.Current, g.TurnPhase)
		}
		if !g.State().HasRolled {
			t.Fatal("snapshot HasRolled = false at the pause, want true")
		}
		return g
	}

	t.Run("card moves by the third roll", func(t *testing.T) {
		g := newPaused(t, 1500)
		if err := g.JailOption(0, JailOptionCard); err != nil {
			t.Fatalf("JailOption(card) at the pause error = %v", err)
		}
		if g.Players[0].Cash != 1500 {
			t.Errorf("cash = %d after post-failure card, want 1500", g.Players[0].Cash)
		}
		if len(g.Players[0].JailCards) != 0 || g.Players[0].InJail || g.Players[0].JailAttempts != 0 {
			t.Errorf("player = %+v after card, want card consumed and out of jail", g.Players[0])
		}
		if g.Players[0].Position != 13 {
			t.Errorf("position = %d, want 13 (10 + third roll 3)", g.Players[0].Position)
		}
		if g.Dice != [2]int{1, 2} {
			t.Errorf("dice = %v, want stored third roll [1 2] (no fresh roll)", g.Dice)
		}
		if g.Current != 1 {
			t.Errorf("current = %d, want 1 (no extra turn)", g.Current)
		}
	})

	t.Run("pay moves by the third roll and keeps the card", func(t *testing.T) {
		g := newPaused(t, 1500)
		if err := g.JailOption(0, JailOptionPay); err != nil {
			t.Fatalf("JailOption(pay) at the pause error = %v", err)
		}
		if g.Players[0].Cash != 1450 {
			t.Errorf("cash = %d after post-failure pay, want 1450", g.Players[0].Cash)
		}
		if len(g.Players[0].JailCards) != 1 {
			t.Errorf("jail cards = %d, want 1 (card kept)", len(g.Players[0].JailCards))
		}
		if g.Players[0].Position != 13 {
			t.Errorf("position = %d, want 13", g.Players[0].Position)
		}
		if g.Current != 1 {
			t.Errorf("current = %d, want 1", g.Current)
		}
	})

	t.Run("pay without cover goes into debt without moving", func(t *testing.T) {
		g := newPaused(t, 30)
		if err := g.JailOption(0, JailOptionPay); err != nil {
			t.Fatalf("JailOption(pay) at the pause error = %v", err)
		}
		if g.Players[0].Cash != -20 {
			t.Errorf("cash = %d, want -20 (forced-pay semantics)", g.Players[0].Cash)
		}
		if g.Players[0].Position != 10 {
			t.Errorf("position = %d, want 10 (no move into debt)", g.Players[0].Position)
		}
		if g.TurnPhase != TurnAwaitingDebt {
			t.Errorf("phase = %q, want awaiting_debt", g.TurnPhase)
		}
	})

	t.Run("EndTurn cannot defer the pause", func(t *testing.T) {
		g := newPaused(t, 1500)
		dice := g.Dice
		assertRuleCode(t, g.EndTurn(0), "wrong_phase")
		if g.Current != 0 || g.Players[0].JailAttempts != 3 || g.Dice != dice {
			t.Errorf("EndTurn at the pause changed state: current = %d attempts = %d dice = %v, want 0/3/%v", g.Current, g.Players[0].JailAttempts, g.Dice, dice)
		}
		if g.TurnPhase != TurnAwaitingJail {
			t.Errorf("phase = %q after rejected EndTurn, want awaiting_jail", g.TurnPhase)
		}
	})

	t.Run("pause does not reopen trade or building", func(t *testing.T) {
		g, _ := newTestGame(t, 2)
		g.Players[0].InJail = true
		g.Players[0].Position = 10
		g.Players[0].JailAttempts = 2
		g.Players[0].JailCards = []string{"chance-jail-free"}
		g.Tiles[1].Owner = 0
		g.Tiles[3].Owner = 0
		g.Tiles[6].Owner = 0
		g.Tiles[6].Mortgaged = true
		g.Tiles[8].Owner = 0
		g.Tiles[13].Owner = 0
		g.TurnPhase = TurnAwaitingJail
		setDice(g, 1, 2)
		if err := g.JailOption(0, JailOptionRoll); err != nil {
			t.Fatalf("JailOption(roll) error = %v", err)
		}
		assertRuleCode(t, g.JailOption(0, JailOptionRoll), "wrong_phase")
		assertRuleCode(t, g.Build(0, 1), "wrong_phase")
		assertRuleCode(t, g.Unmortgage(0, 6), "wrong_phase")
		_, err := g.ProposeTrade(0, TradeInput{Transfers: []TradeTransfer{tradeCash(0, 1, 10)}})
		assertRuleCode(t, err, "wrong_phase")
		if g.Players[0].JailAttempts != 3 || g.Current != 0 || !g.Players[0].InJail {
			t.Errorf("state changed by rejected intents: %+v current = %d", g.Players[0], g.Current)
		}
		// The money window stays open at the pause (Q2).
		if err := g.Mortgage(0, 8); err != nil {
			t.Fatalf("Mortgage() at the pause error = %v, want nil", err)
		}
	})

	t.Run("card before the third roll keeps pre-roll semantics", func(t *testing.T) {
		g, _ := newTestGame(t, 2)
		g.Players[0].InJail = true
		g.Players[0].Position = 10
		g.Players[0].JailAttempts = 2
		g.Players[0].JailCards = []string{"chance-jail-free"}
		g.Tiles[15].Owner = 0
		g.TurnPhase = TurnAwaitingJail
		setDice(g, 2, 3)
		if err := g.JailOption(0, JailOptionCard); err != nil {
			t.Fatalf("JailOption(card) before roll 3 error = %v", err)
		}
		if g.Players[0].Position != 15 {
			t.Errorf("position = %d, want 15 (fresh roll 2+3 after pre-roll card)", g.Players[0].Position)
		}
		if len(g.Players[0].JailCards) != 0 || g.Players[0].InJail {
			t.Errorf("player = %+v, want card consumed and out of jail", g.Players[0])
		}
	})
}
