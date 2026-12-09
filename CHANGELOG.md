# Changelog

## 0.1.0 - 2026-12-09

- Follow every `*.log` file under a per-service log tree as one stream.
- Level and HTTP status badges, stable per-service colors.
- Filters by service glob, level and regex. `--tail`, `--no-follow`.
- Replica and node in the prefix with `--replicas` and `--nodes`.
- JSON output.
- Rotation by rename and by copytruncate.
- Levels from PostgreSQL, Redis, NATS, OpenSearch and Python log formats.
- Service name taken from the swarm task tag when the directory name
  leaves the stack out.
