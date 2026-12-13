# 0017. Config file

## Status

Accepted, 2026-12-11 (proposed 2026-12-10). Merged in #35.

## Context

CP13 makes `diaspore.yaml` describe a whole run, so a run can be shared and repeated without a long command line. The build guide asks three things first: which fields are required and what the defaults are, how a bad field is reported so it can be fixed fast, and which YAML library to use. CP14, CP15, CP16, and CP19 all read this file, and a .pappus stores it, so its shape has to be pinned now.

## Decision

The file is the draft in build guide Appendix B. It lives in internal/config.

**Required:** `version` (must be 1), `nodes.count` (at least 1), `nodes.command`, and `run.duration` (more than 0). **Optional:** `nodes.timeout`, `network`, `workload`, `faults`, and `checkers`. The loader fills in no defaults, so the file a user reads is the run they get: a missing section stays empty, and a missing timeout stays 0, which the process driver reads as its 10 second default. The seed is not in the file. It comes from the command line, so one file can be swept across many seeds.

- `nodes.command` is either one string, the program, or a list: the program, then its arguments, such as `[node, ring.js]`. A single string is never split on spaces. A relative path with a slash, like `./kvnode`, starts at the config file's directory, so a run works from any folder. A bare name, like `node`, is found on PATH. Nodes are named `n1` to `nN`.
- `nodes.timeout` is optional: the real-time watchdog limit per reply from ADR 0010, such as `10s` or `2.5s`. Left out, the driver uses 10 seconds. It is real time, not virtual time, so it may be fractional and is not part of the trace.
- `network.delay` is the base delay range of every message (ADR 0018). Left out, it is `0s`.
- `workload` takes `type` (only `kv`), `clients`, and `ops`, each at least 1.
- `faults` is a list of rules, each starting with `fault:`. Each kind takes only its own fields: `delay` takes `amount` and an optional `chance` (default: every message), `drop` and `duplicate` take `chance`, and `crash` takes `every` and `restart_after`. `delay`, `drop`, and `duplicate` also take optional `from` and `to`: one node name or a list, each from `n1` to `nN`, matching any node when left out (ADR 0018). CP14 and CP15 add fields and the `partition` kind here.
- `checkers` lists names from `acked-writes` and `linearizability`, each at most once. Checkers need a `workload`, since they read the client history.

**Times** are written with a unit, such as `120s`, `50ms`, or `1m30s`, and are turned into virtual microseconds. A number with no unit, a space, a negative value, or anything finer than a microsecond is refused. A **range** is `min-max`, such as `1ms-50ms`, smallest first. A single time like `5s` is a range from 5s to 5s. A `crash.every` range must start above 0. A **chance** is a number from 0 to 1, so 2% is `0.02`.

**Errors.** Every mistake in the file is reported at once, one per line, as `file:line:col: field.path: what is wrong`, and says what is allowed. For example: `diaspore.yaml:6:13: run.duration: "5 seconds" is not a duration; write a number and a unit with no space, like 120s, 50ms, or 1m30s`. Unknown fields, fields listed twice, and a second YAML document are all errors. To get the line and field into every message, the loader walks the YAML node tree by hand rather than decoding straight into structs.

**Library.** go.yaml.in/yaml/v3, the YAML organization's maintained fork of gopkg.in/yaml.v3, which was archived in 2025. It has the same API, and Diaspore uses only its node tree. go.yaml.in/yaml/v4 is newer, but its API changed and nothing here needs it.

**In a .pappus**, the resolved config is written as JSON with the same field names, and times and ranges keep their units, such as `"2m0s"` and `"1ms-50ms"`, so it reads back to the same config.

## Consequences

A typo fails fast and points at the exact line, and nothing in the file is ever silently ignored. The cost is that every new field, in CP14, CP15, CP16, or later, must be added to the loader by hand, along with its own error messages. A file written for a newer Diaspore with new fields is refused by an older one, which is the safe direction.

Chances are stored as float64. That is fine for a config, but CP14 must turn each chance into a draw from the seed in a way that gives the same answer on every OS.
