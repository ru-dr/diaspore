# 0011. Floret Process Driver

## Status

Accepted, 2026-12-02

## Context

CP8 starts a floret as a real OS process and talks to it over pipes. Three things can go wrong quietly here: a reply lost when the process exits, a huge reply read into memory or silently cut off, and floret debug output mixed into the protocol stream. Any of them would make a run fail in a way nobody can explain.

## Decision

One `Process` in `internal/floret` owns a floret's OS process and all three pipes.

Stdout uses a pipe Diaspore creates itself, not `cmd.StdoutPipe`. `Wait` closes a pipe it created as soon as the process exits, which can drop a reply the floret wrote just before exiting. With our own pipe, every byte written is read before we see the end of it.

Replies are read with `bufio.Reader` up to the newline, with a cap of 1 MiB per line. A longer line is a protocol error. We rejected `bufio.Scanner`, which stops at 64 KB by default, and an unlimited read, which lets one broken floret use unbounded memory. The cap is now part of PROTOCOL.md.

Stderr goes to a writer the caller chooses, such as a file per floret. The driver also keeps the last 20 lines, so every floret error shows them.

`Close` shuts stdin, waits up to 2 seconds for the floret to exit, then kills it. `Kill` is immediate, the same as a crash. Both always reap the process.

## Consequences

Florets exiting, sending garbage, or sending oversized replies all fail with an error that names the floret, its exit code and its recent stderr, but a floret can never reply with more than 1 MiB on one line, and the driver uses goroutines and real time, which is allowed only here and never inside the event loop.
