//go:build !doppler

package streaming

// interpolation is how shairport-sync adds and drops samples to stay in step with the sender.
const interpolation = "soxr"
