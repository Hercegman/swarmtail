# Contributing

```
go test ./...
go run ./hack/fakelogs --root /tmp/fakelogs &
go run ./cmd/swarmtail --root /tmp/fakelogs
```

- A change to parsing needs a test case in `internal/parse/parse_test.go`.
- Fixtures use made-up data only: service names like `shop_api`, IPs from
  `192.0.2.0/24`, hosts under `example.com`. Never paste real log lines.
- New dependencies need a reason. The project builds with the standard
  library alone and that is a feature.
- Run `gofmt` and `go vet` before opening a pull request.
