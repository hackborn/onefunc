package cfg

import (
	"cmp"
	"embed"
	"fmt"
	"os"
	"path"
	"reflect"
	"slices"
	"sort"
	"testing"

	oferrors "github.com/hackborn/onefunc/errors"
	"github.com/hackborn/onefunc/jacl"
	"github.com/hackborn/onefunc/math/geo"
)

func TestMain(m *testing.M) {
	setupTests()
	code := m.Run()
	os.Exit(code)
}

// ---------------------------------------------------------
// TEST-ADD

// TestAdd tests adding to a Settings.
func TestAdd(t *testing.T) {
	f := func(src Settings, want Settings, items ...any) {
		t.Helper()

		for i := 1; i < len(items); i += 2 {
			if key, ok := items[i-1].(string); ok && items[i] != nil {
				var err error
				src, err = Add(src, key, items[i])
				oferrors.Panic(err)
			}
		}
		haveStr, wantStr := fmt.Sprintf("%v", src.t), fmt.Sprintf("%v", want.t)
		if haveStr != wantStr {
			t.Fatalf("has\n\t%v\nbut wants\n\t%v", haveStr, wantStr)
		}
	}
	f(addSettingsA, addSettingsB, "b", "isa")
	f(addSettingsA, addSettingsC, "b", 10)
}

var addSettingsA = Settings{t: map[string]any{
	"name": "a",
},
}

var addSettingsB = Settings{t: map[string]any{
	"name": "a",
	"b":    "isa",
},
}

var addSettingsC = Settings{t: map[string]any{
	"name": "a",
	"b":    10,
},
}

// ---------------------------------------------------------
// TEST-SET

// TestSet tests setting via the Set option.
func TestSet(t *testing.T) {
	f := func(want string, fns ...SetFunc) {
		t.Helper()

		opts := []Option{}
		for _, fn := range fns {
			opts = append(opts, Set(fn))
		}
		have, err := NewSettings(opts...)
		oferrors.Panic(err)

		haveStr, wantStr := fmt.Sprintf("%v", have.t), fmt.Sprintf("%v", mustLoad(want).t)
		if haveStr != wantStr {
			t.Fatalf("has\n\t%v\nbut wants\n\t%v", haveStr, wantStr)
		}
	}
	f("set_a", setA)
	f("set_a_b", setA, setB)
}

func setA(s Setter) error {
	err := s.Set("a", 1)
	err = cmp.Or(err, s.Set("b/c", 2))
	err = cmp.Or(err, s.Set("d/e/f", 3))
	return err
}

func setB(s Setter) error {
	err := s.Set("name", "vail")
	return err
}

func setC(s Setter) error {
	return s.Set("c/c", 1)
}

// ---------------------------------------------------------
// TEST-GET

// TestGet tests getting via Get.
func TestGet(t *testing.T) {
	f := func(get getFunc, fns ...SetFunc) {
		t.Helper()

		opts := []Option{}
		for _, fn := range fns {
			opts = append(opts, Set(fn))
		}
		have, err := NewSettings(opts...)
		oferrors.Panic(err)

		if err := get(have); err != nil {
			t.Fatalf("Get failed (%v) for settings %v", err, fmt.Sprintf("%v", have.t))
		}
	}
	f(getA_1, setA)
	f(getA_2, setA)
	f(getB_1, setB)
	f(getC_1, setC)
	f(getC_2, setC)
}

type getFunc func(s Settings) error

func getA_1(s Settings) error {
	return getA_int("a", s)
}

func getA_2(s Settings) error {
	return getA_int("d/e/f", s)
}

func getA_int(path string, s Settings) error {
	if _, ok := s.Get[int](path); ok {
		return nil
	}

	if v, ok := s.Get[any](path); ok {
		return fmt.Errorf("Type for %v is %T", path, v)
	} else {
		return fmt.Errorf("Missing %v", path)
	}
}

