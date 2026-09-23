package platform

import (
	"runtime"
	"strings"
)

// PrependPath returns a fresh environment whose PATH starts with dir.
//
// The caller's slice is never reused: worker configuration outlives the code
// that assembles it, and aliasing an Options slice would let a later mutation
// silently change how a process starts.
func PrependPath(environ []string, dir string) []string {
	return prependPathForOS(environ, dir, runtime.GOOS)
}

func prependPathForOS(environ []string, dir, goos string) []string {
	if dir == "" {
		return append([]string(nil), environ...)
	}

	windows := goos == "windows"
	separator := ":"
	if windows {
		separator = ";"
	}

	pathValue := ""
	rest := make([]string, 0, len(environ))
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		isPath := key == "PATH"
		if windows {
			isPath = strings.EqualFold(key, "PATH")
		}
		if !ok || !isPath {
			rest = append(rest, entry)
			continue
		}
		if pathValue == "" {
			pathValue = value
		}
	}

	value := dir
	if pathValue != "" {
		value += separator + pathValue
	}
	return append([]string{"PATH=" + value}, rest...)
}
