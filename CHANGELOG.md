# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.0.1] - 2026-12-15

### Fixed
- Module LESS files such as Hyvä email styles now resolve relative imports from the active theme and Magento's
  shared library when no module-specific partial exists.

## [1.0.0] - 2026-12-15

### Added
- `--add-brotli-files` generates `.br` companions for deployed assets at maximum Brotli quality (11),
  including generated assets, symlink modes and themes deployed with `--luma-dispatch`.
- `--strict-less` makes LESS compilation errors fail the deployment.

### Changed
- LESS compilation errors are reported without failing the deployment by default, matching `bin/magento`.
- JavaScript minification uses a Go port of Magento's JShrink minifier, preserving variable names and
  arguments needed by RequireJS and code using `eval`.

### Fixed
- `pub/static/deployed_version.txt` is now written atomically and only after a successful deploy, so a failed
  deploy no longer publishes a new content version pointing at incomplete assets.
- GitHub release notes no longer include changelog link references.

## [0.1.0] - 2026-11-27

First release: a fast replacement for `bin/magento setup:static-content:deploy` for Hyvä and Luma themes.

### Added
- PHTML template minification into `var/view_preprocessed/pub/static`, like `bin/magento setup:static-content:deploy`.
  Without it, Magento fails in production mode with `dev/template/minify_html` enabled (missing `root.phtml`).
- `--html-minify=auto|on|off` (`auto` by default) and `--no-html-minify` (now functional).
- `--html-minifier=php|go`: Magento's own minifier (default) or a byte-identical built-in Go port.
- GitHub releases with prebuilt binaries for linux/amd64, linux/arm64 and darwin/arm64.

### Changed
- The PHP LESS compiler (`wikimedia/less.php`) is the default.

### Fixed
- `requirejs-min-resolver.js` is included in the SRI hashes for Magento 2.4.9 and Mage-OS 3+.

[Unreleased]: https://github.com/yireo/go-static-deploy/compare/v1.0.1...HEAD
[1.0.1]: https://github.com/yireo/go-static-deploy/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/yireo/go-static-deploy/compare/v0.1.0...v1.0.0
[0.1.0]: https://github.com/yireo/go-static-deploy/releases/tag/v0.1.0
