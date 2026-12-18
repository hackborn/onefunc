package hub

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hackborn/onefunc/cfg"
	oferrors "github.com/hackborn/onefunc/errors"
)

// go test . -update
var (
	update = flag.Bool("update", false, "update the golden files of this test")
)

func TestMain(m *testing.M) {
	flag.Parse()
	initFactories()
	os.Exit(m.Run())
}

// ---------------------------------------------------------
// TEST-BUILD-FINISHED

// TestBuildFinished tests the BuildFinisher lifecycle.
func TestBuildFinished(t *testing.T) {
	settings := strings.ReplaceAll(settings1, "$value$", doAddseValue)
	services, err := buildServices(settings)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	if _, err := Get[*testAddedService](services, testAddedServiceName); err != nil {
		t.Fatalf("Wanted added service but got err %v", err)
	}
	if ts, err := Get[*testRemovedService](services, testRemovedServiceName); err == nil {
		t.Fatalf("Removed service should have been removed but found %v %T", ts, ts)
	}
	// The removed service is gone but it made a change
	ts, err := Get[*testService](services, testServiceName)
	if err != nil {
		t.Fatalf("Missing service: %v %v", testServiceName, err)
	}
	if ts.value != removedServiceValue {
		t.Fatalf("Built but value is %v and want %v", ts.value, removedServiceValue)
	}
}

// ---------------------------------------------------------
// TEST-BUILD-AND-GET

// TestBuildAndGet tests building the services and getting a service.
func TestBuildAndGet(t *testing.T) {
	want := "xx"
	settings := strings.ReplaceAll(settings1, "$value$", want)
	services, err := buildServices(settings)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	ts, err := Get[*testService](services, testServiceName)
	if err != nil {
		t.Fatalf("Missing service: %v %v", testServiceName, err)
	}
	if ts.value != want {
		t.Fatalf("Built but value is %v and want %v", ts.value, want)
	}
}

// ---------------------------------------------------------
// TEST-LITE

func TestLite(t *testing.T) {
	liteFunc(t, 10, func() int { return 10 })
	liteFunc(t, &ld{s: "a"}, func() *ld { return &ld{s: "a"} })
	liteFunc(t, 10, func() int { return 10 }, func() int { return 11 })
	liteFunc(t, &ld{s: "a"}, func() *ld { return &ld{s: "a"} }, func() *ld { return &ld{s: "b"} })
	liteFunc(t, 10, func() int { return 10 }, nil)
	liteFunc(t, &ld{s: "a"}, func() *ld { return &ld{s: "a"} }, nil)
	liteFunc(t, nil, ifMissingNothing)
}

func liteFunc[V any](t *testing.T, want V, ifMissings ...func() V) {
	t.Helper()

	lite := NewLite()
	haves := []V{}
	for _, ifMissing := range ifMissings {
		haves = append(haves, lite.Get(ifMissing))
	}
	for _, have := range haves {
		haveS, wantS := fmt.Sprint(have), fmt.Sprint(want)
		if haveS != wantS {
			// Printing this is unnecessary but I just wanted to
			// extra check on some data.
			full := "["
			for i, h2 := range haves {
				if i != 0 {
					full += ", "
				}
				full += fmt.Sprint(h2)
			}
			full += "]"
			t.Fatalf("Have %v but want %v\n\tall haves: %v", have, want, full)
		}
	}
}

type ld struct {
	s string
}

type nothing interface {
}

func ifMissingNothing() nothing {
	return nil
}

// ---------------------------------------------------------
// SERVICES

func buildServices(settingsStr string) (Services, error) {
	settings, err := cfg.NewSettings(cfg.WithString(settingsStr))
	oferrors.Panic(err)
	args := BuildArgs{}
	//	args.Steps = append(args.Steps, filetree.NewBuildServiceFs(settings.Subset("services/filetree"), myapp.FiletreeFrelName, fsys.FS()))
	return Build(args, settings.Subset("services"))
}

const testServiceName = "test"
const testAddedServiceName = "added"
const testRemovedServiceName = "removed"

type testService struct {
	value string
}

type testAddedService struct {
	s *testService
}

type testRemovedService struct {
	s *testService
}

func (s *testRemovedService) BuildFinished() {
	s.s.value = removedServiceValue
}

func initFactories() {
	fac := Factory{}
	fac.NewServiceFn = func(args BuildArgs, settings cfg.Settings) (any, error) {
		return &testService{value: settings.MustString("value", "")}, nil
	}
	fac.OnNewServiceFn = func(args OnNewServiceArgs) {
		if s, ok := args.Service.(*testService); ok {
			if s.value == doAddseValue {
				args.SetService(testAddedServiceName, &testAddedService{s: s})
				args.SetService(testRemovedServiceName, &testRemovedService{s: s})
			}
		}
	}
	RegisterFactory(testServiceName, fac)
}

// ---------------------------------------------------------
// CONST and VAR

const doAddseValue = "do_adds"
const removedServiceValue = "gone"

var settings1 = `{
  "services": {
    "test": {
      "value": "$value$"
    }
  }
}`
