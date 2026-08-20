# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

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
