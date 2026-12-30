package runtime

import "unsafe"

func startEvents() bool
func readEvents(p **byte) int

// StartTrace starts the scheduler's binary execution trace.
func StartTrace() error {
	if !startEvents() {
		return errorString("runtime: tracing is already enabled")
	}
	return nil
}

// ReadTrace returns one packet, valid until the reader asks for the next one.
func ReadTrace() []byte {
	var p *byte
	n := readEvents(&p)
	return unsafe.Slice(p, n)
}

// StopTrace waits for the reader to consume the final generation.
func StopTrace()
