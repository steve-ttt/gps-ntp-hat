package main

import (
	"testing"
	"time"

	"gps-time-sw/internal/oled"
)

func TestRenderLayout(t *testing.T) {
	var f oled.FB
	render(&f, time.Date(2026, 11, 25, 3, 4, 5, 0, time.UTC), "", "S1 PPS -34ns")

	var want oled.FB
	want.Text(17, 0, "03:04:05", 2)
	want.Text(0, 16, "2026-11-25 UTC", 1)
	want.Text(0, 24, "S1 PPS -34ns", 1)
	if f != want {
		t.Fatal("frame differs from expected layout")
	}
	// Clock (scale 2, 14 px tall) must not spill into the date row.
	for x := 0; x < oled.Width; x++ {
		if f.Get(x, 14) || f.Get(x, 15) {
			t.Fatalf("clock overlaps row 14/15 at x=%d", x)
		}
	}
}

func TestRenderAntenna(t *testing.T) {
	var f oled.FB
	render(&f, time.Date(2026, 11, 25, 3, 4, 5, 0, time.UTC), "ANT SHORT", "S1 PPS -34ns")

	var want oled.FB
	want.Text(17, 0, "03:04:05", 2)
	want.Text(0, 16, "2026-11-25 ANT SHORT", 1)
	want.Text(0, 24, "S1 PPS -34ns", 1)
	if f != want {
		t.Fatal("frame differs from expected layout")
	}
	if w := oled.TextWidth("2026-11-25 ANT SHORT", 1); w > oled.Width {
		t.Fatalf("date line %d px wide", w)
	}
}
