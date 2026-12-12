//go:build dot && doppler

package update

// archSuffix marks the Echo 1st gen's builds: a release without any offers this device nothing rather
// than another board's (Manifest.Serves).
const archSuffix = "-doppler"

// rootfsArch is the key this device's root filesystem is published under: arm-doppler.
func rootfsArch() string { return arch }
