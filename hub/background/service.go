package background

import (
	"slices"

	"github.com/hackborn/onefunc/cfg"
	"github.com/hackborn/onefunc/hub"
	"github.com/hackborn/onefunc/sync"
)

func newService(settings cfg.Settings) *service {
	s := &service{l: &sync.Mutex{},
		startUpdateFn: defaultUpdateFunc,
		endUpdateFn:   defaultUpdateFunc,
		runTaskFn:     defaultRunLocalFunc,
	}
	s.streamingFn = s.pushStreaming
	// Default 0-block
	s.doAddChannel(AddChannelArgs{count: int(settings.MustInt64("workers", defaultWorkerCount))})
	// Named channels
	for name, v := range settings.All("channels") {
		workers := v.MustInt64("workers", 0)
		s.doAddChannel(AddChannelArgs{Name: name, count: int(workers)})
	}

	if settings.MustBool("debug/log", false) {
		timer := &debugTimer{}
		s.startUpdateFn = timer.startUpdate
		s.endUpdateFn = timer.endUpdate
		s.runTaskFn = timer.runLocal
	}
	return s
}

type service struct {
	// There is always a channel 0, and it is always the
	// main channel.
	channels     []channel
	wg           sync.WaitGroup
	required     []*requiredTask
	localHandled []RunningTask
	// localArgs stores any client data. Ideally it is only accessed
	// in the main thread, but in practice some UI libraries force access
	// in worker threads, so this is immutable after service construction,
	// and any data should be thread-safe.
	localArgs LocalArgs
	// runLocalFn allows clients to replace how the task is run
	// locally. If nil, the task is sent to the main thread and
	// Local() is called in the Update(). If not nil, this function
	// is called in the worker thread that handled the remote, and
	// the task is NOT sent to the main thread. This is here because
	// some libraries have their own method for running in the main
	// thread and discourage the existence of an Update() loop.
	runLocalFn RunLocalFunc
	// streamingFn is used to run the local func when doing streaming.
	streamingFn taskHandlerFunc

	l         sync.Locker
	handled   []RunningTask
	streaming []RunningTask

	// Debug support. So hacky. Wish I could cleanly separate it.
	startUpdateFn updateFunc
	endUpdateFn   updateFunc
	runTaskFn     RunLocalFunc
}

// Closing shuts down before the official Close(), because
// other services might rely on the background service.
func (s *service) Closing(hub.Services) {
	for _, channel := range s.channels {
		channel.closer.Close()
	}
	s.wg.Wait()
	s.runRequired(s.required)
}

func (s *service) doAddChannel(args AddChannelArgs) int {
	id := len(s.channels)
	count := max(minWorkerCount, min(maxWorkerCount, args.count))
	c := channel{name: args.Name,
		c:         make(chan RunningTask, 512),
		count:     count,
		localArgs: args.LocalData,
	}
	c.closer = NewChannelCloser[RunningTask](c.c)
	s.channels = append(s.channels, c)
	for range count {
		s.wg.Go(func() {
			data := []any{}
			if args.SharedRemoteData != nil {
				data = append(data, args.SharedRemoteData)
			}
			for _, tdfn := range args.ThreadRemoteData {
				if td := tdfn(); td != nil {
					data = append(data, td)
				}
			}

			s.loop(c.c, c.closer, data)
		})
	}
	return id
}

func (s *service) Run(task Task, options ...Option) TaskInfo {
	opts := buildOptions(options...)
	// Required will be applied to everything wrapped by
	// the required; if the required is wrapped in something,
	// the parent gets lost. This is sorta weird, and points
	// to required being a flag, but that also has issues to
	// unwind, since required tracks state.
	if r, ok := getTask[*requiredTask](task); ok {
		s.required = append(s.required, r)
	}
	info := TaskInfo{Cancel: opts.cancel}
	channel := s.channels[0]
	channel.c <- RunningTask{task: task,
		cancel: sync.Cancelers(info.Cancel, channel.canceler),
	}
	return info
}

