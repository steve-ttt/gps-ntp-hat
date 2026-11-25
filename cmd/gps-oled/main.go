// gps-oled shows the time and chrony's GPS/PPS health on the HAT's
// 128x32 SSD1306 OLED.
package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"gps-time-sw/internal/chrony"
	"gps-time-sw/internal/gpsd"
	"gps-time-sw/internal/oled"
)

// render draws one frame: big HH:MM:SS, the date (with the antenna
// flag, if any, in place of the zone), and the status line.
func render(f *oled.FB, now time.Time, ant, status string) {
	f.Clear()
	clock := now.Format("15:04:05")
	f.Text((oled.Width-oled.TextWidth(clock, 2))/2, 0, clock, 2)
	date := now.Format("2006-01-02 MST")
	if ant != "" {
		date = now.Format("2006-01-02 ") + ant
	}
	f.Text(0, 16, date, 1)
	f.Text(0, 24, status, 1)
}

func main() {
	bus := flag.String("bus", "/dev/i2c-1", "i2c-dev bus of the OLED")
	addrStr := flag.String("addr", "0x3C", "OLED 7-bit I2C address")
	rotate := flag.Bool("rotate180", false, "flip the display 180 degrees")
	local := flag.Bool("local", false, "show local time instead of UTC")
	chronyc := flag.String("chronyc", "chronyc", "chronyc binary")
	every := flag.Duration("status-every", 5*time.Second, "how often to query chronyd")
	gpsdAddr := flag.String("gpsd", "127.0.0.1:2947", "gpsd address for the antenna status (empty: off)")
	flag.Parse()

	addr, err := strconv.ParseUint(*addrStr, 0, 7)
	if err != nil {
		log.Fatalf("bad -addr %q: %v", *addrStr, err)
	}
	dev, file, err := oled.Open(*bus, uint16(addr))
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	if err := dev.Init(*rotate); err != nil {
		log.Fatalf("OLED init at 0x%02x on %s: %v", addr, *bus, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var ant gpsd.Antenna
	if *gpsdAddr != "" {
		go ant.Watch(ctx, *gpsdAddr, log.Printf)
	}

	var fb oled.FB
	status := "starting"
	var lastQuery time.Time
	for {
		now := time.Now()
		if now.Sub(lastQuery) >= *every {
			lastQuery = now
			if t, err := chrony.Query(ctx, *chronyc); err != nil {
				status = "chrony?"
				log.Print(err)
			} else {
				status = t.Summary(time.Now())
			}
			now = time.Now()
		}
		shown := now.UTC()
		if *local {
			shown = now.Local()
		}
		render(&fb, shown, ant.Flag(now), status)
		if err := dev.Show(&fb); err != nil {
			log.Print(err) // transient bus errors: keep going, systemd restarts us on exit
		}
		// Wake just after the next second boundary.
		next := time.Now().Truncate(time.Second).Add(time.Second + 5*time.Millisecond)
		select {
		case <-ctx.Done():
			if err := dev.Off(); err != nil {
				log.Print(err)
			}
			return
		case <-time.After(time.Until(next)):
		}
	}
}
