# Security

## Reporting

Report vulnerabilities privately through
[GitHub security advisories](https://github.com/Hercegman/swarmtail/security/advisories/new).
Do not open a public issue. Expect a first answer within 7 days.

Only the latest release is supported.

## What swarmtail guarantees

- Log content and service names are treated as untrusted input. Control
  characters, terminal escape sequences and invisible Unicode format
  characters are never passed to the terminal.
- It only reads. Nothing is written to disk and nothing is executed.
- It makes no network connections.
- It opens regular files inside the log root only. Symlinks are not followed.
- One line is capped at 16 KiB, so a single line cannot exhaust memory.

A way to break any of these is a vulnerability.

## What it does not do

It does not redact secrets. Tokens or passwords that services write to
their logs are shown as they are.