func (s *service) RunOn(task Task, workerGroup int, options ...Option) TaskInfo {
	if workerGroup < 0 || workerGroup >= len(s.channels) {
		return s.Run(task, options...)
	}

	opts := buildOptions(options...)

	// Required will be applied to everything wrapped by
	// the required; if the required is wrapped in something,
	// the parent gets lost. This is sorta weird, and points
	// to required being a flag, but that also has issues to
	// unwind, since required tracks state.
	if r, ok := getTask[*requiredTask](task); ok {
		s.required = append(s.required, r)
	}
	info := TaskInfo{Cancel: opts.cancel}
	channel := s.channels[workerGroup]
	channel.c <- RunningTask{task: task,
		cancel: sync.Cancelers(info.Cancel, channel.canceler),
	}
	return info
}

func (s *service) Channel(name string) int {
	for i, c := range s.channels {
		if c.name == name {
			return i
		}
	}
	return -1
}

func (s *service) Update() {
	s.startUpdateFn()
	s.updateStreaming()
	s.localHandled = s.popHandled(s.localHandled)
	if len(s.localHandled) < 1 {
		s.endUpdateFn()
		return
	}
	for _, t := range s.localHandled {
		if !t.IsCancelled() {
			s.runTaskFn(t.task, s.localArgs)
		}
	}
	s.required = slices.DeleteFunc(s.required, func(t *requiredTask) bool {
		return t.localDone.Load() == true
	})
	s.endUpdateFn()
}

func (s *service) runRequired(tasks []*requiredTask) {
	// Requireds don't support streaming.
	// (and apparently cancelling, though they should,
	// although you could make the argument that defeats
	// being required)
	args := RemoteArgs{}
	for _, t := range tasks {
		if t.remoteDone.Load() == false {
			t.Remote(args)
		}
		if t.localDone.Load() == false {
			t.Local(s.localArgs)
		}
	}
}

func (s *service) setRunLocalFunc(fn RunLocalFunc) {
	s.runLocalFn = fn
	// Also need to replace the streaming func.
	s.streamingFn = func(t RunningTask) {
		if !t.IsCancelled() {
			fn(t.task, s.localArgs)
		}
	}
}

func (s *service) loop(c <-chan RunningTask, closer Closer, remoteData []any) {
	// Per-thread arg params
	args := RemoteArgs{streamingFn: s.streamingFn, data: remoteData}

	for {
		task, more := <-c
		if !more {
			return
		}
		if !task.IsCancelled() {
			args.cancel = task.cancel
			task.task.Remote(args)
		}
		if !task.IsCancelled() {
			if s.runLocalFn == nil {
				s.pushHandled(task)
			} else {
				s.runLocalFn(task.task, s.localArgs)
			}
		}

		if closer.IsClosed() {
			return
		}
	}
}

func (s *service) updateStreaming() {
	s.localHandled = s.popStreaming(s.localHandled)
	for _, te := range s.localHandled {
		if !te.IsCancelled() {
			s.runTaskFn(te.task, s.localArgs)
		}
	}
}

func (s *service) pushHandled(t RunningTask) {
	defer sync.Lock(s.l).Unlock()
	s.handled = append(s.handled, t)
}

func (s *service) popHandled(replace []RunningTask) []RunningTask {
	replace = replace[:0]
	defer sync.Lock(s.l).Unlock()
	replace, s.handled = s.handled, replace
	return replace
}

func (s *service) pushStreaming(t RunningTask) {
	defer sync.Lock(s.l).Unlock()
	s.streaming = append(s.streaming, t)
}

func (s *service) popStreaming(replace []RunningTask) []RunningTask {
	replace = replace[:0]
	defer sync.Lock(s.l).Unlock()
	replace, s.streaming = s.streaming, replace
	return replace
}

// ---------------------------------------------------------
// CHANNELS

type channel struct {
	name string
	c    chan RunningTask
	// TODO: I think this isn't actually used? I don't think
	// it makes it to the actual localargs?
	localArgs any
	closer    Closer
	canceler  sync.Canceler

	// count is the number of requested workers. Only used by the tests.
	count int
}

// ---------------------------------------------------------
// CANCELING

type closeCanceler struct {
	closer Closer
}

func (w *closeCanceler) IsCancelled() bool {
	return w.closer.IsClosed()
}

// ---------------------------------------------------------
// STREAMING

type taskHandlerFunc func(RunningTask)

// ---------------------------------------------------------
// CONST and VAR

const minWorkerCount = 1
const maxWorkerCount = 20
const defaultWorkerCount = 4
