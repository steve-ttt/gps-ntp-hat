// Package chrony reads chronyd's tracking state via `chronyc -c tracking`.
package chrony

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Tracking is the subset of `chronyc -c tracking` the display uses.
type Tracking struct {
	RefName    string  // e.g. "PPS", "NMEA", an IP, or "" for local/unsynced
	Stratum    int     // 0 = unsynchronised
	LastOffset float64 // seconds
	Leap       string  // "Normal", "Not synchronised", ...
}

// ParseTracking parses one CSV line of `chronyc -c tracking` (14 fields).
func ParseTracking(line string) (Tracking, error) {
	f := strings.Split(strings.TrimSpace(line), ",")
	if len(f) != 14 {
		return Tracking{}, fmt.Errorf("tracking: want 14 fields, got %d", len(f))
	}
	st, err := strconv.Atoi(f[2])
	if err != nil {
		return Tracking{}, fmt.Errorf("tracking stratum: %w", err)
	}
	off, err := strconv.ParseFloat(f[5], 64)
	if err != nil {
		return Tracking{}, fmt.Errorf("tracking last offset: %w", err)
	}
	return Tracking{RefName: f[1], Stratum: st, LastOffset: off, Leap: f[13]}, nil
}

// Query runs `<chronyc> -h 127.0.0.1,::1 -c tracking` with a timeout.
// UDP on localhost works unprivileged; chronyd's Unix socket does not.
func Query(ctx context.Context, chronyc string) (Tracking, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chronyc, "-h", "127.0.0.1,::1", "-c", "tracking").Output()
	if err != nil {
		return Tracking{}, fmt.Errorf("chronyc: %w", err)
	}
	return ParseTracking(string(out))
}

// Synced reports whether chronyd has a usable reference.
func (t Tracking) Synced() bool {
	return t.Stratum > 0 && t.Leap != "Not synchronised"
}

// GPSLocked reports the healthy state: stratum 1 locked to the PPS refclock.
func (t Tracking) GPSLocked() bool {
	return t.Synced() && t.Stratum == 1 && t.RefName == "PPS"
}

// FormatOffset renders seconds compactly: +12ns, -3.4us, +1.2ms, +0.50s.
func FormatOffset(s float64) string {
	a := math.Abs(s)
	switch {
	case a < 1e-6:
		return fmt.Sprintf("%+.0fns", s*1e9)
	case a < 1e-3:
		return fmt.Sprintf("%+.1fus", s*1e6)
	case a < 1:
		return fmt.Sprintf("%+.1fms", s*1e3)
	default:
		return fmt.Sprintf("%+.2fs", s)
	}
}

// Summary is a one-line status (<= 21 chars for the 128 px display).
func (t Tracking) Summary() string {
	if !t.Synced() {
		return "NO SYNC"
	}
	name := t.RefName
	if name == "" {
		name = "?"
	}
	s := fmt.Sprintf("S%d %s %s", t.Stratum, name, FormatOffset(t.LastOffset))
	if !t.GPSLocked() {
		s = "!" + s // not on GPS PPS
	}
	return s
}
