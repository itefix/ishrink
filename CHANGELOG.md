# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.5] - 2026-11-20

### Changed
- The homepage (`/`) now redirects (301) to https://itefix.net instead of returning 404. The target is configurable via the `HOME_REDIRECT_URL` environment variable.

## [1.0.4] - 2026-08-20

### Added
- `add_url` gains a `--verbose` flag to show the full output (added mapping, config regeneration log, current mappings). Without it, `add_url` prints only the short URL — this now also covers `generate_redirects.sh`'s per-entry log lines, which were previously always printed since `add_url` calls it internally to regenerate the Nginx map after every add.

## [1.0.3] - 2026-08-20

### Fixed
- `--expiry` values in ISO 8601 format (with a `T` date/time separator) are now parsed correctly. The container's `date` (BusyBox, from the `nginx:alpine` base image) rejects the literal `T` that GNU `date` on a dev host accepts, so all valid ISO 8601 expiry timestamps were being rejected by `add_url`, and could silently fail to expire in `generate_redirects` / `list_urls`. Affected: `add_url.sh`, `generate_redirects.sh`, `list_urls.sh`.

## [1.0.2] - 2026-08-20

### Added
- `list_urls` now lists the JSON file names under `/app/urls` when called without a file argument.

## [1.0.1] - 2026-08-20

### Changed
- `add_url` now prints only the resulting short URL instead of a verbose summary and mapping list.
- HTTP port is now configurable via the `HTTP_PORT` environment variable.

### Fixed
- `/` now returns 404 instead of the default Nginx welcome page.

## [1.0.0] - 2026-03-17

### Added
- Initial release: Docker-based URL shortener using Bash, Nginx, and JSON configuration files.
- `add_url`, `delete_url`, and `list_urls` tools for lifecycle management.
- Nginx map-based O(1) redirect routing with automatic config regeneration via `inotifywait`.
