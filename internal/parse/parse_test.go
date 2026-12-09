package parse

import (
	"testing"
	"time"

	"github.com/Hercegman/swarmtail/internal/event"
)

const task = "abcdefghij0123456789abcde"

func TestLine(t *testing.T) {
	now := time.Date(2026, 12, 9, 13, 0, 0, 0, time.UTC)
	tests := []struct {
		name, svc, in string
		level         event.Level
		status        int
		msg           string
		replica, node string
		hhmmss        string
	}{
		{
			name: "level prefix with inner timestamp", svc: "shop_worker",
			in:    "Dec  9 12:08:16 node-1 shop_worker.1." + task + "[1519]: DEBUG: 2026-12-09 12:08:16.110 Receiving message from dev-42",
			level: event.Debug, msg: "Receiving message from dev-42", replica: "1", node: "node-1", hhmmss: "12:08:16",
		},
		{
			name: "json from a global service", svc: "shop_api",
			in:    "Dec  9 12:20:09 node-2 shop_api." + task + "." + task + `[1519]: {"timestamp":"2026-12-09T12:20:09.002Z","level":"error","message":"NotFoundError: Not Found\n    at x.js:1"}`,
			level: event.Error, msg: "NotFoundError: Not Found\n    at x.js:1", node: "node-2", hhmmss: "12:20:09",
		},
		{
			name: "status inside a json message wins the badge", svc: "shop_api",
			in:    "Dec  9 12:20:09 node-2 shop_api.3." + task + `[1519]: {"level":"info","message":"[w 37] ::ffff:192.0.2.7: 404 GET / 4ms"}`,
			level: event.Info, status: 404, msg: "[w 37] ::ffff:192.0.2.7: 404 GET / 4ms", replica: "3", node: "node-2", hhmmss: "12:20:09",
		},
		{
			name: "nginx error log", svc: "web_nginx",
			in:    "Jul 30 21:54:25 node-1 web_nginx.1." + task + "[1519]: 2026/07/30 21:54:25 [emerg] 1#1: bind() to 0.0.0.0:8080 failed",
			level: event.Error, msg: "1#1: bind() to 0.0.0.0:8080 failed", replica: "1", node: "node-1", hhmmss: "21:54:25",
		},
		{
			name: "bracketed level later in the line", svc: "web_nginx",
			in:    "Jul 30 21:54:25 node-1 web_nginx.1." + task + "[1519]: nginx: [emerg] bind() failed",
			level: event.Error, msg: "nginx: [emerg] bind() failed", replica: "1", node: "node-1", hhmmss: "21:54:25",
		},
		{
			name: "host process without level", svc: "haproxy",
			in:  "Jul 24 12:06:52 node-1 haproxy[2377261]: Server be/app-3 is DOWN, reason: Layer4 timeout",
			msg: "Server be/app-3 is DOWN, reason: Layer4 timeout", node: "node-1", hhmmss: "12:06:52",
		},
		{
			name: "iso prefix, service from tag", svc: "",
			in:  "2026-10-23T09:17:39.642084+00:00 node-1 0123456789ab[1519]:  tool: error: could not find a record",
			msg: "tool: error: could not find a record", node: "node-1", hhmmss: "09:17:39",
		},
		{
			name: "sentence starting with Error keeps its words", svc: "x",
			in:    "Dec  9 12:00:00 node-1 x[1]: Error connecting to db",
			level: event.Error, msg: "Error connecting to db", node: "node-1", hhmmss: "12:00:00",
		},
		{
			name: "access log", svc: "web_nginx",
			in:     `Dec  9 12:00:01 node-1 web_nginx[1]: 192.0.2.9 - - "GET /index.html HTTP/1.1" 503 12`,
			status: 503, msg: `192.0.2.9 - - "GET /index.html HTTP/1.1" 503 12`, node: "node-1", hhmmss: "12:00:01",
		},
		{
			name: "logfmt", svc: "x",
			in:    `Dec  9 12:00:02 node-1 x[1]: ts=1 level=warn msg="slow"`,
			level: event.Warn, msg: `ts=1 level=warn msg="slow"`, node: "node-1", hhmmss: "12:00:02",
		},
		{
			name: "no syslog prefix at all", svc: "x",
			in:  "just some text with 200 in it",
			msg: "just some text with 200 in it", hhmmss: "13:00:00",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := Line(tc.svc, []byte(tc.in), now)
			if e.Level != tc.level || e.Status != tc.status || e.Msg != tc.msg ||
				e.Replica != tc.replica || e.Node != tc.node {
				t.Errorf("got level=%v status=%d replica=%q node=%q msg=%q", e.Level, e.Status, e.Replica, e.Node, e.Msg)
			}
			if got := e.Time.Format("15:04:05"); got != tc.hhmmss {
				t.Errorf("time = %s, want %s", got, tc.hhmmss)
			}
		})
	}
}

func TestServiceFromTag(t *testing.T) {
	e := Line("", []byte("Dec  9 12:00:00 n shop_api.2."+task+"[1]: hi"), time.Now())
	if e.Service != "shop_api" || e.Replica != "2" {
		t.Errorf("got %q %q", e.Service, e.Replica)
	}
}

func TestYearRollsBack(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 5, 0, 0, time.UTC)
	e := Line("x", []byte("Dec 31 23:59:00 n x[1]: hi"), now)
	if e.Time.Year() != 2026 {
		t.Errorf("year = %d", e.Time.Year())
	}
}

func FuzzLine(f *testing.F) {
	f.Add("Dec  9 12:08:16 n a.1." + task + "[1]: DEBUG: x")
	f.Add(`{"level":50,"msg":"x"}`)
	f.Fuzz(func(t *testing.T, s string) { Line("svc", []byte(s), time.Now()) })
}
