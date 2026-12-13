# 0031. Install and release

## Status

Accepted, 2026-12-12. CP21, the last must-have before v0.1.0, is done (ADR 0032).

## Context

CP23's goal is that a stranger can install Diaspore and watch a bug replay within ten minutes. The build guide asks how people install it, `go install` or release binaries or both, and what goes in the README and in what order. design.md section 17 left the install choice open.

## Decision

**Both ways to install.** `go install github.com/ru-dr/diaspore/cmd/diaspore@latest` works for anyone with Go, needs nothing from us, and works today. Release binaries serve everyone else: GoReleaser builds Linux, macOS, and Windows on amd64 and arm64, with `CGO_ENABLED=0` and `-trimpath`, and attaches them with a checksums file to a GitHub release. `.github/workflows/release.yml` runs on a pushed `v*` tag: it runs the tests on the tagged commit, then GoReleaser with `.goreleaser.yaml`.

**The version a binary reports.** GoReleaser sets it with `-X main.version=v<tag>`. Any other build takes the module version Go recorded: the tag for `go install ...@v0.1.0`, or a pseudo-version naming the commit for `go build` in a checkout, such as `v0.0.0-20261213042004-135fc2e7ee4b`. Under `go test` it is `dev`. The version goes into every `.pappus` and into the coordinator's job (ADRs 0028 and 0030), so it says which build found a failure, and workers must be the same build.

**README order.** What Diaspore is, its status, then install, then a quickstart that finds the planted flush bug in `examples/kv` with one sweep and replays one `.pappus`. Three commands after the clone, and a few seconds of sweeping. How it works, the CLI, configuration, and the protocol come after, for readers who stayed.

## Consequences

Nobody needs Go to try a release, and contributors need nothing but Go. Binaries are not signed, so macOS asks before running a downloaded one. The release workflow first ran for v0.1.0 on December 13, 2026, and published the six archives and the checksums file; a dry run with `goreleaser release --snapshot --clean` before tagging catches config mistakes. The quickstart builds the kv floret with Go, so a release-binary user still needs Go for the example; prebuilt example florets would remove that.
