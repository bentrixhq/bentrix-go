//go:build engine

// The Go Bench's walk against a running Bentrix (bentrix --serve over a practice tape): the common tasks - a refusal
// read as an answer, a step, a buy with a stop and a target, a modify, a part closed, CloseAll, the account and the
// deals - through bench.go, the layer generated from the Bench table. What it saw is printed as JSON for
// sdk/python/tests/test_bench.py, which holds it to the engine's own walk over the same tape.
//
//	LOCALAPPDATA=<the serve's> go run -tags engine ./mcpbench                  (a running Bentrix)
//	BENTRIX_PRACTICE=<a practice folder> go run -tags engine ./mcpbench        (the engine in this process: its ws and store)
//
// Built only with the tag `engine` (it links libbentrix): a plain `go build ./...` leaves this program out.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/bentrixhq/bentrix-go"
	"github.com/bentrixhq/bentrix-go/engine"
)

func check(held bool, what string) {
	if !held {
		fmt.Fprintln(os.Stderr, "FAILED:", what)
		os.Exit(1)
	}
}

func must[T any](v T, err error) T {
	check(err == nil, fmt.Sprint(err))
	return v
}

func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func num(v any) float64 { f, _ := v.(float64); return f }

func main() {
	ctx := context.Background()
	// One walk, either door: the engine in this process over a practice folder, or the running Bentrix.
	var door bentrix.Door
	var app *bentrix.Bentrix // the running Bentrix's generated capabilities; nil on the engine's door
	if p := os.Getenv("BENTRIX_PRACTICE"); p != "" {
		local := must(engine.Open(filepath.Join(p, "ws"), filepath.Join(p, "store")))
		defer local.Close()
		door = local.Door()
	} else {
		app = must(bentrix.Connect(ctx, &bentrix.ConnectOptions{Name: "go-bench"}))
		door = app.Client
	}
	bench := must(bentrix.OpenBench(ctx, door, nil))
	markets := must(bench.Markets(ctx))
	check(len(markets) == 1 && markets[0] == "XAUUSD", fmt.Sprint("the markets: ", markets))
	refused := must(bench.Buy(ctx, 0.001, nil))
	check(!refused.OK() && refused.Kind == "volume_out_of_range", fmt.Sprint("the refusal: ", refused.Raw))
	check(refused.Reason != "" && strings.Contains(refused.Remedy, "volume_min") && strings.HasSuffix(refused.Docs, "go/concept.volume/"), fmt.Sprint("the refusal's words: ", refused.Raw))
	first := must(bench.Step(ctx, &bentrix.StepOptions{Interval: "H1"}))
	check(first != nil && first.Time > 0 && first.Close > 0, fmt.Sprint("the first step: ", first))
	group := must(bench.Group(ctx, "walk"))
	check(group == 1, fmt.Sprint("a group's number: ", group))
	closed := must(bench.Bars(ctx, &bentrix.BarsOptions{Interval: "H1", Limit: bentrix.Ptr(int64(5))}))
	check(len(closed) == 1 && closed[0].Time == first.Time, fmt.Sprint("the closed candles: ", closed))
	q := must(bench.Quote(ctx, nil))
	check(q != nil && q.Ask > q.Bid, fmt.Sprint("the quote: ", q))
	sl, tp := math.RoundToEven(q.Ask-30.0), math.RoundToEven(q.Ask+30.0)
	check(must(bench.Buy(ctx, 0.1, &bentrix.BuyOptions{SL: bentrix.Ptr(sl), TP: bentrix.Ptr(tp)})).OK(), "the buy")
	must(bench.Step(ctx, &bentrix.StepOptions{Interval: "H1"}))
	positions := must(bench.Positions(ctx))
	check(len(positions) == 1, fmt.Sprint("the positions: ", positions))
	p := positions[0]
	check(p.Side == bentrix.SideBuy && p.Volume == 0.1 && p.SL == sl && p.TP == tp, fmt.Sprint("the position: ", p))
	check(must(bench.Modify(ctx, p, &bentrix.ModifyOptions{SL: bentrix.Ptr(sl + 5.0)})).OK(), "the modify")
	moved := must(bench.Positions(ctx))[0]
	check(moved.SL == sl+5.0 && moved.TP == tp, fmt.Sprint("only what was named changes: ", moved))
	check(must(bench.Close(ctx, moved, &bentrix.CloseOptions{Lots: bentrix.Ptr(0.04)})).OK(), "the part closed")
	must(bench.Step(ctx, &bentrix.StepOptions{Interval: "H1"}))
	rest := must(bench.Positions(ctx))[0]
	check(rest.Volume == 0.06, fmt.Sprint("the rest: ", rest))
	check(must(bench.CloseAll(ctx, nil)).OK(), "CloseAll")
	must(bench.Step(ctx, &bentrix.StepOptions{Interval: "H1"}))
	check(len(must(bench.Positions(ctx))) == 0, "a position stayed")
	// A resting order, read typed, then cancelled: the book is empty again.
	check(must(bench.Pending(ctx, "buy_limit", math.RoundToEven(q.Bid-20), 0.1, nil)).OK(), "the pending order")
	resting := must(bench.Orders(ctx))
	check(len(resting) == 1 && resting[0].Kind == bentrix.OrderKindBuyLimit && resting[0].Volume == 0.1 && resting[0].Price == math.RoundToEven(q.Bid-20) && resting[0].Ticket > 0, fmt.Sprint("the resting order: ", resting))
	check(must(bench.Cancel(ctx, resting[0])).OK() && len(must(bench.Orders(ctx))) == 0, "the order cancelled")
	nothing := must(bench.CloseAll(ctx, nil))
	check(nothing.OK() && num(nothing.Raw["closed"]) == 0 && nothing.Raw["closed"] != nil, fmt.Sprint("CloseAll with nothing open: ", nothing.Raw))
	account := must(bench.Account(ctx))
	check(account.Equity == account.Balance && account.Balance != 10000.0, fmt.Sprint("the account: ", account))
	deals := must(bench.Deals(ctx))
	// Every record kind read typed: no field the walk's own state fills is missing (an absent number reads 0, so each is a positive one).
	check(account.Balance > 0 && account.Equity > 0 && account.FreeMargin > 0 && account.Currency != "" && account.Bench != "", fmt.Sprint("the account's fields: ", account))
	check(len(deals) > 0, "the deals")
	for _, d := range deals {
		check(d.Ticket > 0 && d.Price > 0 && d.Volume > 0 && d.TimeMs > 0 && d.Symbol == "XAUUSD" && d.Side != "" && d.Entry != "", fmt.Sprint("the deal's fields: ", d))
	}
	log := must(bench.Events(ctx))
	check(len(log) > 0 && log[0].Type != "" && log[0].TimeMs > 0, fmt.Sprint("the events' fields: ", log))
	check(p.Ticket > 0 && p.PriceOpen > 0 && p.PriceCurrent > 0 && p.OpenedMs > 0 && p.Symbol == "XAUUSD", fmt.Sprint("the position's fields: ", p))
	check(q.Bid > 0 && q.Ask > 0 && q.Digits > 0 && q.AtMs != nil && *q.AtMs > 0 && first.Open > 0 && first.High > 0 && first.Low > 0, fmt.Sprint("the quote's and the candle's fields: ", q, first))
	ins, outs := 0, 0
	seenDeals := [][]any{}
	for _, d := range deals {
		switch d.Entry {
		case bentrix.DealEntryIn:
			ins++
		case bentrix.DealEntryOut:
			outs++
		}
		seenDeals = append(seenDeals, []any{string(d.Entry), string(d.Side), d.Volume})
	}
	check(ins == 1 && outs == 2, fmt.Sprint("the deals: ", deals))
	kept := must(bench.Keep(ctx, "kept"))
	check(len(must(kept.Positions(ctx))) == 0, "the kept workbench reads")
	// Past the days' end, advance stands at their last moment, by either door.
	end := must(bench.Advance(ctx, int64(4102444800000)))
	check(end > 0 && end < 4102444800000, fmt.Sprint("the days' end: ", end))
	if app != nil {
		// A workbench resource by its address: the same book as by its three parts.
		p := strings.Split(strings.TrimPrefix(bench.URI, "bentrix://"), "/")
		byParts := must(json.Marshal(must(app.Trade.Book(ctx, bentrix.TradeBookArgs{Home: p[0], Owner: p[1], Bench: p[3]}))))
		byAddress := must(json.Marshal(must(app.Trade.Book(ctx, bentrix.TradeBookArgs{Bench: bench.URI}))))
		check(string(byAddress) == string(byParts), fmt.Sprint("the book by its address: ", string(byAddress)))
	}
	seen := map[string]any{
		"refused": []any{refused.Outcome, refused.Kind, refused.Reason},
		"first":   map[string]any{"time": first.Time, "open": first.Open, "high": first.High, "low": first.Low, "close": first.Close, "volume": first.Volume},
		"group":   group,
		"bars":    []any{closed[0].Time},
		"deals":   seenDeals,
		"balance": account.Balance,
		"end":     end,
	}
	out, _ := json.Marshal(seen)
	fmt.Println(string(out))
	fmt.Println("PASS")
}
