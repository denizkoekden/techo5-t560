//go:build dot && doppler

package portal

// here is whether the device has the sign-in at all: on every Dot (here_dot.go).
func here() bool { return true }

// hotspotHere is whether this device may open the hotspot: it may not. Its Wi-Fi firmware offers the
// driver (ath6kl) one interface, and the sign-in needs the link and an access point at once.
var hotspotHere = func() bool { return false }

// speaksPassword is whether the password is said rather than shown: there is no screen.
var speaksPassword = func() bool { return true }

// deviceAP is never used here, as no hotspot is opened.
func deviceAP() apWay { return apWay{iface: defaultAP} }
