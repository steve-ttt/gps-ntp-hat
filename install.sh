#!/bin/bash
# Install the gps-ntp-hat software on a Raspberry Pi (Pi OS bookworm or later).
# Safe to re-run. Run it on the Pi only:  sudo ./install.sh
# It does NOT edit config.txt / cmdline.txt; see README "Boot config".
set -euo pipefail
cd "$(dirname "$0")"

die() { echo "install.sh: $*" >&2; exit 1; }
warn() { echo "install.sh: WARNING: $*" >&2; }

[[ $(id -u) -eq 0 ]] || die "run as root (sudo ./install.sh)"
model=$(tr -d '\0' </proc/device-tree/model 2>/dev/null || true)
[[ $model == "Raspberry Pi"* ]] || die "not a Raspberry Pi (model: '${model:-unknown}'), refusing to install"

case $(uname -m) in
aarch64) arch=arm64 ;;
armv7l | armv6l) arch=arm ;;
*) die "unsupported CPU $(uname -m)" ;;
esac
bin=${GPS_OLED_BIN:-bin/gps-oled-linux-$arch}
[[ -x $bin ]] || die "missing $bin; run 'make cross' (any machine with Go) and copy bin/ here"

apt-get install -y --no-install-recommends gpsd chrony pps-tools i2c-tools

[[ -f /etc/default/gpsd && ! -f /etc/default/gpsd.orig ]] && cp -p /etc/default/gpsd /etc/default/gpsd.orig
install -m 0644 system/default-gpsd /etc/default/gpsd
install -d /etc/chrony/conf.d
install -m 0644 system/chrony-gps-ntp-hat.conf /etc/chrony/conf.d/gps-ntp-hat.conf
grep -qs '^confdir /etc/chrony/conf.d' /etc/chrony/chrony.conf ||
	warn "/etc/chrony/chrony.conf has no 'confdir /etc/chrony/conf.d'; add it"
install -m 0755 "$bin" /usr/local/bin/gps-oled
install -m 0644 system/gps-oled.service /etc/systemd/system/gps-oled.service

systemctl daemon-reload
systemctl enable gpsd.service chrony.service gps-oled.service
systemctl restart gpsd.service chrony.service gps-oled.service

# Boot config is left to you; just report what is missing.
cfg=/boot/firmware/config.txt
[[ -f $cfg ]] || cfg=/boot/config.txt
grep -qs '^dtoverlay=pps-gpio' "$cfg" || warn "$cfg: no dtoverlay=pps-gpio line (see README)"
grep -qsE '^dtparam=i2c_arm=on' "$cfg" || warn "$cfg: I2C not enabled (dtparam=i2c_arm=on)"
grep -qsE '^dtoverlay=(disable-bt|miniuart-bt)|^dtparam=uart0' "$cfg" ||
	warn "$cfg: GPIO14/15 UART not set up (Pi 4: dtoverlay=disable-bt, Pi 5: dtparam=uart0=on)"
[[ -e /dev/pps0 ]] || warn "/dev/pps0 missing: reboot after editing $cfg"
echo "install.sh: done. Check: chronyc sources; ppstest /dev/pps0; systemctl status gps-oled"
