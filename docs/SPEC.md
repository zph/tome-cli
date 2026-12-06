# tome-cli EARS Specifications

Requirement ids are sequential across this whole file. Tag the code and tests
that implement a requirement with its id.

Existing symlink requirements (SYMLINK-001..006) are documented inline in
`cmd/help.go` and `cmd/symlink_test.go`.

## Hook wrapper shell safety

- **SHELLQ-001**: WHEN `exec` generates the hook wrapper script, the system SHALL
  shell-quote every interpolated value (environment values, hook paths, hook
  names, script path, script arguments) so that no value is evaluated by the
  shell (no command substitution, variable expansion, or word splitting).
- **SHELLQ-002**: WHEN a script argument, root path, or script path contains shell
  metacharacters (`"`, `'`, `$`, backtick, space), the wrapper script SHALL run
  without a syntax error AND the target script SHALL receive the arguments and
  `TOME_SCRIPT_ARGS` byte-for-byte as given.

## Shell completion

- **COMPGEN-003**: WHEN `completion <shell>` is run with an executable name of any
  length, the system SHALL write the renamed completion script without panicking,
  AND the renaming writer SHALL report the number of input bytes consumed.
- **COMPDBG-004**: WHILE debug mode is enabled, WHEN completion is requested for a
  path that does not exist, the system SHALL NOT panic.
- **COMPSTAT-005**: WHEN the scripts root contains an entry that cannot be stat'ed
  (e.g. a broken symlink), completion SHALL omit that entry, SHALL NOT panic, AND
  SHALL NOT write error text to stdout.
