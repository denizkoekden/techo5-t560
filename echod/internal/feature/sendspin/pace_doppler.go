//go:build dot && doppler

package sendspin

// paced: the Echo 1st gen has one core, a Cortex-A8, and decoding FLAC at full speed takes all of it.
const paced = true
