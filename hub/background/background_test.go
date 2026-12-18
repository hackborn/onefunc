package background

import (
	"flag"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hackborn/onefunc/cfg"
	oferrors "github.com/hackborn/onefunc/errors"
	"github.com/hackborn/onefunc/sync"
)

// go test . -update
var (
	update = flag.Bool("update", false, "update the golden files of this test")
)

func TestMain(m *testing.M) {
	flag.Parse()
	os.Exit(m.Run())
}

// ---------------------------------------------------------
// TEST-GET-TASK

func TestGetTask(t *testing.T) {
	runTestGetTask[*basicRunTask](t, &basicRunTask{})
	runTestGetTask[*requiredTask](t, Required(&basicRunTask{}))
	runTestGetTask[*basicRunTask](t, Required(&basicRunTask{}))
}

func runTestGetTask[T any](t *testing.T, task Task) {
	t.Helper()

	if _, ok := getTask[T](task); !ok {
		var want T
		t.Fatalf("No task found but want type %T", want)
	}
}

// ---------------------------------------------------------
// TEST-RUN

// TestRun starts a service, sends it a task, shuts down
// the service, and checks if the task is successful.
func TestRun(t *testing.T) {
	f := func(settings string, task runTask, startFn startRunTask, opts ...Option) {
		t.Helper()

		globalSettings := newSettings(settings)
		s := newService(globalSettings.Subset("services/background"))
		if ss, ok := task.(serviceSetter); ok {
			ss.setService(s)
		}
		if startFn != nil {
			startFn(s, task)
		} else {
			s.Run(task, opts...)
		}
		doUntil(time.Millisecond*100, func() error {
			s.Update()
			return task.Error()
		})
		s.Closing(nil)

		if haveErr := task.Error(); haveErr != nil {
			t.Fatalf("err: %v", haveErr)
		}
	}
	f("", &basicRunTask{}, nil)
	// If you look at the cancel task you'll see that it only
	// verifies that the local won't get called on cancel,
	// not remote. Also it seems like the test can't really
	// fail, but still makes sure things are working.
	f("", &cancelRunTask{}, startAndCancelTask)
	f("", &streamingRunTask{neededCount: 5}, nil)
	f("", &childTask{wantValue: 22}, runChannelTask)
	f("", &basicRunTask{}, nil, WithGroup(PrivateThread))

	f(settings1, &namedChannelRunTask{want: "", wantCount: defaultWorkerCount}, nil)
	f(settings2, &namedChannelRunTask{want: "", wantCount: 2}, nil)
	f(settings3, &namedChannelRunTask{want: "", wantCount: defaultWorkerCount}, nil)
	f(settings3, &namedChannelRunTask{want: "a", wantCount: 1}, nil)
	f(settings4, &namedChannelRunTask{want: "", wantCount: 5}, nil)
	f(settings4, &namedChannelRunTask{want: "a", wantCount: 1}, nil)
	f(settings5, &namedChannelRunTask{want: "a", wantCount: 5}, nil)
	f(settings6, &namedChannelRunTask{want: "a", wantCount: 2}, nil)
	f(settings6, &namedChannelRunTask{want: "b", wantCount: 3}, nil)
}

// ---------------------------------------------------------
// RUN START

type startRunTask func(s *service, t Task)

func startAndCancelTask(s *service, t Task) {
	info := s.Run(t)
	if tc, ok := t.(cancellableSetter); ok {
		tc.setCancel(info.Cancel)
	}
}

func runChannelTask(s *service, t Task) {
	count := Count{value: 22}
	args := AddChannelArgs{SharedRemoteData: &count}
	id := s.doAddChannel(args)
	s.Run(t, WithGroup(id))
}

// ---------------------------------------------------------
// RUN TASKS

type runTask interface {
	Task
	// Check if this is in an error state. Note that this
	// needs to be thread-safe, as it is called locally
	// until the task completes.
	Error() error
}

type cancellableSetter interface {
	setCancel(*sync.Cancel)
}

type serviceSetter interface {
	setService(Service)
}

type basicRunTask struct {
	remoteCalled atomic.Bool
	localCalled  atomic.Bool
}

func (t *basicRunTask) Remote(RemoteArgs) {
	t.remoteCalled.Store(true)
}

func (t *basicRunTask) Local(LocalArgs) {
	t.localCalled.Store(true)
}

func (t *basicRunTask) Error() error {
	if t.remoteCalled.Load() == false {
		return fmt.Errorf("Remote never called")
	}
	if t.localCalled.Load() == false {
		return fmt.Errorf("Local never called")
	}
	return nil
}

type cancelRunTask struct {
	localCalled atomic.Bool
	cancel      *sync.Cancel
}

func (t *cancelRunTask) Remote(RemoteArgs) {
	if t.cancel != nil {
		t.cancel.Cancel()
	}
}

