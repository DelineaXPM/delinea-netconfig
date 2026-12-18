# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- `check`: each failed probe now has a one-line reading of what it likely means, such as "the port is open but the TLS request got no reply; likely SSL inspection, IPS or a hostname-based firewall rule".
- `check`: a new "Action required" section groups the failures by cause. For each cause it lists the affected endpoints, explains what the failure means and says what the network team should do.
- `check`: a TLS timeout, a connection closed during the handshake, a handshake alert, and a non-TLS reply are now reported separately. Refused, timed-out and unreachable TCP connections are also told apart.
- `check`: lines now show the IP address the connection was made to. Successful handshakes show the negotiated TLS version and cipher. Untrusted or mismatched certificates show their subject and issuer, so an inspection CA can be recognized.

### Changed
- `check`: a DNS failure no longer repeats its explanation on each TCP line it caused.
- `check`: durations of a second or more are shown in seconds.

## [1.9.1] - 2026-05-15

### Fixed
- `info --updates`: changelog endpoint path updated from `/network-requirements-changelog` to `/network-requirements/changelog` to match server-side change

## [1.9.0] - 2026-05-14

### Added
- `check` subcommand: probe DNS resolution, TCP reachability, and TLS handshake against the endpoints declared in network-requirements.json. Supports `--region`, `--service`, `--tenant`, `--timeout`, `--concurrency`, and `--insecure`. Exits non-zero on any failed probe so it can gate firewall-readiness scripts.

## [1.8.1] - 2026-04-14

### Fixed
- CSV converter: use semicolon separator for multi-port values to prevent Excel from misinterpreting as numbers

## [1.8.0] - 2026-03-28

### Added
- Trivy security scanning in CI pipeline (dependency vulnerabilities + secret detection on every PR/push)
- One-time git history secrets audit workflow (`secrets-audit.yml`) using Trivy
- SHA256 checksum verification in install script before extracting downloaded binary
- `SECURITY.md` with vulnerability reporting instructions
- TUI: In-app diff — press `d` in browser to pick a second file and compare versions without restarting
- TUI: Esc cancels the export form and returns to the previous screen
- TUI: Export filename extension auto-updates when changing the output format

### Changed
- Pin Docker base image from `alpine:latest` to `alpine:3.21` for reproducible builds

### Fixed
- TUI: Tab bar alignment — All/Outbound/Inbound tabs now render side by side (not stacked) with consistent underline height

## [1.7.1] - 2026-03-16

### Fixed
- Install script now shows detailed error output (raw API response, possible causes) when GitHub API fails to return a version
- Docker README example updated to use URL-based command by default; local file example moved to secondary with clarifying note

## [1.7.0] - 2026-03-16

### Changed
- Repository migrated from `DelineaLaari/delinea-netconfig` to `DelineaXPM/delinea-netconfig`
- Go module path updated from `github.com/DelineaXPM/delinea-platform/delinea-netconfig` to `github.com/DelineaXPM/delinea-netconfig`
- All documentation, CI/CD, install script, and GoReleaser config updated to reference new repository location
- Docker images now published to `ghcr.io/delineaxpm/delinea-netconfig`
- README table of contents added

## [1.6.0] - 2026-03-13

### Changed
- All `setup.delinea.app` URLs now use extension-free paths (`/network-requirements` and `/network-requirements-changelog`) — the server supports content negotiation without file extensions

### Removed
- `CLAUDE.md` and `PLAN.md` removed from version control (added to `.gitignore`) — internal development docs not intended for public consumption

### Fixed
- Stale absolute path in `TESTING.md` corrected to use the project directory name

## [1.5.0] - 2026-03-13

### Added
- `info --raw` flag: fetches and pretty-prints the raw network requirements JSON (equivalent to `curl -s URL | jq .`); works with a local file argument or defaults to `setup.delinea.app`

## [1.4.0] - 2026-03-13

### Changed
- `convert`, `validate`, `tui`, and `info` commands now default to `https://setup.delinea.app/network-requirements` when neither `-f` nor `-u` is specified — no flags required for the common case

## [1.3.0] - 2026-03-11

### Added
- **`tui` command** — full interactive terminal UI powered by Bubble Tea + Bubbles + Lip Gloss + Huh
  - **Browser screen**: scrollable, filterable entry list with outbound/inbound tab toggle (`tab`), live text filter (`/`), region filter (`r` to type, `x` to clear), and key navigation (`j`/`k`)
  - **Detail screen**: full entry detail with scrollable viewport, copy IPs to clipboard (`c`)
  - **Export screen**: interactive huh form to choose format, scope (all/filtered/service), tenant, region, and output file — with spinner while writing
  - **Diff screen**: tabbed diff view (All/Added/Removed/Modified) with colour-coded entries (green `+`, red `-`, yellow `~`), launched with `--diff old.json new.json`
  - **File picker screen**: shown when no `-f` flag is given — browse to any `.json` file
  - `-f/--file` flag to load a local file directly, `-u/--url` flag to load from a remote URL
