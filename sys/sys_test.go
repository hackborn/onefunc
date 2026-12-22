package sys

import (
	"os"
	"testing"

	oferrors "github.com/hackborn/onefunc/errors"
	"github.com/hackborn/onefunc/syscgo"
)

func TestMain(m *testing.M) {
	Set(SetAppName("test"))
	syscgo.Set(syscgo.SetAppName("test"))

	code := m.Run()
	os.Exit(code)
}

// ---------------------------------------------------------
// TEST-GET-STRING

func _TestGetString(t *testing.T) {
	f := func(key string, want string) {
		t.Helper()

		have, err := GetString(key)
		oferrors.Panic(err)

		if want != have {
			t.Fatalf("Have \"%v\" but want \"%v\"", have, want)
		}
	}

	// Obviously this is machine dependent, is there a reasonable way to test this?
	f(UserDocumentsPath, "/Users/spaceblack/Documents")
}

// ---------------------------------------------------------
// TEST-AGAINST-SYSCGO

func TestAgainstSyscgo(t *testing.T) {
	f := func(key string) {
		t.Helper()

		have, err := GetString(key)
		oferrors.Panic(err)
		want, err := syscgo.GetString(key)
		oferrors.Panic(err)

		if want != have {
			t.Fatalf("Have \"%v\" but want \"%v\"", have, want)
		}
	}

	f(AppPath)
	f(AppDocumentsPath)
	f(AppCachePath)
}
