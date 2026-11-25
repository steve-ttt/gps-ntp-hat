package gpsd

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestParseAntenna(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"$GPTXT,01,01,02,ANTSTATUS=OPEN*2B\r\n", "OPEN", true}, // L86 HD Fig. 24
		{"$GPTXT,01,01,02,ANTSTATUS=OK*3B", "OK", true},         // L86 protocol spec
		{"$GPTXT,01,01,02,ANTSTATUS=OPEN*2C", "", false},        // bad checksum
		{"$GPTXT,01,01,02,ANTSTATUS=OPEN", "", false},           // no checksum
		{"$GPRMC,111023.623,V,,,,,0.00,0.00,020723,,,N,V*34", "", false},
		{"", "", false},
		{"$*00", "", false},
	} {
		got, ok := ParseAntenna(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseAntenna(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	// Computed checksums: SHORT is parsed, other TXT text is not.
	if got, ok := ParseAntenna(withSum("GPTXT,01,01,02,ANTSTATUS=SHORT")); !ok || got != "SHORT" {
		t.Errorf("SHORT: %q %v", got, ok)
	}
	if got, ok := ParseAntenna(withSum("GNTXT,01,01,01,PGRM inv format")); ok {
		t.Errorf("other TXT: %q %v", got, ok)
	}
}

func withSum(body string) string {
	var x byte
	for i := 0; i < len(body); i++ {
		x ^= body[i]
	}
	return fmt.Sprintf("$%s*%02X", body, x)
}

func TestFlag(t *testing.T) {
	var a Antenna
	now := time.Unix(1795577947, 0)
	if f := a.Flag(now); f != "" {
		t.Errorf("unset: %q", f)
	}
	for _, s := range []string{"OK", "OPEN"} {
		a.set(s, now)
		if f := a.Flag(now); f != "" {
			t.Errorf("%s: %q", s, f)
		}
	}
	a.set("SHORT", now)
	if f := a.Flag(now.Add(Stale)); f != "ANT SHORT" {
		t.Errorf("SHORT: %q", f)
	}
	if f := a.Flag(now.Add(Stale + time.Second)); f != "" {
		t.Errorf("stale: %q", f)
	}
}

// A fake gpsd: checks the WATCH request, then sends JSON and NMEA lines.
func TestWatch(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		req, _ := bufio.NewReader(c).ReadString('\n')
		got <- req
		c.Write([]byte("{\"class\":\"VERSION\",\"release\":\"3.25\"}\r\n" +
			"$GPGLL,,,,,111023.623,V,N*7D\r\n$GPTXT,01,01,02,ANTSTATUS=OPEN*2B\r\n" +
			withSum("GPTXT,01,01,02,ANTSTATUS=SHORT") + "\r\n"))
		time.Sleep(time.Second)
	}()
	var a Antenna
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Watch(ctx, ln.Addr().String(), t.Logf)
	if req := <-got; req != `?WATCH={"enable":true,"nmea":true};`+"\n" {
		t.Fatalf("request %q", req)
	}
	for i := 0; i < 100 && a.Flag(time.Now()) == ""; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if f := a.Flag(time.Now()); f != "ANT SHORT" {
		t.Fatalf("flag %q", f)
	}
}
