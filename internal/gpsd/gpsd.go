// Package gpsd reads the L86's antenna status ($GPTXT ANTSTATUS) from the
// raw NMEA that gpsd passes through to clients that ask for it.
package gpsd

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Stale is how long a reported antenna status stays valid. The L86 sends
// $GPTXT,01,01,02,ANTSTATUS=... once per 1 Hz NMEA cycle.
const Stale = 10 * time.Second

// ParseAntenna returns the status (OK, OPEN, SHORT, ...) from a
// checksummed "$xxTXT,..,..,..,ANTSTATUS=<status>*hh" sentence.
func ParseAntenna(line string) (string, bool) {
	line = strings.TrimRight(line, "\r\n")
	star := strings.LastIndexByte(line, '*')
	if len(line) < 7 || line[0] != '$' || star < 0 || len(line) != star+3 {
		return "", false
	}
	body := line[1:star]
	want, err := strconv.ParseUint(line[star+1:], 16, 8)
	var sum byte
	for i := 0; i < len(body); i++ {
		sum ^= body[i]
	}
	if err != nil || byte(want) != sum || body[2:6] != "TXT," {
		return "", false
	}
	f := strings.Split(body, ",")
	if len(f) != 5 || !strings.HasPrefix(f[4], "ANTSTATUS=") {
		return "", false
	}
	return strings.TrimPrefix(f[4], "ANTSTATUS="), true
}

// Antenna holds the last antenna status seen.
type Antenna struct {
	mu     sync.Mutex
	status string
	at     time.Time
}

func (a *Antenna) set(s string, at time.Time) {
	a.mu.Lock()
	a.status, a.at = s, at
	a.mu.Unlock()
}

// Flag is "ANT SHORT" when a fresh SHORT status was seen, else "". OPEN
// (no external antenna, internal patch in use) is the HAT's normal state.
func (a *Antenna) Flag(now time.Time) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status != "SHORT" || now.Sub(a.at) > Stale {
		return ""
	}
	return "ANT SHORT"
}

// Watch subscribes to gpsd's NMEA stream at addr and records antenna
// status until ctx ends, reconnecting after errors.
func (a *Antenna) Watch(ctx context.Context, addr string, logf func(string, ...any)) {
	for ctx.Err() == nil {
		if err := a.watchOnce(ctx, addr); err != nil && ctx.Err() == nil {
			logf("gpsd %s: %v", addr, err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}

func (a *Antenna) watchOnce(ctx context.Context, addr string) error {
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if _, err := fmt.Fprint(c, `?WATCH={"enable":true,"nmea":true};`+"\n"); err != nil {
		return err
	}
	sc := bufio.NewScanner(c)
	for {
		// gpsd sends NMEA every second while the GPS is talking.
		if err := c.SetReadDeadline(time.Now().Add(Stale)); err != nil {
			return err
		}
		if !sc.Scan() {
			if sc.Err() == nil {
				return fmt.Errorf("connection closed")
			}
			return sc.Err()
		}
		if s, ok := ParseAntenna(sc.Text()); ok {
			a.set(s, time.Now())
		}
	}
}
