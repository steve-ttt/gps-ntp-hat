# gps-ntp-hat

![gps-ntp-hat rev C, 3D render](docs/board.png)

Pi-side software for the **gps-ntp-hat rev C** (Quectel L86-M33 GPS + 1PPS, internal patch
or external active antenna on SMA, 0.91" OLED).

- **chrony** serves NTP as stratum 1: PPS edges from the kernel `pps-gpio` driver,
  second numbers from NMEA via **gpsd** (shared memory).
- **gps-oled** (Go, no third-party deps) shows UTC time, the date and chrony's
  health on the OLED: `S1 PPS -34ns` when locked to GPS, `!…` when on another
  source, `HOLD 12m PPS` when the last clock update is over 60 s old (holdover;
  age of the last update), `NO SYNC` / `chrony?` otherwise. `ANT SHORT`
  replaces the time zone on the date line when the L86 reports that
  antenna fault (see Antenna status).

## Hardware assumptions (rev C schematic)
| What | Where |
|---|---|
| GPS UART, 9600 8N1, 3.3 V | Pi GPIO14 TXD (pin 8) → R5 1k → L86 RXD1; L86 TXD1 → R9 33 Ω → GPIO15 RXD (pin 10); `/dev/ttyAMA0` |
| 1PPS, rising edge, 100 ms | GPIO4 (pin 7) with JP2 1-2 (as shipped), or GPIO18 (pin 12) with JP2 2-3 → `/dev/pps0` |
| OLED HS91L02W2C01 (SSD1306, 128x32) | I2C1 GPIO2/3 (pins 3/5) → R12/R11 33 Ω → header J2, address 0x3C; `/dev/i2c-1` |
| Antenna | L86 switches itself between its internal patch and an external active antenna on the SMA (J3), and powers the active antenna (3.3 V DC out, do not inject DC). Nothing for the Pi to switch. |
| AADET_N (antenna detect) | L86 pin 8 → R8 1k → GPIO17 (pin 11), TP6; R10 47k pull-up not fitted. **Not read by this software** (see Antenna status) |
| ID EEPROM CAT24C32 | ID bus GPIO0/1 (pins 27/28), 0x50; not used by this software |

Header pins used: 1/17 3V3 (EEPROM only), 2/4 5V, 3/5 I2C1, 7 PPS (or 12 via
JP2), 8/10 UART, 11 GPIO17 AADET_N, 27/28 ID EEPROM, GNDs. The 33 Ω series
resistors on TXD and I2C need no software change.

**JP2 option:** to move PPS to GPIO18 (pin 12), cut JP2 1-2, bridge 2-3 and use
`dtoverlay=pps-gpio,gpiopin=18`. Nothing else changes. Always write `gpiopin=`
explicitly: a bare `dtoverlay=pps-gpio` uses GPIO18, which is wrong for the
shipped JP2 setting.

## Prerequisites
- Raspberry Pi OS bookworm or later, 64-bit (aarch64) or 32-bit (armv7l,
  armv6l). Boot settings below are for Pi 4, and for Pi 5, Pi 500 and
  Compute Module 5.
- Go 1.22 or later on the build machine, unless you use a prebuilt binary.
- Network access on the Pi during install only if gpsd, chrony, pps-tools or
  i2c-tools are missing.

## Boot config (do this by hand; install.sh does not edit it)
`/boot/firmware/config.txt`, then reboot.
If JP2 is bridged 2-3, use `dtoverlay=pps-gpio,gpiopin=18` instead of `gpiopin=4`.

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
only `console=ttyAMA0` would clash with the GPS; remove it from cmdline.txt if present. install.sh masks
`serial-getty@ttyAMA0` only.

## Install (on the Pi)
```
make cross            # on any machine with Go; makes bin/gps-oled-linux-{arm64,arm}
# copy this directory (with bin/) to the Pi, then on the Pi:
sudo ./install.sh
```
It installs gpsd, chrony, pps-tools and i2c-tools with apt only if one is
missing (so it also runs on a Pi that is already offline; on Pi OS chrony
replaces systemd-timesyncd). It writes `/etc/default/gpsd`,
`/etc/default/chrony`, `/etc/chrony/gps-ntp-hat.conf`,
`/etc/modules-load.d/gps-ntp-hat-i2c-dev.conf`, `/usr/local/bin/gps-oled` and
`gps-oled.service`. Before replacing a file that differs it prints a diff and
keeps the old one as `<file>.<timestamp>.bak`. It checks the chrony config
with `chronyd -p` and, if that fails, puts the old one back and stops before
restarting anything. Then it masks the serial getty on the GPS UART, enables
and restarts the services, and warns about missing boot settings (PPS overlay
with `gpiopin=4` or `18`, I2C, UART, `enable_uart=1` on Pi 4, serial console
in cmdline.txt) and about an enabled `chrony-wait.service`. Re-running is safe.
The binary is always `bin/gps-oled-linux-<arch>` from `make cross`. Instead of
building, you can put an already built binary there and make it executable:
`bin/gps-oled-linux-arm64` for aarch64, or `bin/gps-oled-linux-arm` for armv7l
and armv6l.

Check: `sudo ppstest /dev/pps0`, `gpsmon`, `chronyc sources -v` (want `#* PPS`),
`i2cdetect -y 1` (want `3c`), `systemctl status gps-oled`.

**Calibrate the NMEA offset** once the GPS has a fix: in `chronyc sourcestats`,
NMEA's offset should be near 0 relative to PPS; if not, add the difference to
`offset 0.30` (the default) in the NMEA line of `system/chrony.conf`, then run
`sudo ./install.sh` again. PPS only pairs with NMEA while that error
(plus dispersion) stays under 0.4 s.

## Undo the installation
There is no uninstall script. To remove it by hand:
1. Stop and disable our services:
   `sudo systemctl disable --now gps-oled.service gps-ntp-holdover.timer`
2. Restore `/etc/default/chrony` and `/etc/default/gpsd` from their earliest
   `<file>.<timestamp>.bak` backups.
3. Remove the files install.sh added:
   `/usr/local/bin/gps-oled`, `/usr/local/sbin/gps-ntp-holdover`,
   `/etc/systemd/system/gps-oled.service`,
   `/etc/systemd/system/gps-ntp-holdover.service`,
   `/etc/systemd/system/gps-ntp-holdover.timer`,
   `/etc/modules-load.d/gps-ntp-hat-i2c-dev.conf` and
   `/etc/chrony/gps-ntp-hat.conf`. Then run `sudo systemctl daemon-reload` and
   `sudo systemctl restart gpsd.service chrony.service`.
4. Unmask the serial login prompts with
   `sudo systemctl unmask serial-getty@ttyAMA0.service`, and on a Pi 4 also
   `sudo systemctl unmask serial-getty@serial0.service`.
5. Revert the boot config and serial console changes and reboot. On a Pi 4,
   if you disabled Bluetooth, run `sudo systemctl enable hciuart`.

The apt packages are left installed (chrony replaced systemd-timesyncd).

## chrony policy (offline stratum 1)
The Pi has no upstream at all: no internet, no intranet servers. chronyd runs
with its own complete config, `/etc/chrony/gps-ntp-hat.conf` (from
`system/chrony.conf`), selected by `DAEMON_OPTS="-F 1 -f /etc/chrony/gps-ntp-hat.conf"`
in `/etc/default/chrony`.
- **Why not a drop-in:** the stock Debian/Pi OS `/etc/chrony/chrony.conf` has
  `pool 2.debian.pool.ntp.org iburst`, `sourcedir /etc/chrony/sources.d` and
  `sourcedir /run/chrony-dhcp`, which the package's DHCP hooks
  (dhclient, NetworkManager) fill with NTP servers from DHCP. A conf.d drop-in
  cannot remove those, so the LAN's DHCP server could silently add an upstream.
  Our config is never merged with the stock file, which stays untouched.
  To undo: restore `/etc/default/chrony.<timestamp>.bak` and restart chrony.
- **Opt-in network cross-check** (not used by default): add to
  `system/chrony.conf`, e.g. `server 192.168.1.10 iburst` or
  `pool 2.debian.pool.ntp.org iburst maxsources 4`. If PPS disagrees with most
  of those, chrony marks it a falseticker. Leave `minsources` at 1, or PPS
  alone would stop serving when the network is down.
- **Bad GPS jumps:** no `maxchange`. chronyd would either exit (server down)
  or, with a negative ignore count, refuse every later large correction until
  restarted, including the legitimate one after a long GPS outage (its counter
  never resets, chrony 4.6.1 reference.c). With one time source there is no
  way to tell a bad jump from a real correction, so the defences are: gpsd
  feeds no time before 4 good fixes, PPS pairs with NMEA only within 0.4 s,
  the refclock median filter drops outliers, `makestep 1 3` allows steps only
  in the first 3 updates (then only slewing), and `logchange 0.01` logs every
  correction over 10 ms to the journal. `maxslewrate` would not help clients:
  chronyd answers with the corrected time while it slews (ntp_core.c,
  LCL_ReadCookedTime).
- **Clients:** any client may query it: a bare `allow` serves all IPv4 and IPv6
  addresses. Access control is the firewall's job; restrict UDP 123 there if
  needed. `ratelimit interval 1 burst 16`
  limits per IP address (hosts behind one NAT share it); `clientloglimit 1048576`
  tracks up to 8192 client addresses.
- **No `local`:** without GPS, clients must see the server unsynchronised.
- chronyc monitoring stays on UDP 323, localhost only; gps-oled needs it.

## Holdover (GPS lost) and boot
- **What chrony 4.6 does on its own:** when PPS/NMEA stop, it logs "Can't
  synchronise: no selectable sources" but stays synchronised (stratum 1,
  leap normal, ref PPS) for ever, serving its free-running clock. Only the
  root dispersion grows, by skew + residual frequency + `maxclockerror`
  (default 1 ppm) per second (reference.c `get_root_dispersion`; seen in a
  test run as 1 us/s). Clients drop a server by root distance: ntpd at 1.5 s,
  chrony at 3 s, systemd-timesyncd at 5 s, so at 1 ppm they would keep
  following a stale clock for about 17, 35 and 58 days.
