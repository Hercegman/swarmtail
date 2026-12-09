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
			name: "nats style pid, timestamp and short code", svc: "mq_nats",
			in:    "Dec  9 14:11:35 node-1 mq_nats.1." + task + "[1]: [1] 2026/12/09 14:11:35.261137 [WRN] slow consumer cid:185",
			level: event.Warn, msg: "slow consumer cid:185", replica: "1", node: "node-1", hhmmss: "14:11:35",
		},
		{
			name: "bracketed timestamp then padded level", svc: "search_node",
			in:    "Dec  9 14:11:34 node-1 search_node.1." + task + "[1]: [2026-12-09T14:11:34,887][INFO ][o.o.j.Client     ] [n1] running action",
			level: event.Info, msg: "[o.o.j.Client     ] [n1] running action", replica: "1", node: "node-1", hhmmss: "14:11:34",
		},
		{
			name: "postgres error", svc: "db_postgres",
			in:    "Dec  9 14:11:29 node-1 db_postgres.1." + task + "[1]: 2026-12-09 14:11:29.354 UTC [92] ERROR:  relation \"x\" does not exist",
			level: event.Error, msg: `relation "x" does not exist`, replica: "1", node: "node-1", hhmmss: "14:11:29",
		},
		{
			name: "postgres log and continuation", svc: "db_postgres",
			in:  "Dec  9 14:11:29 node-1 db_postgres.1." + task + "[1]: 2026-12-09 14:11:29.354 UTC [92] STATEMENT:  SELECT 1",
			msg: "STATEMENT:  SELECT 1", replica: "1", node: "node-1", hhmmss: "14:11:29",
		},
		{
			name: "redis", svc: "cache_redis",
			in:    "Dec  9 14:01:00 node-1 cache_redis.1." + task + "[1]: 1:M 09 Dec 2026 14:01:00.143 # Connection refused",
			level: event.Warn, msg: "Connection refused", replica: "1", node: "node-1", hhmmss: "14:01:00",
		},
		{
			name: "python logging", svc: "reco",
			in:    "Dec  9 14:00:29 node-1 reco.1." + task + "[1]: 2026-12-09 14:00:29,101 - reco.engine - WARNING - no neighbours",
			level: event.Warn, msg: "- reco.engine - WARNING - no neighbours", replica: "1", node: "node-1", hhmmss: "14:00:29",
		},
		{
			name: "access line with a non http request", svc: "web_nginx",
			in:     `Dec  9 12:00:01 node-1 web_nginx[1]: 192.0.2.9 - - [09/Dec/2026:00:48:07 +0000] "\x16\x03\x01" 400 157 "-" "-"`,
			status: 400, msg: `192.0.2.9 - - [09/Dec/2026:00:48:07 +0000] "\x16\x03\x01" 400 157 "-" "-"`, node: "node-1", hhmmss: "12:00:01",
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

func TestTagService(t *testing.T) {
	if s, ok := TagService([]byte("Dec  9 12:00:00 n db_postgres.1." + task + "[1]: hi")); !ok || s != "db_postgres" {
		t.Errorf("got %q %v", s, ok)
	}
	if _, ok := TagService([]byte("Dec  9 12:00:00 n haproxy[1]: hi")); ok {
		t.Error("a plain tag is not a task name")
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
