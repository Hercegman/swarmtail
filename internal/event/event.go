// Package event defines the normalized log event shared by all stages.
package event

import (
	"strconv"
	"strings"
	"time"
)

// Level is a normalized log level. Higher means more severe.
type Level int8

const (
	None Level = iota
	Trace
	Debug
	Info
	Warn
	Error
)

var names = [...]string{"-", "TRACE", "DEBUG", "INFO", "WARN", "ERROR"}

func (l Level) String() string { return names[l] }

// ParseLevel maps the many spellings found in real logs onto a Level.
func ParseLevel(s string) (Level, bool) {
	switch strings.ToLower(s) {
	case "trace", "trc":
		return Trace, true
	case "debug", "dbg":
		return Debug, true
	case "info", "notice", "inf", "log":
		return Info, true
	case "warn", "warning", "wrn":
		return Warn, true
	case "error", "err", "fatal", "panic", "crit", "critical", "emerg", "alert", "ftl":
		return Error, true
	}
	return None, false
}

// Event is one log line after parsing.
type Event struct {
	Time    time.Time
	Service string // stack_service
	Replica string // slot number of a replicated service, may be empty
	Node    string // host that produced the line, may be empty
	Level   Level
	Status  int    // HTTP status, 0 when the line is not an access line
	Msg     string // unsanitized, may contain newlines
}

// Badge is the text shown inside the braces: status wins over level.
func (e *Event) Badge() string {
	if e.Status > 0 {
		return strconv.Itoa(e.Status)
	}
	return e.Level.String()
}

// Severity is what level filters compare against: the worse of the level
// and the status class. Every failed call (4xx and 5xx) counts as ERROR.
func (e *Event) Severity() Level {
	s := e.Level
	switch {
	case e.Status >= 400:
		s = Error
	case e.Status > 0 && s < Info:
		s = Info
	}
	return s
}
