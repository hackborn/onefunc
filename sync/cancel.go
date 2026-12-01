package sync

import (
	"sync/atomic"
)

// Cancel is a simple thread-safe cancel state. It
// just wraps an atomic.Bool, providing a domain-specific
// syntax for clients that want it.
type Cancel struct {
	b atomic.Bool
}

func (c *Cancel) Cancel() {
	c.b.Store(true)
}

func (c *Cancel) IsCancelled() bool {
	return c.b.Load() == true
}

// Canceler is used to check if a Cancel has been cancelled.
type Canceler interface {
	IsCancelled() bool
}

// Cancelers is used to combine multiple Cancelers.
// If anyone is canceled, the entire chain is canceled.
func Cancelers(all ...Canceler) Canceler {
	return &cancelerChain{all: all}
}

type cancelerChain struct {
	all []Canceler
}

func (c *cancelerChain) IsCancelled() bool {
	for _, it := range c.all {
		if it != nil && it.IsCancelled() {
			return true
		}
	}
	return false
}
