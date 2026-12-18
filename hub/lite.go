package hub

import (
	"cmp"
	"io"

	"github.com/hackborn/onefunc/sync"
)

// Lite is an alternative to the Services for clients that
// don't need the more complicated behaviour. There is no
// no build or open lifecycle, just a flat list of types.
// Note that this class is thread safe but anything
// installed on it might not be.
// There is some ideal future where there is a combined
// Services/Lite object that has the advantages of both,
// but for now they are separated.
type Lite struct {
	lock sync.Locker
	all  []any
}

func NewLite() *Lite {
	return &Lite{lock: &sync.Mutex{}}
}

// Get the supplied type, or generate it with the ifMissing
// function. If there is no type and no ifMissing function
// then the zero value of T is returned.
func (l *Lite) Get[T any](ifMissing func() T) T {
	defer sync.Lock(l.lock).Unlock()
	for _, _s := range l.all {
		if s, ok := _s.(T); ok {
			return s
		}
	}
	var t T
	if ifMissing != nil {
		t = ifMissing()
		l.all = append(l.all, t)
	}
	return t
}

// Close will be called on anyone that implements io.Closer.
func (l *Lite) Close() error {
	var err error
	for _, _s := range l.all {
		if s, ok := _s.(io.Closer); ok {
			err = cmp.Or(err, s.Close())
		}
	}
	return err
}
