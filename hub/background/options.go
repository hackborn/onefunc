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

// WithGroup allows clients to run tasks on a selected
// worker or collection of workers. Channels must be
// created at startup by clients.
// You can also supply a value of PrivateThread and
// the task will run in its own thread which ends on
// task completion.
func WithGroup(id int) Option {
	return func(b *options) {
		b.group = id
	}
}

// Convenience
var WithPrivate = WithGroup(PrivateThread)

const PrivateThread int = -1

func buildOptions(all ...Option) options {
	opt := options{}
	for _, o := range all {
		if o != nil {
			o(&opt)
		}
	}
	if opt.cancel == nil {
		opt.cancel = &sync.Cancel{}
	}
	return opt
}

type options struct {
	// cancel is always valid, if one isn't supplied it will be created.
	cancel *sync.Cancel
	// group is the group of workers to run the task on. 0 is the default,
	// otherwise clients need to configure available channels.
	group int
}
