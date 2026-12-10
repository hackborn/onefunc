//go:build !darwin && !ios

package syscgo

import (
	"fmt"
	"runtime"
)

func get(...string) (Info, error) {
	return Info{}, fmt.Errorf("sys.Get() unimplemented for %v", runtime.GOOS)
}
