package io

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	oferrors "github.com/hackborn/onefunc/errors"
	"github.com/hackborn/onefunc/sys"
)

func TestMain(m *testing.M) {
	sys.Set(sys.SetAppName("test"))
	code := m.Run()
	os.Exit(code)
}

// ---------------------------------------------------------
// TEST-ALL

func TestAll(t *testing.T) {
	f := func(path string, args ...any) {
		t.Helper()

		opts, wants := iterArgs(args...)

		root := filepath.Join("testdata", path)
		wantIndex := 0
		for e, err := range All(root, opts...) {
			oferrors.Panic(err)
			p := strings.TrimPrefix(e.Path, root)
			// Due to the nature of testing I can just skip the root.
			if p == "" {
				continue
			}
			if wantIndex < len(wants) {
				if wants[wantIndex] != p {
					t.Fatalf("want \"%v\" at index %v but have \"%v\"", wants[wantIndex], wantIndex, p)
				}
				wantIndex++
			}
		}
		if len(wants) > wantIndex {
			t.Fatalf("want \"%v\" but nothing left", wants[wantIndex])
		}
	}

	f("iter", "/b.txt", "/c.txt", "/dir", "/dir/a.txt")
	f("iter", SkipDir("testdata/iter"))
	f("iter", skipFileNamed("testdata/iter"), "/b.txt", "/c.txt", "/dir", "/dir/a.txt")
	f("iter", SkipDir("testdata/iter/dir"), "/b.txt", "/c.txt")
	f("iter", skipFileNamed("testdata/iter/b.txt"), "/c.txt", "/dir", "/dir/a.txt")
}

// ---------------------------------------------------------
// TEST-EXPAND

func TestExpand(t *testing.T) {
	f := func(path, want string, opts ...ExpandOption) {
		t.Helper()

		have, err := Expand(path, opts...)
		oferrors.Panic(err)

		if have != want {
			t.Fatalf("Have \"%v\" but want \"%v\"", have, want)
		}
	}

	f("a", "a")
	f("a/b", "a/c", ExpandVars(false, "b", "c"))
	f("a/b", "1/2", ExpandVars(false, "a", "1", "b", "2"))
	f("A/B", "A/c", ExpandVars(false, "b", "c"))
	f("a/PrettyBird", "a/C", ExpandVars(false, "prettybird", "C"))
}

// ---------------------------------------------------------
// TEST-PULL-ALL

// TestPullAll is identical to TestAll, just using the pull
// iterator. It verifies the data against All().
func TestPullAll(t *testing.T) {
	f := func(path string, args ...any) {
		t.Helper()

		opts, _ := iterArgs(args...)

		root := filepath.Join("testdata", path)
		all, err := PullAll(root, opts...)
		oferrors.Panic(err)
		for want, err := range All(root, opts...) {
			oferrors.Panic(err)
			have, err := all.Pull()
			if err != nil {
				t.Fatalf("want \"%v\" but have err %v", want.Path, err)
			}
			if have.Path != want.Path {
				t.Fatalf("want \"%v\" but have \"%v\"", want.Path, have.Path)
			}
		}
		// Nothing dangling?
		if have, _ := all.Pull(); have.Path != "" {
			t.Fatalf("have \"%v\" but want is finished", have.Path)
		}
	}

	f("iter")
	f("iter", SkipDir("testdata/iter"))
	f("iter", skipFileNamed("testdata/iter"))
	f("iter", SkipDir("testdata/iter/dir"))
	f("iter", skipFileNamed("testdata/iter/b.txt"))
}

func iterArgs(args ...any) ([]IterOption, []string) {
	opts := []IterOption{}
	wants := []string{}
	for _, _arg := range args {
		switch arg := _arg.(type) {
		case IterOption:
			opts = append(opts, arg)
		case string:
			wants = append(wants, arg)
		default:
			panic(fmt.Errorf("Unknown argument %T %v", _arg, _arg))
		}
	}
	return opts, wants
}

func skipFileNamed(n string) IterOption {
	return func(e IterEntry) error {
		if e.Path == n {
			return SkipFile
		}
		return nil
	}
}

// ---------------------------------------------------------
// TEST-XML-ALL-TOKENS

func TestXmlAllTokens(t *testing.T) {
	f := func(filename string, cmp XmlComparison, wantErr error) {
		t.Helper()

		filename = filepath.Join("testdata", fmt.Sprintf("%s.xml", filename))
		for tok, haveErr := range XmlAllTokens(FileResource(filename)) {
			if err := cmpErrors(haveErr, wantErr); err != nil {
				if err != okErr {
					t.Fatalf("%s", err)
				}
				return
			}
			if err := cmp.Token(tok); err != nil {
				t.Fatalf("%v", err)
			}
		}
	}

	f("a", chardatas("hi", "bye"), nil)
	f("NOTAREALFILE", chardatas(""), fmt.Errorf("want err"))
}

// ---------------------------------------------------------
// COMPARISON

type XmlComparison interface {
	Token(xml.Token) error
}

func chardatas(texts ...string) XmlComparison {
	return &chardataList{text: texts}
}

type chardataList struct {
	text []string
	pos  int
}

func (c *chardataList) Token(tok xml.Token) error {
	// It's OK for there to be more tokens then we want to check, just ignore.
	if c.pos >= len(c.text) {
		return nil
	}
	if cd, ok := tok.(xml.CharData); ok {
		have, want := string(cd), c.text[c.pos]
		if have != want {
			return fmt.Errorf("pos %v has \"%s\" but wants \"%s\"", c.pos, have, want)
		}
		c.pos++
	}
	return nil
}

func cmpErrors(have, want error) error {
	if have == nil && want == nil {
		return nil
	} else if have != nil && want != nil {
		return okErr
	} else {
		return fmt.Errorf("Have error %v but want %v", have, want)
	}
}

// okErr what a funny name! Just used to indicate
// I wanted an error, and I GOT an error.
var okErr = fmt.Errorf("ok")