- **`internal/differ` package** — extracted diff comparison logic (`Compare`, `EntryKey`, `EntriesEqual`, `SortEntries`) into a shared package used by both the `diff` CLI command and the TUI diff screen
- `tui` and `tui-diff` Makefile targets for quick development iteration

## [1.2.1] - 2026-03-11

### Changed
- Replaced archived `gopkg.in/yaml.v3` with actively maintained `github.com/goccy/go-yaml`

### Added
- Tests for `parser.Parse` covering v1 format, v2 format, missing version, invalid JSON, and empty input
- Tests for `runDiff` command covering added/removed entries, summary-only flag, identical files, missing files, and invalid JSON

### Fixed
- Lint: unchecked `w.Write` return values in `info_test.go` httptest handlers

## [1.2.0] - 2026-03-11

### Added
- `--region` / `-r` flag on `convert` command to filter output to global + region-specific rules (e.g. `--region eu`, `--region au`)

## [1.1.2] - 2026-03-11

### Fixed
- Tenant substitution (`--tenant`) no longer replaces `<tenant>` in descriptions — only applied to values (hostnames/IPs)

## [1.1.1] - 2026-03-11

### Added
- Tests for `info --updates` and `info --latest` flags using httptest mock server
- Tests for fetch error handling on both flags

### Fixed
- Support for new network-requirements.json v2 format (`items` array with `id`, flat `ports`, `protocol` fields)
- Backward compatibility preserved for old v1 format (`tcp_ports`/`udp_ports`, nested `ports`, map-based services)
- Parsing of v2 format with empty `items` array (e.g., `"inbound": {"items": []}`)

## [1.1.0] - 2026-03-11

### Added
- `info --updates` flag to fetch and display the network requirements changelog from Delinea
- `info --latest` flag to check the latest published version of network requirements
- `info --tenant` flag for tenant-specific URL construction (e.g., `https://<tenant>.delinea.app`)

### Changed
- Updated default network requirements URL from `provisioning.delinea.app/.well-known/network-requirements.json` to `setup.delinea.app/network-requirements.json`
- Removed all "NEW" markers from README.md (features are now established)
- `info` command file argument is now optional when using `--updates` or `--latest`

### Fixed
- CI badge in README.md pointing to wrong repository

## [1.0.5] - 2026-02-11

### Fixed
- Install script repository references (updated from DelineaXPM/delinea-platform to DelineaXPM/delinea-netconfig)

## [1.0.4] - 2026-02-11

### Added
- OCI labels for Docker images (`org.opencontainers.image.description`, `source`, `licenses`)

### Fixed
- Docker image "No description provided" message on GitHub Container Registry

## [1.0.3] - 2026-02-11

### Changed
- Updated release notes: removed Homebrew tap, added Docker installation instructions
- Reverted incorrect rlcp field in GoReleaser config
- Fixed GoReleaser deprecation warnings

## [1.0.2] - 2026-02-10

### Fixed
- Reverted incorrect rlcp field in GoReleaser config

## [1.0.1] - 2026-02-10

### Fixed
- Disabled Homebrew tap publishing (not yet available)

## [1.0.0] - 2026-02-10

### Added
- **Cisco ACL converter** - Generate Cisco IOS ACL format with wildcard mask support
- **PAN-OS XML converter** - Generate Palo Alto Networks XML configuration
- **`diff` command** - Compare two versions of network requirements files
- **`info` command** - Show statistics and analysis of network requirements
- **Shell completion** - Auto-completion for bash, zsh, fish, and PowerShell
- **Ansible converter** - Generate Ansible variables for automation playbooks
- **AWS Security Group converter** - Generate AWS Security Group JSON
- **GoReleaser** - Automated multi-platform binary releases (Linux, macOS, Windows, FreeBSD)
- **Docker images** - Multi-arch container images (amd64, arm64) on GHCR
- **MIT License**
- 100+ unit tests with race detection
- 7 integration tests with golden file validation
- CI/CD pipeline with GitHub Actions
- Deterministic, sorted output for consistent diffs and testing

### Features
- CSV, YAML, Terraform, Ansible, AWS SG, Cisco ACL, PAN-OS XML output formats
- Tenant substitution (`--tenant` flag) to replace `<tenant>` placeholders
- Flexible input from local files (`-f`) or remote URLs (`-u`)
- JSON structure validation
- Multiple format output in a single command
- Output to file (`-o`) or directory (`--output-dir`)
- Verbose (`-v`) and quiet (`-q`) modes

### Fixed
- Terraform output ordering for consistent golden file tests
- CI failures with missing cmd directory and linting errors
- GoReleaser config: removed unsupported alternative_names field
- Docker image registry references
- Repository name references in release config

[1.7.1]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.7.0...v1.7.1
[1.7.0]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.2.1...v1.3.0
[1.2.1]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.1.2...v1.2.0
[1.1.2]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.1.1...v1.1.2
[1.1.1]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.0.5...v1.1.0
[1.0.5]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.0.4...v1.0.5
[1.0.4]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.0.3...v1.0.4
[1.0.3]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.0.2...v1.0.3
[1.0.2]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/DelineaXPM/delinea-netconfig/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/DelineaXPM/delinea-netconfig/releases/tag/v1.0.0
