# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.0.0] - 2026-11-28

### Added

- GitHub Actions workflow that builds and publishes the multi-arch container image to GHCR when a version tag is pushed.
- Weekly GitHub Actions workflow that removes untagged images older than 30 days.
- `FORWARD_QUERY` to pass the query string of a request on to the target URL.
- `BIND_ADDRESS` to choose the listening address.
- Expiry values may use `Z` or a `+hh:mm` offset.
- Tests, run during the image build.

### Changed

- Rewritten in Go. The image contains only a static binary and the license; Nginx, Bash, jq and inotify-tools are gone.
- Redirects use status 302 instead of 301.
- `/` returns 404 unless `HOME_REDIRECT_URL` is set; it no longer defaults to https://itefix.net.
- Query strings and one trailing slash no longer cause a 404.
- Changes, including those made by the commands, apply within about a second.
- Entries with an expiry that cannot be parsed are skipped; before, they redirected without expiring.
- Short codes that differ only in case are rejected as duplicates.
- A file that becomes invalid keeps its previously loaded entries.
- The commands accept only file names that end in `.json` and do not start with a dot.
- The server exits if a setting is invalid.
- Logs go to standard output.
- The summary line of `list_urls` counts "Invalid" entries, and counts as "No expiry" only active ones without an expiry.

### Removed

- The shell scripts and the Nginx configuration.
- Expiry formats other than ISO 8601 and `@timestamp`, such as `2026.12.31-23:59`, `202612312359` or a time without a date.

### Fixed

- Expired URLs kept redirecting until a file changed or the container restarted.
- A `$` in a target URL, a long short code, or codes differing only in case produced an invalid Nginx configuration, which blocked further updates and prevented a restart.
- Simultaneous `add_url` or `delete_url` runs could overwrite each other's changes.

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

[2.0.0]: https://github.com/itefix/ishrink/releases/tag/2.0.0
