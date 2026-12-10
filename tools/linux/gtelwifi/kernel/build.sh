#!/bin/sh
# Build TECHO5's boot image for the Galaxy Tab E (SM-T560 / SM-T561) and its kernel modules.
#
# Usage: build.sh <linux> <gtelwifi-mainline> <out>
#   <linux>              Linux v7.3.1 with gtelwifi-mainline's patches applied
#                        (github.com/denizkoekden/gtelwifi-mainline, patches/)
#   <gtelwifi-mainline>  a checkout of that repository: its buildkit/gtelwifi.config is the base
#                        configuration, buildkit/mkimage.py packs the image for sboot, and
#                        buildkit/rebootcmd.c is the initramfs's way back to recovery
#   <out>                where boot-gtelwifi.img and modules/lib/modules/<release> go
#
# Needs arm-linux-gnueabihf-gcc, clang/lld (LLVM=1, the default here), dtc, python3 and a static armhf
# busybox (BUSYBOX=, default /bin/busybox). O= is the build directory (default <out>/kout).
#
# The image is the kernel with this directory's initramfs built in (initramfs/init: mount the store,
# switch to its /init), the device tree in the dt.img sboot reads, and an empty ramdisk. It goes into the
# KERNEL partition. The modules (Wi-Fi and Bluetooth) go with it into the store's /lib/modules, where
# every slot finds them (overlay/usr/local/sbin/gtelwifi-modprobe).
set -e
K=$1 M=$2 OUT=$3
[ -d "$K" ] && [ -f "$M/buildkit/gtelwifi.config" ] && [ -n "$OUT" ] ||
	{ echo "usage: build.sh <linux> <gtelwifi-mainline> <out>" >&2; exit 1; }
HERE=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$OUT"; OUT=$(cd "$OUT" && pwd)
O=${O:-$OUT/kout}
BUSYBOX=${BUSYBOX:-/bin/busybox}
LLVM=${LLVM-1}
MAKE="make -C $K ARCH=arm CROSS_COMPILE=arm-linux-gnueabihf- O=$O ${LLVM:+LLVM=$LLVM}"

# busybox must be a static armv7 binary (ELF32, e_machine 40): the initramfs has no libraries.
[ "$(od -An -tx1 -j4 -N1 "$BUSYBOX" | tr -d ' ')" = 01 ] && [ "$(od -An -tu2 -j18 -N2 "$BUSYBOX" | tr -d ' ')" = 40 ] ||
	{ echo "$BUSYBOX is not a 32-bit arm binary" >&2; exit 1; }

W=$OUT/work; mkdir -p "$W" "$O"
arm-linux-gnueabihf-gcc -static -O2 -Wall -o "$W/rebootcmd" "$M/buildkit/rebootcmd.c"
arm-linux-gnueabihf-strip "$W/rebootcmd"
sed -e "s|@HERE@|$HERE|g" -e "s|@BUSYBOX@|$BUSYBOX|g" -e "s|@REBOOTCMD@|$W/rebootcmd|g" \
	"$HERE/initramfs.list" > "$W/initramfs.list"
cat "$M/buildkit/gtelwifi.config" "$HERE/techo5-gtelwifi.config" |
	sed "s|@INITRAMFS@|$W/initramfs.list|" > "$W/config"

$MAKE allnoconfig
"$K/scripts/kconfig/merge_config.sh" -m -O "$O" "$O/.config" "$W/config"
$MAKE olddefconfig
# merge_config only warns; fail if a requested option did not stick (the last value of an option counts)
grep -E '^CONFIG_[A-Z0-9_]+=' "$W/config" |
	awk -F= '{ v[$1] = $0; if (!($1 in o)) { o[$1] = n++; k[n - 1] = $1 } }
		END { for (i = 0; i < n; i++) print v[k[i]] }' |
	while IFS= read -r want; do
	case "$want" in
	*=n) grep -qxF "# ${want%=n} is not set" "$O/.config" || ! grep -q "^${want%=n}=" "$O/.config" ||
		{ echo "config: $want did not stick" >&2; exit 1; } ;;
	*) grep -qxF "$want" "$O/.config" || { echo "config: $want did not stick" >&2; exit 1; } ;;
	esac
done

$MAKE -j"$(nproc)" zImage dtbs modules
rm -rf "$OUT/modules"
$MAKE INSTALL_MOD_PATH="$OUT/modules" INSTALL_MOD_STRIP=1 modules_install
python3 "$M/buildkit/mkimage.py" --zimage "$O/arch/arm/boot/zImage" \
	--dtb "$O/arch/arm/boot/dts/unisoc/sc7730-samsung-gtelwifi.dtb" -o "$OUT/boot-gtelwifi.img"
cp "$O/.config" "$OUT/techo5-gtelwifi.config"
echo "== $OUT/boot-gtelwifi.img ($(cat "$O/include/config/kernel.release")), modules in $OUT/modules"
