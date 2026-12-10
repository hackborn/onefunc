//go:build darwin && !ios

package sys

import (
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
		default:
			errs = append(errs, fmt.Errorf("sys.Get: Unknown key \"%v\"", key))
		}
	}
	return info, errors.Join(errs...)
}

func makeAppDataPath() (Info, error) {
	info := Info{}
	if appName == "" {
		return info, fmt.Errorf("sys.Get: Missing app name, must first Set(SetAppName)")
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return info, fmt.Errorf("sys.Get: %w", err)
	}

	// -- APP PATH
	appPath := filepath.Join(homeDir, "Library", "Application Support", appName)
	err = os.Mkdir(appPath, 0700)
	if err != nil && !os.IsExist(err) {
		return info, fmt.Errorf("sys.Get: %w", err)
	}
	info.AppPath = appPath

	// -- APP DOCUMENTS PATH
	// TODO: This is compatibility with how I currently have it, but pretty sure
	// this is not where macOS should be storing documents.
	info.AppDocumentsPath = appPath

	// -- APP CACHE PATH
	// TODO: This is just made-up, clients might want it somewhere else.
	appCachePath := filepath.Join(homeDir, "Library", "Application Support", appName, "cache")
	err = os.Mkdir(appCachePath, 0700)
	if err != nil && !os.IsExist(err) {
		return info, fmt.Errorf("sys.Get: %w", err)
	}
	info.AppCachePath = appCachePath

	return info, nil
}

var appDataPathFn = sync.OnceValues(makeAppDataPath)