func (t *cancelRunTask) Local(LocalArgs) {
	if t.cancel != nil && !t.cancel.IsCancelled() {
		t.localCalled.Store(true)
	}
}

func (t *cancelRunTask) Error() error {
	if t.cancel == nil {
		return fmt.Errorf("Missing cancel")
	}
	if !t.cancel.IsCancelled() {
		return fmt.Errorf("Not canceled")
	}
	if t.localCalled.Load() == true {
		return fmt.Errorf("Local was called (never cancelled?)")
	}
	return nil
}

func (t *cancelRunTask) setCancel(cancel *sync.Cancel) {
	t.cancel = cancel
}

type childTask struct {
	wantValue   int
	remoteValue int
}

func (t *childTask) Remote(args RemoteArgs) {
	if count, ok := args.Get[*Count](); ok {
		t.remoteValue = count.value
	}
}

func (t *childTask) Local(LocalArgs) {
}

func (t *childTask) Error() error {
	if t.wantValue != t.remoteValue {
		return fmt.Errorf("Want %v but have %v", t.wantValue, t.remoteValue)
	}
	return nil
}

type streamingRunTask struct {
	count, neededCount int
}

func (t *streamingRunTask) Remote(args RemoteArgs) {
	for range t.neededCount {
		args.Stream(&streamingCounter{t: t})
	}
}

func (t *streamingRunTask) Local(LocalArgs) {
}

func (t *streamingRunTask) Error() error {
	if t.count != t.neededCount {
		return fmt.Errorf("Count has %v but wants %v", t.count, t.neededCount)
	}
	return nil
}

type streamingCounter struct {
	t *streamingRunTask
}

func (t *streamingCounter) Remote(args RemoteArgs) {
}

func (t *streamingCounter) Local(LocalArgs) {
	if t.t != nil {
		t.t.count++
	}
}

type namedChannelRunTask struct {
	want       string
	wantCount  int
	hasChannel bool
	hasCount   bool
	service    Service
}

func (t *namedChannelRunTask) setService(service Service) {
	t.service = service
}

func (t *namedChannelRunTask) Remote(RemoteArgs) {}

func (t *namedChannelRunTask) Local(LocalArgs) {
	if t.service != nil {
		if wg := t.service.Channel(t.want); wg >= 0 {
			t.hasChannel = true
		}
		if c := channelCount(t.service, t.want); c == t.wantCount {
			t.hasCount = true
		}
	}
}

func (t *namedChannelRunTask) Error() error {
	if t.service == nil {
		return fmt.Errorf("Missing service")
	}
	if t.hasChannel == false {
		return fmt.Errorf("Missing channel \"%v\"", t.want)
	}
	if t.hasCount == false {
		return fmt.Errorf("Missing channel count \"%v\"", t.wantCount)
	}
	return nil
}

// ---------------------------------------------------------
// TASK-ARGS

type Count struct {
	value int
}

// ---------------------------------------------------------
// WAITING

// doUntil will repeatedly run fn until it returns nil,
// unless dur is reached, at which point it will return
// the last error.
func doUntil(dur time.Duration, fn func() error) error {
	t := time.Now().Add(dur)
	for time.Now().Before(t) {
		if fn() == nil {
			return nil
		}
		time.Sleep(time.Millisecond * 1)
	}
	return fn()
}

// ---------------------------------------------------------
// EXTENSIONS

func channelCount(_s Service, name string) int {
	if s, ok := _s.(*service); ok {
		for _, c := range s.channels {
			if c.name == name {
				return c.count
			}
		}
	}
	return -1
}

// ---------------------------------------------------------
// BOILERPLATE

func newSettings(json string) cfg.Settings {
	var s cfg.Settings
	if json == "" {
		s, _ = cfg.NewSettings()
	} else {
		s2, err := cfg.NewSettings(cfg.WithString(json))
		oferrors.Panic(err)
		s = s2
	}
	return s
}

// ---------------------------------------------------------
// FIXTURES

const settings1 = `{
  "services": {
  	"background": {
    }
  }
}`

const settings2 = `{
  "services": {
  	"background": {
      "workers": 2
    }
  }
}`

const settings3 = `{
  "services": {
  	"background": {
   	  "channels": {
      	"a": {}
       }
    }
  }
}`

const settings4 = `{
  "services": {
  	"background": {
      "workers": 5,
   	  "channels": {
      	"a": {}
       }
    }
  }
}`

const settings5 = `{
  "services": {
  	"background": {
   	  "channels": {
      	"a": {"workers": 5}
       }
    }
  }
}`

const settings6 = `{
  "services": {
  	"background": {
   	  "channels": {
      	"a": {"workers": 2},
      	"b": {"workers": 3}
       }
    }
  }
}`

const settingsNamedChannelUnnamed = `{
  "services": {
  	"background": {
   	  "channels": {
      	"": {"workers": 5}
       }
    }
  }
}`
