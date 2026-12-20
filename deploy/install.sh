#!/bin/sh
# Installs or updates messwerk on Debian and Ubuntu. Can run again at any time.
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "run me with sudo" >&2; exit 1; }
[ -f out/messwerk ] || { echo "out/messwerk is missing; run build.sh first" >&2; exit 1; }

missing=
for p in ffmpeg sigrok-firmware-fx2lafw; do
  dpkg -s "$p" >/dev/null 2>&1 || missing="$missing $p"
done
if [ -n "$missing" ]; then
  apt-get update -q
  # shellcheck disable=SC2086
  DEBIAN_FRONTEND=noninteractive apt-get install -qy --no-install-recommends $missing
fi

id messwerk >/dev/null 2>&1 ||
  useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin messwerk

[ -f /etc/messwerk.env ] || install -m 0640 -g messwerk messwerk.env /etc/messwerk.env
install -m 0644 60-messwerk.rules /etc/udev/rules.d/60-messwerk.rules
install -m 0644 messwerk.service /etc/systemd/system/messwerk.service
install -m 0755 out/messwerk /usr/local/bin/messwerk

udevadm control --reload
for vendor in 0483 04b4 04b5 0925 1d50; do
  udevadm trigger --action=change --subsystem-match=usb --attr-match=idVendor=$vendor
done
udevadm settle
systemctl daemon-reload
systemctl enable -q messwerk
systemctl restart messwerk

addr=$(sed -n 's/^MESSWERK_ADDR=//p' /etc/messwerk.env)
i=0
until MESSWERK_ADDR=$addr /usr/local/bin/messwerk healthcheck >/dev/null 2>&1; do
  i=$((i + 1))
  if [ $i -ge 20 ]; then
    systemctl --no-pager status messwerk || true
    exit 1
  fi
  sleep 1
done
echo "messwerk runs on ${addr:-:8830}"
