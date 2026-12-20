package utils

import "testing"

func TestFillCarryForwardUsesTheLatestEarlierMonth(t *testing.T) {
	got := FillCarryForward(map[string]float64{"2026-01": 100, "2026-06": 900}, "2026-03")
	if got["2026-03"] != 100 {
		t.Fatalf("2026-03 = %v, want 100 (January's balance)", got["2026-03"])
	}
	got = FillCarryForward(map[string]float64{"2026-06": 900}, "2026-03")
	if _, ok := got["2026-03"]; ok {
		t.Fatal("a later month's balance was carried back")
	}
	got = FillCarryForward(map[string]float64{"2026-01": 100, "2026-06": 900}, "2026-08")
	if got["2026-08"] != 900 {
		t.Fatalf("2026-08 = %v, want 900", got["2026-08"])
	}
}