func getB_1(s Settings) error {
	if _, ok := s.Get[string]("name"); !ok {
		return fmt.Errorf("Missing name")
	}
	return nil
}

func getC_1(s Settings) error {
	// Check that the iterating correctly idenfies the end.
	if err := getA_int("c", s); err == nil {
		return fmt.Errorf("Should not have found c")
	} else {
		return nil
	}
}

func getC_2(s Settings) error {
	// Check that the iterating correctly idenfies the end.
	return getA_int("c/c", s)
}

// ---------------------------------------------------------
// TEST-ALL...

// TestAllKeys tests getting the keys via All.
func TestAllKeys(t *testing.T) {
	f := func(fix, path string, want string) {
		t.Helper()

		s, err := NewSettings(WithString(fix))
		oferrors.Panic(err)
		have := []string{}
		for k, _ := range s.All(path) {
			have = append(have, k)
		}
		slices.Sort(have)
		wantS, haveS := fmt.Sprint(want), fmt.Sprint(have)
		if haveS != wantS {
			t.Fatalf("Have\n\t%v\nbut want\n\t%v", haveS, wantS)
		}
	}
	// Note that results will be sorted.
	f(fixture1, "", "[all]")
	f(fixture1, "all", "[a b]")
}

// TestAllValues tests getting the values via All.
func TestAllValues(t *testing.T) {
	f := func(fix, path string, want string) {
		t.Helper()

		s, err := NewSettings(WithString(fix))
		oferrors.Panic(err)
		have := []string{}
		for _, v := range s.All(path) {
			have = append(have, v.Sprint(WithNoFormatting()))
		}
		slices.Sort(have)
		wantS, haveS := fmt.Sprint(want), fmt.Sprint(have)
		if haveS != wantS {
			t.Fatalf("Have\n\t%v\nbut want\n\t%v", haveS, wantS)
		}
	}
	// Note that results will be sorted.
	f(fixture1, "all", `[{"size":2} {"size":3}]`)
}

// ---------------------------------------------------------
// TEST-BOOL
func TestBool(t *testing.T) {
	optC := []Option{WithFS(dataFs, "testdata/c.json")}

	table := []struct {
		opts    []Option
		subset  []string
		path    string
		want    bool
		wantOk  bool
		wantErr error
	}{
		{nil, nil, "", false, false, nil},
		{optC, nil, "good", true, true, nil},
		{optC, nil, "bad", false, true, nil},
		{optC, nil, "goodstr1", true, true, nil},
		{optC, nil, "goodstr2", true, true, nil},
		{optC, nil, "list/a", true, true, nil},
	}
	for i, v := range table {
		s, haveErr := NewSettings(v.opts...)
		for _, path := range v.subset {
			s = s.Subset(path)
		}
		have, haveOk := s.Bool(v.path)
		if err := jacl.RunErr(haveErr, v.wantErr); err != nil {
			t.Fatalf("TestBool %v %v", i, err.Error())
		} else if haveOk != v.wantOk {
			t.Fatalf("TestBool %v has ok \"%v\" but wants ok \"%v\"", i, haveOk, v.wantOk)
		} else if have != v.want {
			t.Fatalf("TestBool %v has \"%v\" but wants \"%v\"", i, have, v.want)
		}
	}
}

// ---------------------------------------------------------
// TEST-CONTAINS-STRING

// TestContainsString tests ContainsString.
func TestContainsString(t *testing.T) {
	f := func(name, path string, wantAll ...string) {
		t.Helper()

		s := mustLoad(name)
		for _, want := range wantAll {
			if !s.ContainsString(path, want) {
				t.Fatalf("Item \"%v\" is missing", want)
			}
		}
	}
	f("c", "list", "a")
	f("d", "this/is/real", "a")
}

