//go:build dot && doppler

package portal

// here is whether the device has the sign-in at all: on every Dot (here_dot.go).
func here() bool { return true }

// hotspotHere is whether this device may open the hotspot: not until hostapd has been tried on its
// Wi-Fi chip (ath6kl, AR6004).
var hotspotHere = func() bool { return false }

// speaksPassword is whether the password is said rather than shown: there is no screen.
var speaksPassword = func() bool { return true }

// deviceAP is the way this device opens its access point (apWay), once it may.
func deviceAP() apWay { return apWay{iface: defaultAP} }
