#!/bin/bash
# mkstore.sh — the slot store for the Galaxy Tab E (SM-T560 / SM-T561), written into Android's SYSTEM
# partition: a store whose root is also the rescue environment, which the boot image's initramfs
# switches to (tools/linux/gtelwifi/kernel/initramfs/init).
#
#   mkstore.sh -b <base store image[.gz]> -r <rootfs.tar.gz> -m <modules.tar.gz> -k <authorized_keys>|none
#              -o <store.img> [-F <unit firmware>] [-w <workdir>] [-s <slot a state>]
#
# A bench build. The rescue environment (Alpine armv7 with dropbear, wpa_supplicant 2.9, iw, e2fsprogs,
# busybox.static, slotctl, techo5-lib.sh) is the same on every board, so it is taken from a released
# store image (-b, e.g. techo5-store-skylight-<version>.img.gz) instead of being installed again; only
# what is the board's is replaced:
#
#   /init                 tools/linux/gtelwifi/init
#   /.techo5-store        board=gtelwifi: slotctl installs only a Galaxy Tab E rootfs into a slot
#   /usr/local/sbin/gtelwifi-modprobe   loads the kernel's modules from the store
#   /lib/modules/<rel>    -m: the modules of the kernel in KERNEL (kernel/build.sh), Wi-Fi and Bluetooth
#   /lib/firmware/brcm    -F <dir>: Wi-Fi and Bluetooth firmware, under the names the drivers ask for:
#                         brcmfmac43430-sdio.bin (Cypress, linux-firmware), brcmfmac43430-sdio.clm_blob,
#                         brcmfmac43430-sdio.samsung,gtelwifi.txt (the unit's NVRAM) and BCM43430A1.hcd
#                         (the Bluetooth patch). The last two are the unit's, from its stock system, so a
#                         store carrying them is for that unit only, never published.
#   /root/.ssh/authorized_keys   -k: the rescue's and the slot's bench SSH keys; none for anyone else
#   /active, /slots/a (<rootfs.tar.gz>), /slots/a.state
#
# <rootfs.tar.gz> is a slot root filesystem whose etc/techo5/device.conf says T5_BOARD=gtelwifi
# (tools/linux/deploy-rootfs.sh with DEVICE_OVERLAY=tools/linux/gtelwifi/overlay).
#
# Linux, as root or in a user namespace, with e2fsprogs. The image is as small as its contents; the
# first boot grows it to fill SYSTEM (slotctl grow, from /init).
set -euo pipefail
umask 022
HERE=$(cd "$(dirname "$0")" && pwd)
LINUX=$(cd "$HERE/.." && pwd)
BASE=; ROOTFS=; MODULES=; KEYS=; OUT=; UNITFW=; WORK=${TMPDIR:-/tmp}/techo5-gtelwifi-store; STATE=good
while [ $# -gt 0 ]; do
	case "$1" in
	-b) BASE=$2; shift 2;;
	-r) ROOTFS=$2; shift 2;;
	-m) MODULES=$2; shift 2;;
	-k) KEYS=$2; shift 2;;
	-o) OUT=$2; shift 2;;
	-F) UNITFW=$2; shift 2;;
	-w) WORK=$2; shift 2;;
	-s) STATE=$2; shift 2;;
	*) echo "mkstore: unknown argument $1" >&2; exit 1;;
	esac
done
[ -n "$BASE" ] && [ -n "$ROOTFS" ] && [ -n "$MODULES" ] && [ -n "$KEYS" ] && [ -n "$OUT" ] || {
	echo "usage: mkstore.sh -b base-store.img[.gz] -r rootfs.tar.gz -m modules.tar.gz -k authorized_keys|none -o store.img [-F unit-firmware] [-w workdir] [-s good|'trial N']" >&2; exit 1; }
case "$STATE" in good|"trial "[0-9]) ;; *) echo "mkstore: slot state must be good or 'trial N'" >&2; exit 1;; esac
if [ "$KEYS" != none ]; then
	grep -q '^ssh-' "$KEYS" || { echo "mkstore: $KEYS holds no public key" >&2; exit 1; }
	! grep -q 'PRIVATE KEY' "$KEYS" || { echo "mkstore: $KEYS is a private key" >&2; exit 1; }
	echo "mkstore: warning: this store carries SSH keys, accepted on every interface: bench units only" >&2
fi
say() { echo "mkstore: $*"; }

R=$WORK/root
rm -rf "$WORK"; mkdir -p "$R"
say "rescue environment from $(basename "$BASE")"
img=$BASE
case "$BASE" in *.gz) img=$WORK/base.img; gzip -dc "$BASE" > "$img";; esac
debugfs -R "rdump / $R" "$img" >/dev/null 2>&1
[ -x "$R/bin/busybox.static" ] && [ -x "$R/usr/local/sbin/slotctl" ] && [ -r "$R/lib/techo5-lib.sh" ] ||
	{ echo "mkstore: $BASE is not a TECHO5 store" >&2; exit 1; }
rm -rf "$R/slots" "$R/active" "$R/lost+found" "$R/lib/firmware/brcm" "$R/lib/modules"
rm -f "$R/.techo5-store" "$R/etc/techo5-store-release"
[ "$img" = "$BASE" ] || rm -f "$img"

