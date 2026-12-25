package main

import "time"

// Movement is sent in sequenced QUIC datagrams. Stop immediately on modal
// entry, even between scheduled ticks; retain normal heartbeats in case
// that first packet is dropped. A delayed pre-menu packet is stale.
type inputCadence struct {
	last     time.Time
	captured bool
}

func (c *inputCadence) due(now time.Time, captured bool) bool {
	stop := captured && !c.captured
	c.captured = captured
	if !stop && now.Sub(c.last) < time.Second/30 {
		return false
	}
	c.last = now
	return true
}
