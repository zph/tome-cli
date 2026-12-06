# Implementation Notes

Requirements live in [SPEC.md](SPEC.md). Code and tests are tagged with spec ids.

## Layout

- `cmd/root.go`: cobra root, flag/viper/env config (`TOME_*` and `<EXECUTABLE>_*`).
- `cmd/exec.go`: resolves `args` to a script under root and `syscall.Exec`s it.
  With hooks in `<root>/.hooks.d`, it execs `bash -c <wrapper>` (fallback `sh`).
- `cmd/hooks.go`: hook discovery plus wrapper script generation.
  - SHELLQ-001/002: all values rendered into the wrapper are quoted with
    `shellescape.Quote` (the `q` template func; env values via `quoteEnvAssignment`).
    `buildHookEnv` returns raw `KEY=value` pairs and its errors are propagated.
  - Sourced hooks use POSIX `.` (not `source`) so the `sh` fallback works.
- `cmd/lib.go`: shell completion (`ValidArgsFunctionForScripts`) and logger.
  - COMPDBG-004: debug output tolerates a failed `os.Stat`.
- `cmd/struct.go`: `Script` parsing (usage/help) and `Config`.
  - COMPSTAT-005: `IsDir`/`IsExecutable` return false on stat errors and log to
    stderr instead of printing to stdout.
- `cmd/completion.go`: completion script generation with executable renaming.
  - COMPGEN-003: `RenameWriter.Write` returns `len(p)`; generator errors propagate.
- `cmd/help.go`: `help` listing and per-script help (SYMLINK-001..003).

## Testing

- `make test-go`: Go unit and integration tests (`cmd/bugfix_test.go` covers SHELLQ/COMP* ids).
- `make test-e2e`: Bun (`bun:test`) blackbox tests in `test/`; Bun is pinned via Hermit. The example hooks write to
  `/tmp/tome-hook-test.txt`, so these fail in sandboxes that deny `/tmp` writes.
- `make test`: both.
- Tests must never call `ExecRunE` without `dryRun = true`. `syscall.Exec`
  replaces the test binary, which silently skips all later tests and still
  reports `ok`. Sanity check: `go test ./cmd -count=1 -v | grep -c -- '--- PASS'`
  should be about 60, not single digits.
- Under `sh` or bash POSIX mode, a sourced hook that can't be read makes the
  shell exit inside `. file` before the "sourcing failed" message prints. The
  exit status is still non-zero.

## Known open issues (not yet fixed)

- Mid-file failures inside a `.source` hook are ignored (`set -e` is suppressed
  inside `if ! . file`).
- `exec` env vars are appended after `os.Environ()`, so inherited duplicates win.
- `.tomeignore` is matched against absolute paths in some places and bare names in others.
- Several ignored errors: `alias` write/exec, `NewScript` parse, `scanner.Err()`, `BindPFlag`.
