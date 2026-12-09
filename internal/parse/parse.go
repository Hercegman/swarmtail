// Package parse turns a raw syslog-wrapped line into an event.
package parse

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Hercegman/swarmtail/internal/event"
)

const (
	levelWords = `trace|debug|info|notice|warning|warn|error|err|fatal|panic|critical|crit|emerg|alert`
	// three letter codes are only trusted inside brackets: [INF] [WRN] [ERR]
	shortWords = `trc|dbg|inf|wrn|ftl`
	methods    = `GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS`
	tagAndMsg  = ` (\S+) ([^\s\[:]+)(?:\[\d+\])?: ?(.*)$`
)

var (
	reRFC3164 = regexp.MustCompile(`^([A-Z][a-z]{2} [ \d]\d \d\d:\d\d:\d\d)` + tagAndMsg)
	reISO     = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT[\d:.]+(?:Z|[+-]\d\d:\d\d))` + tagAndMsg)

	reLeadPID   = regexp.MustCompile(`^\[\d+\] `)
	reLeadTS    = regexp.MustCompile(`^\[?\d{4}[-/]\d\d[-/]\d\d[ T]\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?(?:\]\s*|\s+)`)
	reLeadBrack = regexp.MustCompile(`^\[\s*((?i:` + levelWords + `|` + shortWords + `))\s*\]:?\s*`)
	reLeadLevel = regexp.MustCompile(`^((?i:` + levelWords + `))(:?)(?:\s+|$)`)
	reLogfmt    = regexp.MustCompile(`(?:^|\s)(?:level|lvl|severity)="?([A-Za-z]+)`)
	reBracket   = regexp.MustCompile(`\[\s*((?i:` + levelWords + `|` + shortWords + `))\s*\]`)
	// python logging: "name - INFO - message"
	reDashed = regexp.MustCompile(`(?:^|\s)- (TRACE|DEBUG|INFO|WARNING|WARN|ERROR|CRITICAL|FATAL) - `)
	// postgres: "UTC [92] ERROR:  message"
	rePostgres = regexp.MustCompile(`^([A-Z]{2,5} \[\d+\] )(?:([A-Z]+)\d?:\s+)?`)
	// redis: "1:M 09 Dec 2026 14:01:00.143 * message"
	reRedis = regexp.MustCompile(`^\d+:[A-Z] \d\d [A-Z][a-z]{2} \d{4} \d\d:\d\d:\d\d\.\d+ ([.\-*#]) `)

	reStatusMethod = regexp.MustCompile(`(?:^|[\s:])([1-5]\d\d) (?:` + methods + `)\b`)
	reStatusCLF    = regexp.MustCompile(`"(?:` + methods + `) [^"]*" ([1-5]\d\d)\b`)
	// a request line that is not HTTP at all (TLS bytes on a plain port)
	reStatusCLFAny = regexp.MustCompile(`\] "[^"]*" ([1-5]\d\d) (?:\d+|-)(?: |$)`)
	reStatusKV     = regexp.MustCompile(`\bstatus(?:_code)?[=:]\s*"?([1-5]\d\d)\b`)

	reTaskID = regexp.MustCompile(`^[a-z0-9]{25}$`)
)

// Line parses one raw line. service is the canonical name taken from the
// directory; when empty the syslog tag is used instead.
func Line(service string, raw []byte, now time.Time) event.Event {
	e := event.Event{Time: now, Service: service}
	msg := string(raw)

	if m := reRFC3164.FindStringSubmatch(msg); m != nil {
		e.Time = rfc3164Time(m[1], now)
		e.Node, msg = m[2], m[4]
		applyTag(&e, m[3])
	} else if m := reISO.FindStringSubmatch(msg); m != nil {
		if t, err := time.Parse(time.RFC3339Nano, m[1]); err == nil {
			e.Time = t.In(now.Location())
		}
		e.Node, msg = m[2], m[4]
		applyTag(&e, m[3])
	}

	msg = strings.TrimSpace(msg)
	if !fromJSON(&e, msg) {
		e.Msg = fromText(&e, msg)
	}
	if e.Status == 0 {
		e.Status = findStatus(e.Msg)
	}
	return e
}

// rfc3164Time adds the missing year: the current one, or the previous one
// when that would put the line in the future (logs read across New Year).
func rfc3164Time(s string, now time.Time) time.Time {
	t, err := time.ParseInLocation("Jan _2 15:04:05", s, now.Location())
	if err != nil {
		return now
	}
	t = t.AddDate(now.Year(), 0, 0)
	if t.After(now.Add(24 * time.Hour)) {
		t = t.AddDate(-1, 0, 0)
	}
	return t
}

