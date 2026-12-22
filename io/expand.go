package io

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/hackborn/onefunc/sys"
)

// Expand will replace any variables in the string with their resolved
// variables. You can supply your own variables via ExpandVars, otherwise
// the sys/ variables will be used.
func Expand(orig string, _opts ...ExpandOption) (string, error) {
	opts, err := buildExpandOptions(_opts...)
	if err != nil {
		return "", err
	}

	s := orig
	safe := false
	for k, v := range opts.vars {
		s = replaceCaseInsensitive(s, k, v)
		if strings.HasPrefix(s, v) {
			safe = true
		}
	}
	// Currently must start with a variable, no random
	// locating of files.
	if opts.safe && !safe {
		return "", fmt.Errorf("Path \"%v\" must start with a known variable", orig)
	}
	if opts.make {
		if err := os.Mkdir(s, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
	}
	return s, nil
}

type ExpandOption func(*expandOptions)

// ExpandVars is a convenience to build the variable list.
// If resolveSys is true, any values that are sys variables
// will get resolved to their full path.
func ExpandVars(resolveSys bool, pairs ...string) ExpandOption {
	return func(b *expandOptions) {
		for i := 1; i < len(pairs); i += 2 {
			k, v := pairs[i-1], pairs[i]
			if resolveSys {
				if s, err := sys.GetString(v); err == nil {
					v = s
				} else {
					b.err = cmp.Or(b.err, err)
				}
			}
			b.vars[k] = v
		}
	}
}

// ExpandSafe will require the first element of the path
// to be a variable.
func ExpandSafe(b *expandOptions) {
	b.safe = true
}

// ExpandMake will make any supplied paths.
func ExpandMake(b *expandOptions) {
	b.make = true
}

func buildExpandOptions(all ...ExpandOption) (expandOptions, error) {
	opt := expandOptions{vars: make(map[string]string)}
	for _, o := range all {
		o(&opt)
	}
	// Default vars.
	if len(opt.vars) < 1 {
		ExpandVars(true, sys.AppDocumentsPath, sys.AppDocumentsPath,
			sys.AppCachePath, sys.AppCachePath,
			sys.UserDocumentsPath, sys.UserDocumentsPath)(&opt)
	}
	return opt, opt.err
}

type expandOptions struct {
	safe bool
	make bool
	vars map[string]string
	err  error
}

func replaceCaseInsensitive(text, oldStr, newStr string) string {
	// QuoteMeta escapes special regex characters in oldStr
	re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(oldStr))
	return re.ReplaceAllString(text, newStr)
}
