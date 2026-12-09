// Package file reads a tree of per-service log directories:
// <root>/<service>/<anything>.log
package file

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Target is one log file to follow.
type Target struct {
	Service string // canonical name shown to the user
	Path    string // relative to the root
}

// Scan is the result of looking at the root once.
type Scan struct {
	Targets  []Target
	IDDirs   int // directories named after a container ID, skipped unless asked for
	Denied   int // directories that could not be read
	Services int
}

// A syslog tag is cut at 32 characters, so a long service name can show up
// as a second, truncated directory next to the full one.
const tagLimit = 32

var reContainerID = regexp.MustCompile(`^[0-9a-f]{12}$`)

// Discover lists the log files under root. Symlinks are never followed and
// only regular files are returned.
func Discover(root *os.Root, includeIDs bool) (Scan, error) {
	var sc Scan
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return sc, err
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)

	for _, dir := range dirs {
		if reContainerID.MatchString(dir) && !includeIDs {
			sc.IDDirs++
			continue
		}
		files, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				sc.Denied++
			}
			continue
		}
		svc := canonical(dir, dirs)
		found := false
		for _, f := range files {
			if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ".log") {
				sc.Targets = append(sc.Targets, Target{Service: svc, Path: dir + "/" + f.Name()})
				found = true
			}
		}
		if found && svc == dir {
			sc.Services++
		}
	}
	return sc, nil
}

// canonical maps a truncated directory name onto the full one when exactly
// one longer sibling starts with it.
func canonical(dir string, sorted []string) string {
	if len(dir) != tagLimit {
		return dir
	}
	match := ""
	for _, d := range sorted {
		if len(d) > len(dir) && strings.HasPrefix(d, dir) {
			if match != "" {
				return dir
			}
			match = d
		}
	}
	if match == "" {
		return dir
	}
	return match
}