// TagService returns the service name from the syslog tag of a raw line,
// but only when the tag is a full swarm task name. Such a tag is more
// reliable than the directory name, which depends on the rsyslog template.
func TagService(raw []byte) (string, bool) {
	line := string(raw)
	m := reRFC3164.FindStringSubmatch(line)
	if m == nil {
		m = reISO.FindStringSubmatch(line)
	}
	if m == nil {
		return "", false
	}
	parts := strings.Split(m[3], ".")
	if n := len(parts); n >= 3 && reTaskID.MatchString(parts[n-1]) {
		return strings.Join(parts[:n-2], "."), true
	}
	return "", false
}

// applyTag reads a swarm task name: service.SLOT.TASKID for replicated
// services, service.NODEID.TASKID for global ones.
func applyTag(e *event.Event, tag string) {
	name := tag
	parts := strings.Split(tag, ".")
	if n := len(parts); n >= 3 && reTaskID.MatchString(parts[n-1]) {
		name = strings.Join(parts[:n-2], ".")
		if _, err := strconv.Atoi(parts[n-2]); err == nil {
			e.Replica = parts[n-2]
		}
	}
	if e.Service == "" {
		e.Service = name
	}
}

func fromJSON(e *event.Event, msg string) bool {
	if len(msg) < 2 || msg[0] != '{' || msg[len(msg)-1] != '}' {
		return false
	}
	var m map[string]any
	if json.Unmarshal([]byte(msg), &m) != nil {
		return false
	}
	for _, k := range []string{"level", "severity", "lvl"} {
		switch v := m[k].(type) {
		case string:
			e.Level, _ = event.ParseLevel(v)
		case float64: // pino style numeric levels
			e.Level = numericLevel(v)
		}
		if e.Level != event.None {
			break
		}
	}
	for _, k := range []string{"status", "status_code", "statusCode"} {
		if v, ok := m[k].(float64); ok && v >= 100 && v < 600 {
			e.Status = int(v)
			break
		}
	}
	e.Msg = msg
	for _, k := range []string{"message", "msg"} {
		if v, ok := m[k].(string); ok {
			e.Msg = v
			break
		}
	}
	return true
}

func numericLevel(v float64) event.Level {
	switch {
	case v >= 50:
		return event.Error
	case v >= 40:
		return event.Warn
	case v >= 30:
		return event.Info
	case v >= 20:
		return event.Debug
	case v > 0:
		return event.Trace
	}
	return event.None
}

// fromText finds the level in a plain line and returns the message with the
// application's own timestamp and level marker removed.
func fromText(e *event.Event, msg string) string {
	msg = reLeadPID.ReplaceAllString(msg, "")
	msg = reLeadTS.ReplaceAllString(msg, "")
	if m := reLeadBrack.FindStringSubmatch(msg); m != nil {
		e.Level, _ = event.ParseLevel(m[1])
		return reLeadTS.ReplaceAllString(msg[len(m[0]):], "")
	}
	if m := reLeadLevel.FindStringSubmatch(msg); m != nil {
		e.Level, _ = event.ParseLevel(m[1])
		// Strip only an unmistakable marker ("ERROR:", "WARN"), never a
		// sentence that merely starts with "Error ...".
		if m[2] != "" || m[1] == strings.ToUpper(m[1]) {
			msg = reLeadTS.ReplaceAllString(msg[len(m[0]):], "")
		}
		return msg
	}
	if m := rePostgres.FindStringSubmatch(msg); m != nil {
		if l, ok := event.ParseLevel(m[2]); ok {
			e.Level = l
			return msg[len(m[0]):]
		}
		// STATEMENT, DETAIL, HINT: continuation lines, keep the keyword
		return msg[len(m[1]):]
	}
	if m := reRedis.FindStringSubmatch(msg); m != nil {
		switch m[1] {
		case "#":
			e.Level = event.Warn
		case "*":
			e.Level = event.Info
		default:
			e.Level = event.Debug
		}
		return msg[len(m[0]):]
	}
	h := head(msg, 256)
	if m := reLogfmt.FindStringSubmatch(h); m != nil {
		e.Level, _ = event.ParseLevel(m[1])
	} else if m := reBracket.FindStringSubmatch(head(msg, 96)); m != nil {
		e.Level, _ = event.ParseLevel(m[1])
	} else if m := reDashed.FindStringSubmatch(head(msg, 128)); m != nil {
		e.Level, _ = event.ParseLevel(m[1])
	}
	return msg
}

func findStatus(msg string) int {
	h := head(msg, 512)
	for _, re := range []*regexp.Regexp{reStatusMethod, reStatusCLF, reStatusKV, reStatusCLFAny} {
		if m := re.FindStringSubmatch(h); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

func head(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
