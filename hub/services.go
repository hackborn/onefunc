package hub

import (
	"cmp"
	"fmt"
	"io"
	"iter"
	"slices"

	"github.com/hackborn/onefunc/hub/internal/dep"
)

type Services interface {
	All() iter.Seq2[string, any]
	Close() error
	// get answers the service at the name.
	// This seals the interface, which is unnecessary, but
	// there's also currently no reason for clients to
	// implement it, so I do it to keep the namespace cleaner.
	get(name string) (any, bool)
}

func Get[T any](_s Services, name string) (T, error) {
	if s, ok := _s.get(name); !ok {
		var t T
		return t, fmt.Errorf("No service named %v", name)
	} else if service, ok := s.(T); !ok {
		var t T
		return t, fmt.Errorf("Service named %v is wrong type %T", name, s)
	} else {
		return service, nil
	}
}

// GetUpdaters answers an updater composed of any services
// that implement Update().
func GetUpdaters(s Services) (Updater, bool) {
	upd := []Updater{}
	for _, it := range All[Updater](s) {
		upd = append(upd, it)
	}
	switch len(upd) {
	case 0:
		return nil, false
	case 1:
		return upd[0], true
	default:
		return &compositeUpdater{upd: upd}, true
	}
}

// MustGetUpdaters will answer a null update service
// if there are no updaters.
func MustGetUpdaters(s Services) Updater {
	if upd, ok := GetUpdaters(s); ok {
		return upd
	} else {
		return &emptyUpdater{}
	}
}

func All[T any](all Services) iter.Seq2[string, T] {
	return func(yield func(string, T) bool) {
		for k, v := range all.All() {
			if s, ok := v.(T); ok {
				if !yield(k, s) {
					return
				}
			}
		}
	}
}

type _services struct {
	all map[string]serviceEntry
}

func (s *_services) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for k, v := range s.all {
			if !yield(k, v.service) {
				return
			}
		}
	}
}

func (s *_services) get(name string) (any, bool) {
	if e, ok := s.all[name]; ok {
		return e.service, true
	}
	return nil, false
}

func (s *_services) deleteFunc(fn func(name string, service any) bool) {
	for k, v := range s.all {
		if fn(k, v.service) {
			delete(s.all, k)
		}
	}
}

func (s *_services) Close() error {
	close := make([]closeEntry, 0, len(s.all))
	for name, a := range s.all {
		closing, _ := a.service.(Closing)
		closer, _ := a.service.(io.Closer)
		close = append(close, closeEntry{name: name,
			dependencies: a.depedencies,
			closing:      closing,
			closer:       closer,
			order:        a.closingOrder})
	}
	// Ignore the error. It should panic in dev, log in
	// production, but not sure the best way to handle that.
	close, _ = dep.Sort(close)
	// Reverse, because the whole point is to do our work
	// before anyone we depend on.
	slices.Reverse(close)

	// Give everyone a chance to perform a pre-Close
	// while all the services are running.
	for _, e := range close {
		if e.closing != nil {
			e.closing.Closing(s)
		}
	}
	// Close on all interested services.
	var err error
	for _, e := range close {
		if e.closer != nil {
			err = cmp.Or(err, e.closer.Close())
		}
	}

	return err
}

func (a *_services) moveTo(key string, b *_services) {
	if s, ok := a.all[key]; ok {
		delete(a.all, key)
		b.all[key] = s
	}
}

func (a *_services) print() {
	for k, s := range a.All() {
		fmt.Printf("Service %s %T\n", k, s)
	}
}

func newServices() *_services {
	all := make(map[string]serviceEntry)
	return &_services{all: all}
}

type serviceEntry struct {
	service      any
	depedencies  []string
	closingOrder int
}

type closeEntry struct {
	name         string
	dependencies []string
	closing      Closing
	closer       io.Closer
	order        int
}

func (e closeEntry) Name() string {
	return e.name
}

func (e closeEntry) Dependencies() []string {
	return e.dependencies
}
