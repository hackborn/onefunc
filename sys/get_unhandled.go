//go:build !darwin

package sys

import (
	"fmt"
	"runtime"
)

func get(...string) (Info, error) {
	return Info{}, fmt.Errorf("sys.Get() unimplemented for %v", runtime.GOOS)
}
