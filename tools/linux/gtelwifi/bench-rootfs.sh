#!/bin/bash
# bench-rootfs.sh — a Galaxy Tab E slot rootfs for the bench, from a released Show rootfs.
#
#   bench-rootfs.sh -r <rootfs-<version>.tar.gz> -d <echod-arm> [-g <techo5-mesa-arm-lima.tar.gz>]
#                   [-p <techo5-gpu-arm>] -o <rootfs-gtelwifi.tar.gz>
#
# The released rootfs is the Show's (Alpine armv7, the userland and its programs). This lays this
# tree's rootfs files and the board's overlay (tools/linux/gtelwifi/overlay: device.conf,
# gtelwifi-power, gtelwifi-modprobe) over it and puts in a daemon that knows the board (-d, built from
# this tree: GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build ./cmd/echod). Until a release carries
# an arm-gtelwifi rootfs (deploy-rootfs.sh with DEVICE_OVERLAY=tools/linux/gtelwifi/overlay), this is
# how one is made. -g lays a lima Mesa (build-mesa.sh arm --lima) over the released one, which is
# panfrost's and leaves the GPU helper without a device on the board's Mali-400; -p puts in a GPU
# helper built from this tree (tools/gpu/build.sh), whose vertex shaders lima compiles correctly. Linux, as root or in a user namespace (owners are kept).
set -euo pipefail
umask 022
HERE=$(cd "$(dirname "$0")" && pwd)
LINUX=$(cd "$HERE/.." && pwd)
IN=; DAEMON=; OUT=; MESA=; GPU=
while [ $# -gt 0 ]; do
	case "$1" in
	-r) IN=$2; shift 2;;
	-d) DAEMON=$2; shift 2;;
	-o) OUT=$2; shift 2;;
	-g) MESA=$2; shift 2;;
	-p) GPU=$2; shift 2;;
	*) echo "bench-rootfs: unknown argument $1" >&2; exit 1;;
	esac
done
[ -n "$IN" ] && [ -n "$DAEMON" ] && [ -n "$OUT" ] || { echo "usage: bench-rootfs.sh -r rootfs.tar.gz -d echod-arm -o out.tar.gz" >&2; exit 1; }
# The daemon is a 32-bit arm ELF (e_machine 40).
[ "$(od -An -tx1 -j4 -N1 "$DAEMON" | tr -d ' ')" = 01 ] && [ "$(od -An -tu2 -j18 -N2 "$DAEMON" | tr -d ' ')" = 40 ] ||
	{ echo "bench-rootfs: $DAEMON is not a 32-bit arm binary" >&2; exit 1; }
W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
R=$W/root; mkdir -p "$R"
tar -xzpf "$IN" -C "$R"
[ -e "$R/etc/techo5/boot.sh" ] && [ -e "$R/usr/local/bin/techo5" ] || { echo "bench-rootfs: $IN is not a TECHO5 rootfs" >&2; exit 1; }
cp -r "$LINUX/rootfs/." "$R/"
# The shell library and the slot tools from this tree too, as mkrootfs.sh installs them.
install -m 644 "$LINUX/techo5-lib.sh" "$R/lib/techo5-lib.sh"
install -m 755 "$LINUX/slotctl" "$R/usr/local/sbin/slotctl"
install -m 755 "$LINUX/bootctl" "$R/usr/local/sbin/bootctl"
sed -i 's/\r$//' "$R/lib/techo5-lib.sh" "$R/usr/local/sbin/slotctl" "$R/usr/local/sbin/bootctl"
cp -r "$HERE/overlay/." "$R/"
# Line endings and modes as deploy-rootfs.sh leaves them: scripts executable, LF only.
for f in "$R/etc/techo5/device.conf" "$R/usr/local/sbin/gtelwifi-power" "$R/usr/local/sbin/gtelwifi-modprobe"; do
	sed -i 's/\r$//' "$f"
done
chmod 755 "$R/usr/local/sbin/gtelwifi-power" "$R/usr/local/sbin/gtelwifi-modprobe"
chmod 644 "$R/etc/techo5/device.conf"
install -m 755 "$DAEMON" "$R/usr/local/bin/techo5"
if [ -n "$MESA" ]; then
	# Listed whole before it is searched: grep -q stops at the first match, and under pipefail the tar it
	# leaves writing into a closed pipe fails the check on a good tarball.
	list=$(tar -tzf "$MESA")
	grep -q 'libgallium' <<<"$list" || { echo "bench-rootfs: $MESA is not a Mesa build" >&2; exit 1; }
	tar -xzf "$MESA" -C "$R" --no-same-owner
fi
[ -z "$GPU" ] || install -m 755 "$GPU" "$R/usr/local/bin/techo5-gpu"
was=$(cat "$R/etc/techo5-release" 2>/dev/null || true)
echo "$was; Galaxy Tab E bench: daemon $(sha256sum "$DAEMON" | cut -c1-12), ${MESA:+mesa $(basename "$MESA"), }overlay $(date -u '+%Y-%m-%dT%H:%MZ')" > "$R/etc/techo5-release"
grep -qx 'T5_BOARD=gtelwifi' "$R/etc/techo5/device.conf"
tar -C "$R" --numeric-owner -czf "$OUT" .
echo "bench-rootfs: $OUT ($(du -h "$OUT" | cut -f1))"
