package background

import (
	"fmt"
	"sync/atomic"

	"github.com/hackborn/onefunc/hub"
)

// This file provides a menchanism for clients to add their own
// background routines to the service, managed by the service.
// This can only be done during the Open() stage of the
// service lifecycle.

// OpenerService is only available during Open(). It allows clients
// to add managed background tasks.
type OpenerService interface {
	// AddChannel adds a new channel to the background service.
	// Access it by calling RunOn with the returned ID.
	// The remoteArg and localArg will be available in the
	// remote and local args.
	AddChannel(AddChannelArgs) int
}

type AddChannelArgs struct {
	// Optional: A name used to look up the channel ID.
	Name string
	// RemoteData will be available from RemoteArgs.Get.
	// The same data is supplied to all worker threads in the channel.
	SharedRemoteData any
	// ThreadRemoteData is used to create new data for each thread.
	ThreadRemoteData []func() any
	// LocalData will be available from LocalArgs.Get.
	LocalData any
	// By default a single thread is added, but clients can request more.
	count int
}

// AddChannelStep can be used by clients to add a channel to the background Service.
func AddChannelStep(chanargs AddChannelArgs) hub.BuildStepFunc {
	return func(stepargs hub.StepArgs) error {
		bgCfg, err := hub.Get[OpenerService](stepargs.Services, OpenerName)
		if err != nil {
			return hub.WaitingErr
		}

		bgCfg.AddChannel(chanargs)
		return nil
	}
}

// ConfigService is only available during the build stage. It lets
// clients pass in data to the service.
type ConfigService interface {
	// SetRunLocalFunc replaces how the task is sent to be run
	// locally. By default, the task is queued up and executed
	// when Update() is called on the background service, but some
	// UI frameworks don't work well with this system, so you can
	// intercept this operation and handle the task yourself,
	// sending it to the main thread through whatever mechanism
	// your UI framework supports.
	SetRunLocalFunc(RunLocalFunc)
	// AddLocalData lets clients provide data that will be available
	// from LocalArgs.Get.
	AddLocalData(any)
}

type Closer interface {
	Close()
	IsClosed() bool
}

// ChannelCloser is a convenience for the most common case:
// Clients have a channel and ends when it closes.
type ChannelCloser[T any] struct {
	closed atomic.Bool
	c      chan T
}

func NewChannelCloser[T any](c chan T) *ChannelCloser[T] {
	return &ChannelCloser[T]{c: c}
}

func (c *ChannelCloser[T]) Close() {
	c.closed.Store(true)
	close(c.c)
}

func (c *ChannelCloser[T]) IsClosed() bool {
	// The closed state is used so clients don't have to
	// wait for the channel to drain before they know to
	// return. They can if they want, but most won't.
	return c.c == nil || c.closed.Load() == true
}

type openerService struct {
	s *service
}

func (s *openerService) AddChannel(args AddChannelArgs) int {
	panicService(s.s, "opener")
	return s.s.doAddChannel(args)
}

func (s *openerService) BuildFinished() {
	s.s = nil
}

type configService struct {
	s *service
}

func (s *configService) BuildFinished() {
	s.s = nil
}

func (s *configService) SetRunLocalFunc(fn RunLocalFunc) {
	panicService(s.s, "config")
	s.s.setRunLocalFunc(fn)
}

func (s *configService) AddLocalData(d any) {
	panicService(s.s, "config")
	s.s.localArgs.data = append(s.s.localArgs.data, d)
}

func panicService(s *service, name string) {
	if s == nil {
		panic(fmt.Sprintf("background %s after the build has finished", name))
	}
}
