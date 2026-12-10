# TECHO5 on the Samsung Galaxy Tab E 9.6 (SM-T560 / SM-T561)

The Galaxy Tab E 9.6 is a 2015 tablet on a Unisoc SC7730SE (four Cortex-A7s at 1.3 GHz, Mali-400 MP2,
1.5 GB) with an SC2723 PMIC: an 800x1280 Novatek NT51017 panel, a Zinitix ZT7554 touch controller,
one speaker, a headphone jack and one microphone on the SC2723 codec, a BCM43430A1 for Wi-Fi and
Bluetooth, and a 5000 mAh battery on an SMB358 charger. The SM-T561 adds a 3G modem, which stays off.

It runs on my own 32-bit mainline kernel, [gtelwifi-mainline](https://github.com/denizkoekden/gtelwifi-mainline)
(Linux 7.3), which runs the Show's 32-bit userland natively. The board is `gtelwifi`, read from the
device tree (`samsung,gtelwifi`; the SM-T561's tree carries it too).

Status: **runs on an SM-T560 (bench unit).** Screen (drawn by the Mali-400 through lima when the slot carries
a lima Mesa and this tree's GPU helper, `bench-rootfs.sh -g -p`; the released rootfs's Mesa is panfrost's, and then the cores draw),
touch, microphone, speaker, Wi-Fi (WPA2), Bluetooth and the Bluetooth proxy work, and
Home Assistant adopts it as an ESPHome device. Not tried on an SM-T561. This port is written with the help of an AI assistant (Claude).

## What the profile sets

| Part | How |
| --- | --- |
| Board | `layout/gtelwifi.go`: board `gtelwifi`, name "Galaxy Tab E", model SM-T560 or SM-T561, MAC from the eMMC CID |
| Display | DRM fbdev emulation on `sprd-dispc`, 800x1280 portrait, drawn rotated like the Show 8 (landscape, 1280x800); one page, unblanked on open (`screen/gtelwifi.go`) |
| Backlight | `pwm-backlight` "backlight", 0 to 255 on the vendor curve |
| Touch | "Zinitix Capacitive TouchScreen", portrait frame turned a quarter (`touch/gtelwifi.go`); which way the tablet hangs is still to be checked |
| Speaker | card `gtelwifi`, `hw:0,0`, 48 kHz, the gtelwifi-mainline UCM values; software echo reference (`speaker/gtelwifi.go`) |
| Microphone | `hw:0,0` capture, two channels of the one microphone, read at 48 kHz (`mic/gtelwifi.go`) |
| Mute | software mute; the power key (`KEY_POWER` in gpio-keys) is the mute button, as on the Echo Spot |
| Buttons | volume up (keypad) and down (gpio-keys); Home is not used yet |
| Camera, light sensor | none yet (the cameras are on the SC7730's DCAM, a path `echod` does not know) |
| Updates | root filesystems keyed `arm-gtelwifi`; no kernel updates (no A/B in the bootloader) |

## How it is meant to boot

Nothing is repartitioned. Samsung's sboot starts the boot image in `KERNEL` and always passes
`init=/init` and its ramdisk, so the boot image carries a small initramfs that mounts `SYSTEM`
(1500 MiB, Android's system partition) read-only as the slot store and switches to its `/init`, as on
the Skylight. `userdata` holds TECHO5's data. `RECOVERY` keeps TWRP as the way back to Android.
The partitions are found by name only (`overlay/etc/techo5/device.conf`).

The Wi-Fi NVRAM and the Bluetooth patch file are the unit's own and are never published. So that
the drivers find them, brcmfmac and hci_uart are modules, loaded by `device.conf` once the slot is
root. Modules and firmware sit in the store (`/store/lib/modules/<release>`, `/store/lib/firmware`),
not in a slot: the kernel stays in KERNEL across rootfs updates, and no published rootfs may carry
the unit's files. `gtelwifi-modprobe` loads from there, for `device.conf` and for the kernel's own
requests.

## Building a bench unit

1. Kernel: `kernel/build.sh <linux> <gtelwifi-mainline> <out>` gives `boot-gtelwifi.img` and the
   modules (`modules/lib/modules/<release>`; tar them as `lib/...`).
2. Daemon: in `echod`, `GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build ./cmd/echod`.
3. Slot rootfs: `bench-rootfs.sh -r rootfs-<version>.tar.gz -d echod-arm -o rootfs-gtelwifi.tar.gz`
   (a released Show rootfs with this board's overlay and daemon).
4. Store: `mkstore.sh -b techo5-store-skylight-<version>.img.gz -r rootfs-gtelwifi.tar.gz -m modules.tar.gz
   -k <authorized_keys>|none -F <unit firmware> -o store.img`. The rescue environment is taken from a
   released store; `/init` is `init` here (the Skylight's, on SYSTEM and userdata, with no kernel
   rollback and nothing written to any other partition).

## Installing (from TWRP)

A first install goes in two steps: the boot image alone first, with Android still in SYSTEM. Its
initramfs finds no store there and restarts into recovery by itself, which shows the kernel, the
initramfs and the way back work before anything else is written. Then the store and userdata.

Only KERNEL, SYSTEM and userdata are written; RECOVERY keeps TWRP, and the bootloader, PARAM, EFS and
the partition table are never touched. With the tablet in TWRP:

    adb push boot-gtelwifi.img store.img /tmp/
    dd if=/tmp/boot-gtelwifi.img of=/dev/block/by-name/KERNEL   # or the mmcblk0p<n> named KERNEL
    dd if=/tmp/store.img of=/dev/block/by-name/SYSTEM bs=1M
    mke2fs -t ext4 -L userdata /dev/block/by-name/userdata       # Android's data is lost

Back to Android: flash a LineageOS update zip from TWRP.

## Not checked yet (needs the tablet)

- which way the tablet hangs, and so whether the touch needs `turnedOver`;
- the DRM rotation `screen/handoff.go` picks for an 800x1280 panel (270);
- the power key as mute: nothing else may act on `KEY_POWER` in the image;
- microphone and speaker levels under `echod`'s software volume curve.

## Access on the bench

The USB port carries a serial console (ACM, the root shell) and, with `USB_NCM`, an NCM network that
macOS takes without a driver: `ssh root@fe80::<tablet>%<interface>` with a key from `-k`, or the
address in `USB_NCM` once the host has one in its /24. Linux and Windows hosts also get RNDIS.

## Battery on the wall

`usr/local/sbin/gtelwifi-power` (started by `device.conf`) holds the battery at 4.0 V (about 70 %)
with USB power on. The SMB358 has no power path: the system hangs on the battery, so stopping the
charging (`charge_behaviour` = `inhibit-charge`) leaves the cell carrying the whole load, measured on
an SM-T560 at about 330 mA with the screen on and 155 mA with the backlight off, although the input
is online. That would cycle the cell all day, and a power bank would see no load and might switch
itself off. Instead the charger's float voltage is lowered (`constant_charge_voltage`, which
gtelwifi-mainline's patch 0129 makes writable) with termination off: the charger stays in constant
voltage and feeds the tablet from USB. On a kernel without that patch, the script falls back to the
old 75-80 % limit by stopping and starting the charging (the gauge's percentage is not trusted alone:
the cell voltage, 3.9-4.0 V, has to agree).

The input has to carry the load for this, about 1.3 W with the screen on. A computer's USB port does
not: the charger's input current detection settles at 500 mA there and the battery still gives
130-170 mA. The script logs when the battery keeps discharging with USB online, and powers the tablet
off cleanly below 3.5 V, with USB power or without (and at 3 % without). Whether a given power bank
carries the load, and for how long, is to be measured with that power bank. Its own charge cannot be
read (no ADC on the charger, VBUS not wired to the SoC); only whether USB power is there is logged.

## Files

- `kernel/`: `build.sh` (the boot image for the KERNEL partition plus the modules),
  `techo5-gtelwifi.config` (over gtelwifi-mainline's `buildkit/gtelwifi.config`), `initramfs/init`
  (mount the store named SYSTEM read-only, switch to its `/init`; without one, restart into recovery).
- `overlay/`: the board's `device.conf`, `gtelwifi-power` and `gtelwifi-modprobe`.
- `init`: the store's `/init`; `mkstore.sh`: the store image; `bench-rootfs.sh`: a slot rootfs from a
  released one.
