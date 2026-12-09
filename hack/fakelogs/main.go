// Command fakelogs writes synthetic logs in the <root>/<service>/<service>.log
// layout, so swarmtail can be tried and developed without a real cluster.
//
//	go run ./hack/fakelogs --root /tmp/fakelogs &
//	go run ./cmd/swarmtail --root /tmp/fakelogs
package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
)

const task = "abcdefghij0123456789abcde"

type service struct {
	name string
	tag  string
	line func() string
}

func pick(s ...string) string { return s[rand.IntN(len(s))] }

var services = []service{
	{"shop_api", "shop_api.1." + task, func() string {
		code := pick("200", "200", "200", "200", "304", "401", "404", "503")
		return fmt.Sprintf(`{"level":"info","message":"[w %d] ::ffff:192.0.2.%d: %s %s /api/v2/%s %dms"}`,
			rand.IntN(40), rand.IntN(250), code, pick("GET", "POST"), pick("items", "cart", "login"), rand.IntN(90))
	}},
	{"shop_api", "shop_api.2." + task, func() string {
		return pick(
			`{"level":"error","message":"UpstreamError: 503 from edge_cdn\n    at fetch (client.js:41:9)\n    at retry (client.js:88:3)"}`,
			`{"level":"warn","message":"retrying upstream edge_cdn in 2s"}`,
			`{"level":"debug","message":"token cache hit ttl=284s"}`)
	}},
	{"device_gateway", "device_gateway.1." + task, func() string {
		return fmt.Sprintf("%s: %s %s", pick("DEBUG", "TRACE", "INFO", "WARN"),
			time.Now().Format("2006-01-02 15:04:05.000"),
			pick("Receiving message from dev-0042", "App install check: dev-0107", "slow consumer, 3 pending"))
	}},
	{"web_nginx", "web_nginx." + task + "." + task, func() string {
		return fmt.Sprintf(`192.0.2.%d - - "GET /%s HTTP/1.1" %s %d`, rand.IntN(250),
			pick("index.html", "app.js", "favicon-old.ico"), pick("200", "200", "304", "404"), rand.IntN(9000))
	}},
	{"edge_haproxy", "haproxy", func() string {
		return pick("Server be/app-2 is DOWN, reason: Layer4 timeout", "Server be/app-2 is UP, reason: Layer4 check passed")
	}},
}

func main() {
	root := flag.String("root", "/tmp/fakelogs", "directory to write into")
	rate := flag.Int("rate", 8, "lines per second, all services together")
	rotate := flag.Duration("rotate", 0, "rotate every file this often, 0 to never rotate")
	flag.Parse()

	lastRotate := time.Now()
	for range time.Tick(time.Second / time.Duration(*rate)) {
		s := services[rand.IntN(len(services))]
		p := filepath.Join(*root, s.name, s.name+".log")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if *rotate > 0 && time.Since(lastRotate) > *rotate {
			lastRotate = time.Now()
			for _, r := range services {
				q := filepath.Join(*root, r.name, r.name+".log")
				os.Rename(q, q+".1")
			}
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Fprintf(f, "%s node-%d %s[1519]: %s\n", time.Now().Format("Jan _2 15:04:05"), 1+rand.IntN(3), s.tag, s.line())
		f.Close()
	}
}
