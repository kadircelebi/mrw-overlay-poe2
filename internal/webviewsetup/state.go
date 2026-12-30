package webviewsetup

import (
	"fmt"
	"strings"
)

// found is what one place in the registry says about the runtime.
type found struct {
	where   string
	version string // as Windows and the installer see it
	folder  string // where programs look for it, its last part
	file    bool   // the file they load is there
}

// describe puts what was found in one line for the log.
func describe(all []found) string {
	var parts []string
	for _, f := range all {
		if f.version == "" && f.folder == "" {
			parts = append(parts, f.where+": nothing")
			continue
		}
		file := "missing"
		if f.file {
			file = "there"
		}
		parts = append(parts, fmt.Sprintf("%s: version %s, folder %s, file %s", f.where, orNone(f.version), orNone(f.folder), file))
	}
	return strings.Join(parts, "; ")
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
