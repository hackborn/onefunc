//go:build darwin && !ios

package sys

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

func get(keys ...string) (Info, error) {
	info := Info{}
	errs := []error{}
	for _, key := range keys {
		switch key {
		case AppPath:
			paths, err := appDataPathFn()
			errs = append(errs, err)
			info.AppPath = paths.AppPath
		case AppDocumentsPath:
			paths, err := appDataPathFn()
			errs = append(errs, err)
			info.AppDocumentsPath = paths.AppDocumentsPath
		case AppCachePath:
			paths, err := appDataPathFn()
			errs = append(errs, err)
			info.AppCachePath = paths.AppCachePath
		case UserDocumentsPath:
			paths, err := appDataPathFn()
			errs = append(errs, err)
			info.UserDocumentsPath = paths.UserDocumentsPath
		default:
			errs = append(errs, fmt.Errorf("sys.Get: Unknown key \"%v\"", key))
		}
	}
	return info, errors.Join(errs...)
}

func makeAppDataPath() (Info, error) {
	info := Info{}
	if appName == "" {
		return info, fmt.Errorf("sys.Get: Missing app name, must first SetAppName()")
	}
	homeDir, err := os.UserHomeDir()
	cfgDir, err2 := os.UserConfigDir()
	if err = cmp.Or(err, err2); err != nil {
		return info, fmt.Errorf("sys.Get: %w", err)
	}

	// -- APP PATH
	appPath := filepath.Join(cfgDir, appName)
	info.AppPath = appPath

	// -- APP DOCUMENTS PATH
	// TODO: This is compatibility with how I currently have it, but pretty sure
	// this is not where macOS should be storing documents.
	info.AppDocumentsPath = appPath

	// -- APP CACHE PATH
	// TODO: There is an actual os.UserCacheDir, use that.
	appCachePath := filepath.Join(cfgDir, appName, "cache")
	info.AppCachePath = appCachePath

	// -- USER DOCUMENTS PATH
	info.UserDocumentsPath = filepath.Join(homeDir, "Documents")

	return info, nil
}

var appDataPathFn = sync.OnceValues(makeAppDataPath)