// ---------------------------------------------------------
// TEST-INT64
func TestInt64(t *testing.T) {
	optA := []Option{WithFS(dataFs, "testdata/a.json")}

	table := []struct {
		opts    []Option
		subset  []string
		path    string
		want    int64
		wantOk  bool
		wantErr error
	}{
		{nil, nil, "", 0, false, nil},
		{optA, nil, "age", 32, true, nil},
		{optA, nil, "run/count", 10, true, nil},
		{optA, []string{"run"}, "count", 10, true, nil},
	}
	for i, v := range table {
		s, haveErr := NewSettings(v.opts...)
		for _, path := range v.subset {
			s = s.Subset(path)
		}
		have, haveOk := s.Int64(v.path)
		if err := jacl.RunErr(haveErr, v.wantErr); err != nil {
			t.Fatalf("TestInt64 %v %v", i, err.Error())
		} else if haveOk != v.wantOk {
			t.Fatalf("TestInt64 %v has ok \"%v\" but wants ok \"%v\"", i, haveOk, v.wantOk)
		} else if have != v.want {
			t.Fatalf("TestInt64 %v has \"%v\" but wants \"%v\"", i, have, v.want)
		}
	}
}

// ---------------------------------------------------------
// TEST-RECT
func TestRect(t *testing.T) {
	f := func(opts []Option, path string, want geo.RectI) {
		t.Helper()

		s, haveErr := NewSettings(opts...)
		havef, ok := s.RectF(path)
		have := geo.ConvertRect[float64, int](havef)
		if haveErr != nil {
			t.Fatalf("TestRect has err %v", haveErr)
		} else if !ok {
			t.Fatalf("TestRect has !ok for some reason")
		} else if !geo.RectsEqual(have, want) {
			t.Fatalf("TestRect wants %v but has %v", want, have)
		}
	}

	optC := []Option{WithFS(dataFs, "testdata/c.json")}
	f(optC, "rect1", geo.Rect(4, 8, 4, 12))
}

// ---------------------------------------------------------
// TEST-SLICES
func TestSlices(t *testing.T) {
	table := []struct {
		opts       []Option
		subset     []string
		path       string
		wantLength int
	}{
		{[]Option{WithFS(dataFs, "testdata/c.json")}, nil, "array1", 3},
		{[]Option{WithFS(dataFs, "testdata/c.json")}, nil, "array2", 4},
	}
	for i, v := range table {
		s, haveErr := NewSettings(v.opts...)
		for _, path := range v.subset {
			s = s.Subset(path)
		}
		have := s.Length(v.path)
		if err := jacl.RunErr(haveErr, nil); err != nil {
			t.Fatalf("TestSlices %v %v", i, err.Error())
		} else if have != v.wantLength {
			t.Fatalf("TestSlices %v has \"%v\" but wants \"%v\"", i, have, v.wantLength)
		}
	}
}

// ---------------------------------------------------------
// TEST-STRING
func TestString(t *testing.T) {
	table := []struct {
		opts    []Option
		subset  string
		path    string
		want    string
		wantErr error
	}{
		{nil, "", "", missingString, nil},
		{[]Option{WithFS(dataFs, "testdata/a.json")}, "", "a", "anna", nil},
		{[]Option{WithFS(dataFs, "testdata/b.json")}, "", "a", "ava", nil},
		{[]Option{WithFS(dataFs, "testdata/[{a-b}].json")}, "", "a", "ava", nil},
		{[]Option{WithEnv(EnvPattern("CFG_TESTDATA_*"))}, "", "CFG_TESTDATA_A", "ant", nil},
		{[]Option{WithEnv(EnvPrefix("CFG_TESTDATA_"))}, "", "A", "ant", nil},
		// Strings in an object in an array
		{[]Option{WithFS(dataFs, "testdata/c.json")}, "array1/0", "a", "b", nil},
		{[]Option{WithFS(dataFs, "testdata/c.json")}, "array1/1", "a", missingString, nil},
		{[]Option{WithFS(dataFs, "testdata/c.json")}, "array1/1", "c", "d", nil},
		{[]Option{WithFS(dataFs, "testdata/c.json")}, "array1/2", "a", "b", nil},
	}
	for i, v := range table {
		s, haveErr := NewSettings(v.opts...)
		if v.subset != "" {
			s = s.Subset(v.subset)
		}
		have := s.MustString(v.path, missingString)
		if err := jacl.RunErr(haveErr, v.wantErr); err != nil {
			t.Fatalf("TestString %v %v", i, err.Error())
		} else if have != v.want {
			t.Fatalf("TestString %v has \"%v\" but wants \"%v\"", i, have, v.want)
		}
	}
}