say "board files"
lf() { sed 's/\r$//' "$1" > "$2"; chmod "$3" "$2"; }
lf "$HERE/init" "$R/init" 755
lf "$HERE/overlay/usr/local/sbin/gtelwifi-modprobe" "$R/usr/local/sbin/gtelwifi-modprobe" 755
# slotctl and the shell library from this tree, as the slots have them
lf "$LINUX/slotctl" "$R/usr/local/sbin/slotctl" 755
lf "$LINUX/bootctl" "$R/usr/local/sbin/bootctl" 755
lf "$LINUX/techo5-lib.sh" "$R/lib/techo5-lib.sh" 644
echo board=gtelwifi > "$R/.techo5-store"
# The rescue's login banner names the board it came from.
[ -f "$R/etc/profile.d/techo5-rescue.sh" ] &&
	sed -i -e 's/Skylight Calendar 15/Galaxy Tab E/g' -e 's/Skylight store root/Galaxy Tab E store root/g' "$R/etc/profile.d/techo5-rescue.sh"
tar -xzf "$MODULES" -C "$R"
ls "$R"/lib/modules/*/modules.dep >/dev/null 2>&1 || { echo "mkstore: $MODULES has no lib/modules/<release>/modules.dep" >&2; exit 1; }
if [ -n "$UNITFW" ]; then
	say "Wi-Fi and Bluetooth firmware from $UNITFW"
	for f in brcmfmac43430-sdio.bin brcmfmac43430-sdio.clm_blob 'brcmfmac43430-sdio.samsung,gtelwifi.txt' BCM43430A1.hcd; do
		install -D -m 644 "$UNITFW/$f" "$R/lib/firmware/brcm/$f"
	done
fi
install -d -m 700 "$R/root" "$R/root/.ssh"
if [ "$KEYS" = none ]; then
	: > "$R/root/.ssh/authorized_keys"
else
	grep '^ssh-' "$KEYS" | sed 's/\r$//' > "$R/root/.ssh/authorized_keys"
fi
chmod 600 "$R/root/.ssh/authorized_keys"
install -d "$R/proc" "$R/sys" "$R/dev" "$R/run" "$R/data" "$R/userdata" "$R/newroot"
install -d -m 1777 "$R/tmp"

say "store: slot a from $(basename "$ROOTFS"), $STATE"
install -d "$R/slots/a"
tar -xzf "$ROOTFS" -C "$R/slots/a"
for f in sbin/init usr/local/bin/techo5 etc/techo5/boot.sh etc/inittab store; do
	[ -e "$R/slots/a/$f" ] || [ -L "$R/slots/a/$f" ] || { echo "mkstore: not a techo5 rootfs: $f missing" >&2; exit 1; }
done
grep -qx 'T5_BOARD=gtelwifi' "$R/slots/a/etc/techo5/device.conf" 2>/dev/null ||
	{ echo "mkstore: the rootfs has no Galaxy Tab E device.conf (DEVICE_OVERLAY=tools/linux/gtelwifi/overlay)" >&2; exit 1; }
printf '%s\n' "$STATE" > "$R/slots/a.state"
echo a > "$R/active"
echo "Galaxy Tab E store built $(date -u '+%Y-%m-%dT%H:%MZ'); slot a: $(cat "$R/slots/a/etc/techo5-release" 2>/dev/null)" > "$R/etc/techo5-store-release"
rm -rf "$R/dev" && install -d "$R/dev"

used=$(du -s --block-size=1M "$R" | cut -f1)
files=$(find "$R" | wc -l)
size=$(( (used * 115 / 100 + 64 + 3) / 4 * 4 ))
inodes=$(( files * 13 / 10 + 4096 ))
say "contents ${used} MiB, $files entries; filesystem ${size} MiB, $inodes inodes"
[ "$size" -le 1500 ] || { echo "mkstore: ${size} MiB does not fit SYSTEM (1500 MiB)" >&2; exit 1; }
mkdir -p "$(dirname "$OUT")"
rm -f "$OUT"
mke2fs -q -t ext4 -b 4096 -I 256 -N "$inodes" -L techo5-store -m 0 \
	-O none,ext_attr,resize_inode,dir_index,filetype,extent,sparse_super,large_file,huge_file,uninit_bg,dir_nlink,extra_isize \
	-E root_owner=0:0 -d "$R" "$OUT" "${size}M"
printf 'cd /dev
mknod console c 5 1
mknod null c 1 3
mknod kmsg c 1 11
sif console mode 020600
sif null mode 020666
sif kmsg mode 020600
' > "$WORK/devnodes"
debugfs -w -f "$WORK/devnodes" "$OUT" >/dev/null 2>&1
debugfs -R "ls -l /dev" "$OUT" 2>/dev/null | grep -q kmsg || { echo "mkstore: device nodes missing" >&2; exit 1; }
e2fsck -fn "$OUT" >/dev/null
say "fsck clean; $OUT: $(du -h --apparent-size "$OUT" | cut -f1)"
rm -rf "$WORK"
