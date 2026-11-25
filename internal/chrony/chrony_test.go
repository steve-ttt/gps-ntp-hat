package chrony

import (
	"context"
	"os"
	"testing"
	"time"
)

// refNow is the ref time of the sample lines.
var refNow = time.Unix(1795577947, 0)

// lineLocal and lineUnsync were captured from chronyc 4.6.1 (Debian trixie)
// against a test chronyd; linePPS and lineNetwork are hand-made in the same format.
const (
	lineLocal   = "7F7F0101,,1,1795577947.735869052,0.000000000,0.000000000,0.000000000,0.000,0.000,0.000,0.000000000,0.000000000,0.0,Normal\n"
	lineUnsync  = "00000000,,0,0.000000000,0.000000000,0.000000000,0.000000000,0.000,0.000,0.000,1.000000000,1.000000000,0.0,Not synchronised\n"
	linePPS     = "50505300,PPS,1,1795577947.000000001,0.000000021,-0.000000034,0.000000100,-12.345,0.001,0.010,0.000000001,0.000010000,16.0,Normal"
	lineNetwork = "C0A80101,192.168.1.1,3,1795577947.0,0.0001,0.0023,0.001,1.0,0.0,0.1,0.01,0.01,64.0,Normal"
)

func TestParseTracking(t *testing.T) {
	cases := []struct {
		line    string
		want    Tracking
		synced  bool
		locked  bool
		summary string
	}{
		{lineLocal, Tracking{"", 1, 1795577947.735869052, 0, "Normal"}, true, false, "!S1 ? +0ns"},
		{lineUnsync, Tracking{"", 0, 0, 0, "Not synchronised"}, false, false, "NO SYNC"},
		{linePPS, Tracking{"PPS", 1, 1795577947.000000001, -34e-9, "Normal"}, true, true, "S1 PPS -34ns"},
		{lineNetwork, Tracking{"192.168.1.1", 3, 1795577947.0, 0.0023, "Normal"}, true, false, "!S3 192.168.1.1 +2.3ms"},
	}
	for _, c := range cases {
		got, err := ParseTracking(c.line)
		if err != nil {
			t.Fatalf("%q: %v", c.line, err)
		}
		if got != c.want {
			t.Errorf("got %+v want %+v", got, c.want)
		}
		if got.Synced() != c.synced || got.GPSLocked() != c.locked {
			t.Errorf("%+v: synced=%v locked=%v", got, got.Synced(), got.GPSLocked())
		}
		if s := got.Summary(refNow.Add(10 * time.Second)); s != c.summary {
			t.Errorf("summary %q want %q", s, c.summary)
		}
	}
}

func TestParseTrackingErrors(t *testing.T) {
	for _, l := range []string{"", "506 Cannot talk to daemon", "a,b,x,d,e,f,g,h,i,j,k,l,m,n", "a,b,1,d,e,zz,g,h,i,j,k,l,m,n"} {
		if _, err := ParseTracking(l); err == nil {
			t.Errorf("%q: expected error", l)
		}
	}
}

func TestFormatOffset(t *testing.T) {
	cases := map[float64]string{
		0: "+0ns", 12e-9: "+12ns", -3.44e-6: "-3.4us", 1.25e-3: "+1.2ms", 0.5: "+500.0ms", -2: "-2.00s",
	}
	for in, want := range cases {
		if got := FormatOffset(in); got != want {
			t.Errorf("FormatOffset(%g) = %q want %q", in, got, want)
		}
	}
}

func TestQueryArgs(t *testing.T) {
	fake := t.TempDir() + "/chronyc"
	script := "#!/bin/sh\n[ \"$*\" = \"-h 127.0.0.1,::1 -c tracking\" ] || { echo \"bad args: $*\" >&2; exit 2; }\necho '" + linePPS + "'\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Query(context.Background(), fake)
	if err != nil {
		t.Fatal(err)
	}
	if !got.GPSLocked() {
		t.Fatalf("got %+v", got)
	}
}

func TestHoldover(t *testing.T) {
	tr, err := ParseTracking(linePPS)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[time.Duration]string{
		59 * time.Second:               "S1 PPS -34ns",
		61 * time.Second:               "HOLD 1m PPS",
		2*time.Hour + 5*time.Minute:    "HOLD 2h05m PPS",
		3*24*time.Hour + 5*time.Minute: "HOLD 3d PPS",
	}
	for age, want := range cases {
		if got := tr.Summary(refNow.Add(age)); got != want {
			t.Errorf("age %v: %q want %q", age, got, want)
		}
	}
}
