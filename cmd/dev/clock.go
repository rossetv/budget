package main

import (
	"sync/atomic"
	"time"
)

// clock is the household's, which can stand on another day than the machine's and still runs unless it is
// held. The reader, the bank client and the pretend banks all go by it.
type clock struct {
	ahead atomic.Int64
	held  atomic.Pointer[time.Time]
}

func (c *clock) now() time.Time {
	if t := c.held.Load(); t != nil {
		return *t
	}
	return time.Now().Add(time.Duration(c.ahead.Load()))
}

func (c *clock) set(t time.Time) {
	c.held.Store(nil)
	c.ahead.Store(int64(time.Until(t)))
}

// hold stops the clock at t.
func (c *clock) hold(t time.Time) { c.held.Store(&t) }
