//go:build !dot || !doppler

package sendspin

// paced is off: these boards have the cores to decode what arrives as it arrives.
const paced = false
