//go:build dot && doppler

package config

// DefaultCancel is off on the Echo 1st gen, which runs no canceller of the daemon's
// (hardware/mic/device_doppler.go): off, a turn keeps its wake sound out of what it sends.
const DefaultCancel = false