- **Holdover window: 4 hours.** `gps-ntp-holdover.timer` checks every 5 min;
  once chronyd's last clock update is older than `HOLDOVER_SECS` (14400 in
  `gps-ntp-holdover.service`) it runs `chronyc reset sources`, which drops
  all measurements and makes chronyd unsynchronised: clients get leap 3 /
  stratum 0 and ignore it until the GPS is back, then it resyncs on its own.
  Why 4 h: a Pi's crystal is not temperature compensated; with a typical
  frequency wander of 1-2 ppm (estimate, not measured on this board) the
  error stays under about 30 ms. Change `HOLDOVER_SECS` and
  `systemctl daemon-reload` to pick another window; `systemctl disable --now
  gps-ntp-holdover.timer` turns it off (then chrony's behaviour above applies).
  `local` is not used: it would do the opposite (keep answering as synchronised).
- **Boot with no network and no RTC:** Pi OS restores the last saved time
  with fake-hwclock (Pi 5: from its RTC), so the clock starts minutes to days
  behind. chronyd answers leap 3 / stratum 0 until it is synchronised. NMEA
  stays `noselect` but still numbers the PPS seconds (whole seconds included),
  so the first PPS update carries the full error and `makestep 1 3` steps the
  clock (a test run with the clock 1 h off selected PPS and stepped by
  3600 s). gpsd and chrony need no network (gpsd.service only orders itself
  after chrony; its socket is loopback only). `chrony-wait.service` is not
  enabled by Debian; if enabled it delays boot up to 3 min without GPS.

## Antenna status
The L86 reports the antenna in its default NMEA output, once per 1 Hz cycle
(L86 Hardware Design Table 5 and §4.3, Fig. 24): `$GPTXT,01,01,02,ANTSTATUS=OK` (external active
antenna in use), `OPEN` (none or poor contact: internal patch in use) or
`SHORT` (shorted: back on the patch). gps-oled reads it from gpsd's
pass-through NMEA (`?WATCH={"enable":true,"nmea":true}` on
127.0.0.1:2947; gpsd stays read-only with `-b`, no PMTK writes) and shows
`ANT SHORT` only when SHORT was seen in the last 10 s. OPEN is not shown: the
HAT ships patch-only, so OPEN is its normal state.
By hand: `gpspipe -r | grep ANTSTATUS` (package gpsd-clients).

GPIO17 (AADET_N) is **not read**: the L86 only guarantees 1.3 V for its high
("no antenna") level, below the Pi's 2.0 V input-high threshold, and GPIO17
has a pull-down by default on a Pi 4 (BCM2711; Pi 5 not checked), so a high
may read as low (= antenna OK). Treat it as a hint for bench checks only (`pinctrl get 17`).

## gps-oled service
`gps-oled.service` runs as a dynamic unprivileged user in group `i2c`, with no
capabilities, `DevicePolicy=closed` plus `DeviceAllow=/dev/i2c-1 rw`, a
read-only system, `@system-service` syscalls, and IPv4/IPv6 to localhost only.
It reads status with `chronyc -h 127.0.0.1,::1 -c tracking` (UDP 323), because
chronyd's Unix socket is not open to unprivileged users, and the antenna status
from gpsd on TCP 127.0.0.1:2947 (same localhost-only rule). If you pass a
different `-bus`, change `DeviceAllow=` to match.

## gps-oled flags
`-bus /dev/i2c-1 -addr 0x3C -rotate180 -local -status-every 5s -chronyc chronyc
-gpsd 127.0.0.1:2947` (`-gpsd ''` turns the antenna flag off).
Use `-rotate180` if the text is upside down. Edit `ExecStart` in the unit to set them.

## Develop
`make test` (vet + unit tests), `make build`, `make cross`.

## Open items
- ID EEPROM contents (HAT vendor/product info, overlay name) are not provided;
  program with the Raspberry Pi `hats` tools (bridge JP1 or pull TP4 low).

## License
GPL-3.0-or-later. See [LICENSE](LICENSE).
