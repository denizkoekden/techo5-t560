//go:build dot && doppler

package layout

// buildBoard is the Echo 1st gen whatever the unit says: its build runs on nothing else (a TI DM3725 on
// a mainline kernel, with the DSP behind the microphones and the speaker), and that kernel has no idme
// to read a product id from.
func buildBoard() (board, model, name string) {
	return boardDoppler, "Echo 1st gen (doppler)", "Echo"
}

// Cannoli is whether this is the Echo Dot 5th gen: never on this build.
func Cannoli() bool { return false }

// Brownie is whether this is the Echo Dot 4th gen: never on this build.
func Brownie() bool { return false }
