package main

import (
	"sync/atomic"
	"time"
)

// clock is the household's, which can stand on another day than the machine's and still runs. The
// reader, the bank client and the pretend banks all go by it.
type clock struct{ ahead atomic.Int64 }

func (c *clock) now() time.Time  { return time.Now().Add(time.Duration(c.ahead.Load())) }
func (c *clock) set(t time.Time) { c.ahead.Store(int64(time.Until(t))) }
