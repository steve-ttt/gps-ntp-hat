# gps-time-sw

Pi-side software for the **gps-ntp-hat rev B** (Quectel L86-M33 GPS + 1PPS, 0.91" OLED).

- **chrony** serves NTP as stratum 1: PPS edges from the kernel `pps-gpio` driver,
  second numbers from NMEA via **gpsd** (shared memory).
- **gps-oled** (Go, no third-party deps) shows UTC time, the date and chrony's
  health on the OLED: `S1 PPS -34ns` when locked to GPS, `!…` when on another
  source, `NO SYNC` / `chrony?` otherwise.

## Hardware assumptions (rev B schematic)
| What | Where |
|---|---|
| GPS UART, 9600 8N1, 3.3 V | Pi GPIO14 TXD (pin 8) → 1k → L86 RXD1; L86 TXD1 → GPIO15 RXD (pin 10); `/dev/ttyAMA0` |
| 1PPS, rising edge, 100 ms | GPIO4 (pin 7) with JP2 1-2 (as shipped), or GPIO18 (pin 12) with JP2 2-3 → `/dev/pps0` |
| OLED HS91L02W2C01 (SSD1306, 128x32) | I2C1, pins 3/5, address 0x3C, header J2; `/dev/i2c-1` |
| ID EEPROM CAT24C32 | ID bus GPIO0/1, 0x50; not used by this software |

**JP2 option:** to move PPS to GPIO18 (pin 12), cut JP2 1-2, bridge 2-3 and use
`dtoverlay=pps-gpio,gpiopin=18`. Nothing else changes. Always write `gpiopin=`
explicitly: a bare `dtoverlay=pps-gpio` uses GPIO18, which is wrong for the
shipped JP2 setting.

## Boot config (do this by hand; install.sh does not edit it)
`/boot/firmware/config.txt`, then reboot:

Pi 4:
```
enable_uart=1
dtoverlay=disable-bt          # or miniuart-bt; gives the PL011 to GPIO14/15
dtparam=i2c_arm=on
dtoverlay=pps-gpio,gpiopin=4
```
Also `sudo systemctl disable hciuart` (with disable-bt) and turn the serial
console off: `sudo raspi-config nonint do_serial_cons 1` (removes
`console=serial0,…` from cmdline.txt). install.sh masks the login prompts
`serial-getty@ttyAMA0` and `serial-getty@serial0` but leaves cmdline.txt to you.

Pi 5:
```
dtparam=uart0=on              # UART0 on GPIO14/15 = /dev/ttyAMA0
dtparam=i2c_arm=on
dtoverlay=pps-gpio,gpiopin=4
```
On a Pi 5, `serial0` is the separate debug UART, so `console=serial0` is fine;
only `console=ttyAMA0` would clash with the GPS. install.sh masks
`serial-getty@ttyAMA0` only.

## Install (on the Pi)
```
make cross            # on any machine with Go; makes bin/gps-oled-linux-{arm64,arm}
# copy this directory (with bin/) to the Pi, then on the Pi:
sudo ./install.sh
```
It runs `apt-get update` and installs gpsd, chrony, pps-tools and i2c-tools
(on Pi OS chrony replaces systemd-timesyncd). It writes `/etc/default/gpsd`,
`/etc/chrony/conf.d/gps-ntp-hat.conf`, `/etc/modules-load.d/gps-ntp-hat-i2c-dev.conf`,
`/usr/local/bin/gps-oled` and `gps-oled.service`. Before replacing a file that
differs it prints a diff and keeps the old one as `<file>.<timestamp>.bak`.
It checks the merged chrony config with `chronyd -p` and, if that fails, puts
the old drop-in back and stops before restarting anything. Then it masks the
serial getty on the GPS UART, enables and restarts the services, and warns
about missing boot settings (PPS overlay with `gpiopin=4` or `18`, I2C, UART,
`enable_uart=1` on Pi 4, serial console in cmdline.txt). Re-running is safe.
The binary is always `bin/gps-oled-linux-<arch>` from `make cross`.

Check: `sudo ppstest /dev/pps0`, `gpsmon`, `chronyc sources -v` (want `#* PPS`),
`i2cdetect -y 1` (want `3c`), `systemctl status gps-oled`.

**Calibrate the NMEA offset** once the GPS has a fix: in `chronyc sourcestats`,
NMEA's offset should be near 0 relative to PPS; if not, add the difference to
`offset 0.55` in the chrony conf. PPS only pairs with NMEA while that error
(plus dispersion) stays under 0.4 s.

## chrony policy (`system/chrony-gps-ntp-hat.conf`)
- **Clients:** `allow` covers RFC 1918 (10/8, 172.16/12, 192.168/16) and IPv6
  ULA (fc00::/7) only; edit for your network. `ratelimit interval 1 burst 16`
  limits per IP address (hosts behind one NAT share it); `clientloglimit 1048576`
  tracks up to 8192 client addresses.
- **Cross-check:** `pool 2.debian.pool.ntp.org iburst maxsources 4`. If PPS
  disagrees with most of the pool, chrony marks it a falseticker. The
  Debian/Pi OS chrony.conf already has the same pool line; chrony skips addresses
  already in use, so this only adds servers. Plain NTP can be spoofed too; for
  stronger checks add an NTS server (e.g. `server time.cloudflare.com iburst nts`).
- **No `minsources 2`:** offline, PPS would be the only selectable source and
  chrony would stop updating the clock and serving time. Default 1 keeps
  PPS-only operation working.
- **`maxchange 0.1 1 3`:** after the first update, a correction over 100 ms is
  ignored 3 times, then chronyd exits (Debian's unit does not restart it).
- **No `local`:** without GPS and network, clients see the server unsynchronised.
- chronyc monitoring stays on UDP 323, localhost only; gps-oled needs it.

## gps-oled service
`gps-oled.service` runs as a dynamic unprivileged user in group `i2c`, with no
capabilities, `DevicePolicy=closed` plus `DeviceAllow=/dev/i2c-1 rw`, a
read-only system, `@system-service` syscalls, and IPv4/IPv6 to localhost only.
It reads status with `chronyc -h 127.0.0.1,::1 -c tracking` (UDP 323), because
chronyd's Unix socket is not open to unprivileged users. If you pass a
different `-bus`, change `DeviceAllow=` to match.

## gps-oled flags
`-bus /dev/i2c-1 -addr 0x3C -rotate180 -local -status-every 5s -chronyc chronyc`.
Use `-rotate180` if the text is upside down. Edit `ExecStart` in the unit to set them.

## Develop
`make test` (vet + unit tests), `make build`, `make cross`.

## Open items
- ID EEPROM contents (HAT vendor/product info, overlay name) are not provided;
  program with the Raspberry Pi `hats` tools (bridge JP1 or pull TP4 low).
