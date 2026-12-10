# TECHO5 on the Samsung Galaxy Tab E 9.6 (SM-T560 / SM-T561)

The Galaxy Tab E 9.6 is a 2015 tablet on a Unisoc SC7730SE (four Cortex-A7s at 1.3 GHz, Mali-400 MP2,
1.5 GB) with an SC2723 PMIC: an 800x1280 Novatek NT51017 panel, a Zinitix ZT7554 touch controller,
one speaker, a headphone jack and one microphone on the SC2723 codec, a BCM43430A1 for Wi-Fi and
Bluetooth, and a 5000 mAh battery on an SMB358 charger. The SM-T561 adds a 3G modem, which stays off.

It runs on my own 32-bit mainline kernel, [gtelwifi-mainline](https://github.com/denizkoekden/gtelwifi-mainline)
(Linux 7.3), which runs the Show's 32-bit userland natively. The board is `gtelwifi`, read from the
device tree (`samsung,gtelwifi`; the SM-T561's tree carries it too).

Status: **not booted yet.** `echod` knows the board and the boot image builds; the store's `/init`,
the store image and the installer are still to come. This port is written with the help of an AI assistant (Claude).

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

The store's own `/init` (`tools/linux/gtelwifi/init`, picking a slot as on the Skylight) and the store
image are still to be written.

## Not checked yet (needs the tablet)

- which way the tablet hangs, and so whether the touch needs `turnedOver`;
- the DRM rotation `screen/handoff.go` picks for an 800x1280 panel (270);
- the power key as mute: nothing else may act on `KEY_POWER` in the image;
- microphone and speaker levels under `echod`'s software volume curve.

## Battery on the wall

`usr/local/sbin/gtelwifi-power` (started by `device.conf`) keeps the battery between 75 and 80 %
through the SMB358's `charge_behaviour` (`inhibit-charge` stops charging; on an SM-T560 the charger
then reports "Not charging" and the tablet stays up on USB). The gauge's percentage is not trusted
alone: charging stops only when the percentage and the cell voltage (4.0 V) both say full, and starts
when either is low (75 %, 3.9 V). Without USB power it powers the tablet off cleanly at 3 % or below
3.5 V. Whether a power bank carries the whole load with charging stopped, and how long it lasts, is
still to be measured. The power bank's own charge cannot be read (no ADC on the charger, VBUS not
wired to the SoC); only whether USB power is there is logged.

## Files

- `kernel/`: `build.sh` (the boot image for the KERNEL partition plus the modules),
  `techo5-gtelwifi.config` (over gtelwifi-mainline's `buildkit/gtelwifi.config`), `initramfs/init`
  (mount the store named SYSTEM read-only, switch to its `/init`; without one, restart into recovery).
- `overlay/`: the board's `device.conf`, `gtelwifi-power` and `gtelwifi-modprobe`.
