//go:build doppler

package streaming

// interpolation is shairport-sync's own choice for slow processors: with soxr it and the rest of the
// daemon need more than the Echo 1st gen's single Cortex-A8 has, and AirPlay stutters.
const interpolation = "vernier"