// ---------------------------------------------------------
// TEST-STRINGS
func TestStrings(t *testing.T) {
	table := []struct {
		opts    []Option
		subset  []string
		path    string
		want    []string
		wantErr error
		ordered bool // For map testing, which will be unordered.
	}{
		{[]Option{WithFS(dataFs, "testdata/c.json")}, nil, "list", []string{"a", "b", "d"}, nil, true},
		{[]Option{WithFS(dataFs, "testdata/c.json")}, []string{"map"}, "", []string{"x", "y"}, nil, false},
		{[]Option{WithFS(dataFs, "testdata/c.json")}, nil, "smallmap", []string{"x"}, nil, true},
	}
	for i, v := range table {
		s, haveErr := NewSettings(v.opts...)
		for _, path := range v.subset {
			s = s.Subset(path)
		}
		have := s.Strings(v.path)
		if !v.ordered {
			sort.Strings(have)
			sort.Strings(v.want)
		}
		if err := jacl.RunErr(haveErr, v.wantErr); err != nil {
			t.Fatalf("TestStrings %v %v", i, err.Error())
		} else if !reflect.DeepEqual(have, v.want) {
			t.Fatalf("TestStrings %v has \"%v\" but wants \"%v\"", i, have, v.want)
		}
	}
}

// ---------------------------------------------------------
// TEST-WITH-SETTINGS
func TestWithSettings(t *testing.T) {
	f := func(src, opt string, want string) {
		t.Helper()

		withOpt := []Option{WithFS(dataFs, path.Join("testdata", opt))}
		optS, haveErr := NewSettings(withOpt...)
		if haveErr != nil {
			panic(haveErr)
		}

		opts := []Option{WithFS(dataFs, path.Join("testdata", src))}
		opts = append(opts, WithSettings(optS))
		_, haveErr = NewSettings(opts...)
		if haveErr != nil {
			panic(haveErr)
		}

		// TODO: Ahh, map compares. Need a good way of comparing
		// the result.
		//		if !reflect.DeepEqual(s, nil) {
		//			t.Fatalf("TestWith has %v\nbut wants\n%v", s, nil)
		//		}
	}

	f("a.json", "b.json", "c.json")
}

// ---------------------------------------------------------
// TEST-HEX-TO-UINT8
func TestHexToUint8(t *testing.T) {
	f := func(s string, idx int, fallback uint8, want uint8) {
		t.Helper()

		have := hexToUint8(s, idx, fallback)
		if want != have {
			t.Fatalf("TestHexToUint8 wants %v but has %v", want, have)
		}
	}
	f("s", 0, 10, 10)
	f("FF", 0, 10, 255)
	f("ff", 0, 10, 255)
}

// ---------------------------------------------------------
// LIFECYCLE

func setupTests() {
	os.Setenv("CFG_TESTDATA_A", "ant")
	os.Setenv("CFG_TESTDATA_B", "bear")
	os.Setenv("CFG_TESTDATA_C", "cat")
}

// ---------------------------------------------------------
// IO

func mustLoad(name string) Settings {
	s, err := NewSettings(WithFS(dataFs, "testdata/"+name+".json"))
	oferrors.Panic(err)
	return s
}

// ---------------------------------------------------------
// CONST and VAR

const (
	missingString = "~missing~"
)

//go:embed testdata/*
var dataFs embed.FS

// ---------------------------------------------------------
// FIXTURES

const fixture1 = `{
"all": {
  "a": {"size": 2},
  "b": {"size": 3}
}
}`
