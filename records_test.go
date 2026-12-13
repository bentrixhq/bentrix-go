package bentrix

import "testing"

// The workbench's records, read as a Go user reads them: typed fields, a pointer where the engine may answer none, an
// enumerated word as a string type with a constant, a key this SDK does not know ignored, a candle from a row of bars_get.
//
// Mutations, each red: decodeOne's json tag for price_open renamed; a candle row's volume read from index 4; the Side
// constant for "sell" spelled "buy".

func TestARecordIsReadFromTheEnginesAnswer(t *testing.T) {
	p, err := decodeOne[BenchPosition](map[string]any{"ticket": 7.0, "symbol": "XAUUSD", "side": "buy", "volume": 0.5, "price_open": 2000.5, "sl": 1990.0, "tag": "t", "group": 3.0, "a_key_from_the_future": true})
	if err != nil {
		t.Fatal(err)
	}
	if p.Ticket != 7 || p.Symbol != "XAUUSD" || p.Side != SideBuy || p.Volume != 0.5 || p.PriceOpen != 2000.5 || p.SL != 1990 {
		t.Fatalf("a position's typed fields: %+v", p)
	}
	if p.Tag == nil || *p.Tag != "t" || p.Group == nil || *p.Group != 3 || p.Trail != nil || p.Best != nil {
		t.Fatalf("a field the engine answered is read, one it did not is nil: %+v", p)
	}
}

func TestAnEnumeratedWordIsAStringTypeWithAConstantPerWord(t *testing.T) {
	d, err := decodeOne[BenchDeal](map[string]any{"side": "sell", "entry": "out_by", "reason": "stop_out"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Side != SideSell || d.Entry != DealEntryOutBy || d.Reason == nil || *d.Reason != DealReasonStopOut {
		t.Fatalf("enumerated words: %+v", d)
	}
	future, _ := decodeOne[BenchDeal](map[string]any{"side": "sideways", "entry": "in"})
	if future.Side != "sideways" || future.Entry != DealEntryIn || future.Reason != nil {
		t.Fatalf("a word a later Bentrix adds is another string, never an error: %+v", future)
	}
}

func TestACandleIsReadFromARowOfBarsGet(t *testing.T) {
	got := candlesOfRows([]any{[]any{1700000000000.0, 1.5, 2.5, 1.0, 2.0, 40.0}})
	if len(got) != 1 || got[0].Time != 1700000000000 || got[0].Open != 1.5 || got[0].High != 2.5 || got[0].Low != 1.0 || got[0].Close != 2.0 || got[0].Volume != 40 {
		t.Fatalf("a candle from a row: %+v", got)
	}
	if none, _ := decodeAll[BenchOrder](nil); len(none) != 0 {
		t.Fatalf("no list is an empty one: %+v", none)
	}
}

func TestAPositionOrAnOrderStandsInForItsTicket(t *testing.T) {
	for _, in := range []any{BenchPosition{Ticket: 9}, &BenchPosition{Ticket: 9}, BenchOrder{Ticket: 9}, &BenchOrder{Ticket: 9}} {
		if got, err := ticketOf(in); err != nil || got != int64(9) {
			t.Fatalf("%T: %v %v", in, got, err)
		}
	}
}
