//go:build !dot && !panel

package touch

// The Galaxy Tab E has the Show 8's arrangement: an 800 by 1280 portrait panel in a device that
// stands landscape here. Its Zinitix ZT7554 ("Zinitix Capacitive TouchScreen", the mainline zinitix
// driver) reports the panel's portrait frame, 0 to 799 across and 0 to 1279 down (touchscreen-size in
// the device tree), so toFrame turns it a quarter as it does the Show 8's. Start (source_evdev.go)
// finds it by that name.
//
// Which way round the tablet hangs (Home button left or right) is not settled yet: should the picture
// come out half a turn from the touch, turnedOver is the switch, as on the ThinkSmart View.
const gtelwifiTouchName = "Zinitix Capacitive TouchScreen"
