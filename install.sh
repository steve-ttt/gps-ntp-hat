#!/bin/bash
# Install the gps-ntp-hat software on a Raspberry Pi (Pi OS bookworm or later).
# Safe to re-run. Run it on the Pi only:  sudo ./install.sh
# It does NOT edit config.txt or cmdline.txt; it warns about what is missing
# (see README "Boot config").
set -euo pipefail
cd "$(dirname "$0")"

die() { echo "install.sh: $*" >&2; exit 1; }
warn() { echo "install.sh: WARNING: $*" >&2; }

[[ $(id -u) -eq 0 ]] || die "run as root (sudo ./install.sh)"
model=$(tr -d '\0' </proc/device-tree/model 2>/dev/null || true)
[[ $model == "Raspberry Pi"* ]] || die "not a Raspberry Pi (model: '${model:-unknown}'), refusing to install"
pi5=false
[[ $model =~ ^Raspberry\ Pi\ (5|500|Compute\ Module\ 5)( |$) ]] && pi5=true

case $(uname -m) in
aarch64) arch=arm64 ;;
armv7l | armv6l) arch=arm ;;
*) die "unsupported CPU $(uname -m)" ;;
esac
bin=bin/gps-oled-linux-$arch
[[ -x $bin ]] || die "missing $bin; run 'make cross' (any machine with Go) and copy bin/ here"

# apt only runs if a package is missing (the Pi itself runs offline).
missing=()
for p in gpsd chrony pps-tools i2c-tools; do
	dpkg-query -W -f='${Status}' "$p" 2>/dev/null | grep -q '^install ok installed$' || missing+=("$p")
done
if ((${#missing[@]})); then
	apt-get update
	apt-get install -y --no-install-recommends "${missing[@]}"
fi

# put MODE SRC DST: install SRC as DST; if DST exists and differs, show the
# diff and keep the old file as DST.<timestamp>.bak first.
stamp=$(date +%Y%m%d-%H%M%S)
put() {
	local mode=$1 src=$2 dst=$3
	if [[ -e $dst ]]; then
		cmp -s "$src" "$dst" && return 0
		echo "install.sh: updating $dst (old copy: $dst.$stamp.bak)"
		diff -u "$dst" "$src" || true
		cp -p "$dst" "$dst.$stamp.bak"
	fi
	install -D -m "$mode" "$src" "$dst"
}

put 0644 system/default-gpsd /etc/default/gpsd
put 0644 system/modules-i2c-dev.conf /etc/modules-load.d/gps-ntp-hat-i2c-dev.conf
modprobe i2c-dev || warn "could not load i2c-dev"
put 0755 "$bin" /usr/local/bin/gps-oled
put 0644 system/gps-oled.service /etc/systemd/system/gps-oled.service
put 0755 system/gps-ntp-holdover /usr/local/sbin/gps-ntp-holdover
put 0644 system/gps-ntp-holdover.service /etc/systemd/system/gps-ntp-holdover.service
put 0644 system/gps-ntp-holdover.timer /etc/systemd/system/gps-ntp-holdover.timer

# chrony: our own complete config (offline, GPS only). Check it before
# pointing chronyd at it via /etc/default/chrony; the stock chrony.conf
# (pool, sources.d, DHCP servers) is left untouched but no longer read.
conf=/etc/chrony/gps-ntp-hat.conf
existed=false
[[ -e $conf ]] && existed=true
put 0644 system/chrony.conf "$conf"
if ! chronyd -p -f "$conf" >/dev/null; then
	if [[ -e $conf.$stamp.bak ]]; then
		mv "$conf.$stamp.bak" "$conf"
	elif ! $existed; then
		rm -f "$conf"
	fi
	die "chronyd -p rejected $conf; reverted it, nothing restarted"
fi
put 0644 system/default-chrony /etc/default/chrony
systemctl is-enabled --quiet chrony-wait.service 2>/dev/null &&
	warn "chrony-wait.service is enabled: with no GPS fix it delays boot by up to 3 minutes"

# No login prompt on the GPS UART (ttyAMA0). On a Pi 5, serial0 is the
# separate debug UART, so its getty is left alone.
systemctl mask --now serial-getty@ttyAMA0.service
$pi5 || systemctl mask --now serial-getty@serial0.service

systemctl daemon-reload
systemctl enable gpsd.service chrony.service gps-oled.service gps-ntp-holdover.timer
systemctl restart gpsd.service chrony.service gps-oled.service gps-ntp-holdover.timer

# Boot config is left to you; report what is missing.
cfg=/boot/firmware/config.txt
[[ -f $cfg ]] || cfg=/boot/config.txt
cmdline=/boot/firmware/cmdline.txt
[[ -f $cmdline ]] || cmdline=/boot/cmdline.txt

if grep -qsE '^dtoverlay=pps-gpio,(.*,)?gpiopin=18(,|[[:space:]]|$)' "$cfg"; then
	echo "install.sh: PPS on GPIO18: JP2 must be cut at 1-2 and bridged at 2-3"
elif ! grep -qsE '^dtoverlay=pps-gpio,(.*,)?gpiopin=4(,|[[:space:]]|$)' "$cfg"; then
	warn "$cfg: need dtoverlay=pps-gpio,gpiopin=4 (JP2 1-2, as shipped) or gpiopin=18 (JP2 2-3); a bare pps-gpio uses GPIO18"
fi
grep -qsE '^dtparam=i2c_arm=on' "$cfg" || warn "$cfg: I2C not enabled (dtparam=i2c_arm=on)"
if $pi5; then
	grep -qsE '^dtparam=uart0(=on)?([[:space:]]|$)' "$cfg" || warn "$cfg: need dtparam=uart0=on (GPIO14/15)"
	con_re='console=ttyAMA0(,|[[:space:]]|$)'
else
	grep -qsE '^enable_uart=1' "$cfg" || warn "$cfg: need enable_uart=1"
	grep -qsE '^dtoverlay=(disable-bt|miniuart-bt)' "$cfg" ||
		warn "$cfg: need dtoverlay=disable-bt (or miniuart-bt) so GPIO14/15 get the PL011"
	con_re='console=(serial0|ttyAMA0|ttyS0)(,|[[:space:]]|$)'
fi
grep -qsE "$con_re" "$cmdline" &&
	warn "$cmdline: serial console on the GPS UART; remove it (raspi-config nonint do_serial_cons 1)"
[[ -e /dev/pps0 ]] || warn "/dev/pps0 missing: reboot after editing $cfg"
echo "install.sh: done. Check: chronyc sources; ppstest /dev/pps0; systemctl status gps-oled"
