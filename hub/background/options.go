package background

import (
	"github.com/hackborn/onefunc/sync"
)

// Option used during a Run operation.
type Option func(*options)

// WithCancel allows clients to supply a cancel,
// overriding the default to generate a new one.
func WithCancel(c *sync.Cancel) Option {
	return func(b *options) {
		b.cancel = c
	}
}

func buildOptions(all ...Option) options {
	opt := options{}
	for _, o := range all {
		o(&opt)
	}
	if opt.cancel == nil {
		opt.cancel = &sync.Cancel{}
	}
	return opt
}

type options struct {
	// cancel is always valid, if one isn't supplied it will be created.
	cancel *sync.Cancel
}
