# Changelog

## [0.2.1] - 2026-12-20

### Fixed
- False WARNING / CRITICAL on the age of the last sync while the selected source has had no good sample for hours (samples rejected for a high delay) and the combined sources keep answering: the freshest sample of a selected or combined source (`chronyc -c sources`) now counts as well as the last clock update, and the offset of the clock from that source is checked against `--warn-offset` / `--crit-offset`.

## [0.2.0] - 2026-11-02

### Changed
- Rewritten in Go: static binary `check-chrony` (was `check-chrony.rb`), no Ruby runtime, one asset for every Debian release.
- The offset checked is the current offset of the system clock (`System time`) instead of `Last offset`.
- Clock not synchronised and chronyd stopped/unreachable are CRITICAL (were OK / UNKNOWN).
- `--chronyc-cmd` defaults to `chronyc` in `PATH`.
- Every option can be set with a `CHECK_CHRONY_*` environment variable.

### Added
- `--warn-age` / `--crit-age`: age of the last clock update (catches unreachable NTP servers).
- `--timeout` for `chronyc`.

### Removed
- `--warn-stratum` / `--crit-stratum`.

## [0.1.1]

Last Ruby version.
