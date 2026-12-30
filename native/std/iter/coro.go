package iter

// Each handoff waits for the other side to yield. Closing the channel
// resumes the caller even when the sequence terminates via Goexit.
type coro struct{ turn chan struct{} }

func newcoro(run func(*coro)) *coro {
	c := &coro{make(chan struct{})}
	go func() {
		defer close(c.turn)
		<-c.turn
		run(c)
	}()
	return c
}

func coroswitch(c *coro) {
	c.turn <- struct{}{}
	<-c.turn
}

func goexit()
