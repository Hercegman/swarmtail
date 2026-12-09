# swarmtail

[![ci](https://github.com/Hercegman/swarmtail/actions/workflows/ci.yml/badge.svg)](https://github.com/Hercegman/swarmtail/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/Hercegman/swarmtail)](https://github.com/Hercegman/swarmtail/releases)
[![license](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

Follow the logs of every service at once, as one colored stream.

![swarmtail output](docs/demo.svg)

- The badge is the log level or the HTTP status. Errors and every failed
  call (4xx, 5xx) are red, warnings yellow, 2xx green, 3xx cyan.
- Each service keeps its own color between runs.
- One static binary, no dependencies, no config, no network access, nothing
  written to disk.

## Install

Download the archive for your platform from the
[releases page](https://github.com/Hercegman/swarmtail/releases), then:

```
sha256sum -c checksums.txt --ignore-missing
tar xzf swarmtail_*_linux_amd64.tar.gz
sudo install -m 0755 swarmtail /usr/local/bin/
```

The binary is static. For a server without internet access, verify it on
your workstation and copy it over with `scp`.

With Go installed: `go install github.com/Hercegman/swarmtail/cmd/swarmtail@latest`

## Use

```
swarmtail                              # everything, live
swarmtail 'shop_*' -x '*exporter*'     # some services
swarmtail -l warn                      # warnings, errors, failed calls
swarmtail -g 'timeout|refused' -n 50   # regex, with the last 50 lines
swarmtail --replicas --nodes           # [shop_api.2@node-3]
swarmtail --no-follow -o json | jq .   # machine readable
```

`swarmtail --help` lists every flag.

## What it reads

A tree written by rsyslog from the Docker syslog log driver:

```
/var/log/docker/<stack>_<service>/<stack>_<service>.log
```

Use `--root` (or `SWARMTAIL_ROOT`) for another location. No setup is
needed: every directory with a `*.log` file is a service.

- Lines are expected as `Mon D HH:MM:SS host tag[pid]: message` or with an
  ISO timestamp. Replica and node come from the tag and the host field.
- Levels are found in JSON (`level`), logfmt (`level=`), leading markers
  (`ERROR:`, `[warn]`, `[INF]`), and the native formats of nginx,
  PostgreSQL, Redis, NATS, OpenSearch and Python logging. Statuses are
  found in access log lines and JSON (`status`).
- The service name comes from the swarm task name in the syslog tag when
  there is one, otherwise from the directory name.
- Directories named after a 12 character container ID are skipped unless
  `--all` is given.
- A directory whose name was cut at 32 characters by syslog is merged with
  its full-length twin.
- Rotation by rename and by copytruncate is followed. New services are
  picked up within a few seconds.

Reading needs the group that owns the log files (often `adm`), not root.

## Safety

Log content is written by whoever talks to your services. Control
characters and terminal escape sequences in messages and names are printed
as visible text, never interpreted. Symlinks are not followed and only
regular files inside the root are opened.

## Build

```
CGO_ENABLED=0 go build -trimpath -o swarmtail ./cmd/swarmtail
go test ./...
```

Try it without a cluster:

```
go run ./hack/fakelogs --root /tmp/fakelogs &
go run ./cmd/swarmtail --root /tmp/fakelogs
```

## Not yet

Reading straight from the Docker API, `--since` over rotated `.gz` files,
custom level rules in a config file, an interactive mode.

## More

[Security](SECURITY.md), [contributing](CONTRIBUTING.md), [changelog](CHANGELOG.md).

## License

Apache-2.0
