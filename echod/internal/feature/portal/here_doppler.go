//go:build dot && doppler

package portal

// here is whether the device has the sign-in at all: on every Dot (here_dot.go).
func here() bool { return true }

// hotspotHere is whether this device may open the hotspot: it may not. Its Wi-Fi driver (ath6kl) takes
// no second interface beside the link ("interface combinations are not supported" in iw phy), and the
// sign-in needs both at once.
var hotspotHere = func() bool { return false }

// speaksPassword is whether the password is said rather than shown: there is no screen.
var speaksPassword = func() bool { return true }

// deviceAP is never used here, as no hotspot is opened.
func deviceAP() apWay { return apWay{iface: defaultAP} }
