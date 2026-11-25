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
| 1PPS, rising edge, 100 ms | GPIO4 (pin 7) via JP2 1-2 → `/dev/pps0` |
| OLED HS91L02W2C01 (SSD1306, 128x32) | I2C1, pins 3/5, address 0x3C, header J2; `/dev/i2c-1` |
| ID EEPROM CAT24C32 | ID bus GPIO0/1, 0x50; not used by this software |

**JP2 option:** to move PPS to GPIO18 (pin 12), cut JP2 1-2, bridge 2-3 and use
`dtoverlay=pps-gpio,gpiopin=18`. Nothing else changes.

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
`console=serial0,…` from cmdline.txt).

Pi 5:
```
dtparam=uart0=on              # UART0 on GPIO14/15 = /dev/ttyAMA0
dtparam=i2c_arm=on
dtoverlay=pps-gpio,gpiopin=4
```
The Pi 5 console is on its own debug connector, so no cmdline change is needed.

## Install (on the Pi)
```
make cross            # on any machine with Go; makes bin/gps-oled-linux-{arm64,arm}
# copy this directory (with bin/) to the Pi, then on the Pi:
sudo ./install.sh
```
It installs gpsd, chrony, pps-tools and i2c-tools (on Pi OS chrony replaces
systemd-timesyncd), writes `/etc/default/gpsd` (original kept as `.orig`),
`/etc/chrony/conf.d/gps-ntp-hat.conf`, `/usr/local/bin/gps-oled` and
`gps-oled.service`, then enables and restarts the services. Re-running is safe.

Check: `sudo ppstest /dev/pps0`, `gpsmon`, `chronyc sources -v` (want `#* PPS`),
`i2cdetect -y 1` (want `3c`), `systemctl status gps-oled`.

**Calibrate the NMEA offset** once the GPS has a fix: in `chronyc sourcestats`,
NMEA's offset should be near 0 relative to PPS; if not, add the difference to
`offset 0.5` in the chrony conf. It must stay well inside ±0.5 s or PPS can
lock to the wrong second.

## gps-oled flags
`-bus /dev/i2c-1 -addr 0x3C -rotate180 -local -status-every 5s -chronyc chronyc`.
Use `-rotate180` if the text is upside down. Edit `ExecStart` in the unit to set them.

## Develop
`make test` (vet + unit tests), `make build`, `make cross`.

## Open items
- ID EEPROM contents (HAT vendor/product info, overlay name) are not provided;
  program with the Raspberry Pi `hats` tools (bridge JP1 or pull TP4 low).
