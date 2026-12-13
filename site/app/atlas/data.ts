// Diaspore architecture map. Box positions set where each box sits inside its zone.

export type Node = { id: string; label: string; sub: string; g: string; x: number; y: number; file: string; what: string; takes: [string, string][]; gives: [string, string][]; uses: string[]; steps: string[]; code?: { title: string; src: string }; example?: { in: string; out: string } };
export type Edge = { from: string; to: string; label: string; main: boolean; both: boolean; dashed: boolean; bend: number };

export const ZONES: { key: string; label: string }[] = [
  {
    "key": "input",
    "label": "You give"
  },
  {
    "key": "world",
    "label": "Seeded world"
  },
  {
    "key": "engine",
    "label": "Engine"
  },
  {
    "key": "boundary",
    "label": "Process boundary"
  },
  {
    "key": "florets",
    "label": "Florets · OS processes"
  },
  {
    "key": "verdict",
    "label": "Verdict and outputs"
  },
  {
    "key": "scale",
    "label": "Scale"
  }
];

export const GROUPS: { label: string; note: string; members: string[] }[] = [
  {
    "label": "Setup",
    "note": "what you give a run",
    "members": [
      "input"
    ]
  },
  {
    "label": "Diaspore core",
    "note": "one process, one thread, fully deterministic",
    "members": [
      "world",
      "engine"
    ]
  },
  {
    "label": "Florets and protocol",
    "note": "your code in separate processes, behind a strict line protocol",
    "members": [
      "boundary",
      "florets"
    ]
  },
  {
    "label": "Results",
    "note": "judge the run, replay it, sweep many seeds",
    "members": [
      "verdict",
      "scale"
    ]
  }
];

export const NODES: Node[] = [
  {
    "id": "cli",
    "label": "CLI",
    "sub": "run · dandelion · replay · check-determinism",
    "g": "input",
    "x": 170,
    "y": 350,
    "file": "cmd/diaspore/",
    "what": "The diaspore binary's commands. Each one is a different way of driving the same simulation engine.",
    "takes": [
      [
        "argv",
        "the command and its flags, like run -seed 8837421"
      ],
      [
        "diaspore.yaml",
        "path from -config, default ./diaspore.yaml"
      ],
      [
        "file.pappus",
        "for replay only"
      ]
    ],
    "gives": [
      [
        "exit code",
        "0 = every seed passed, 1 = a seed failed, 2 = setup or usage error"
      ],
      [
        "stdout",
        "a short summary: seed, steps, pass or the failure reason"
      ],
      [
        "files",
        "trace.jsonl and history.jsonl for one run; a .pappus per failing seed and sweep.json for a sweep, under runs/"
      ]
    ],
    "uses": [
      "Config loader",
      "run.Seed",
      "Dandelion",
      "Replay",
      "Coordinator"
    ],
    "steps": [
      "Parse the command and flags.",
      "Load and check diaspore.yaml.",
      "run: one seed. dandelion: a seed range across workers. replay: read a .pappus and rerun it. check-determinism: run one seed twice and diff. coordinator and worker: a sweep across machines.",
      "Print the result and exit with the matching code."
    ],
    "code": {
      "title": "cmd/diaspore/main.go (main, trimmed)",
      "src": "switch args[0] {\ncase \"run\":\n\treturn runCmd(args[1:], stdout, stderr)\ncase \"dandelion\":\n\treturn dandelionCmd(args[1:], stdout, stderr)\ncase \"replay\":\n\treturn replayCmd(args[1:], stdout, stderr)\ncase \"coordinator\":\n\treturn coordinatorCmd(args[1:], stdout, stderr)\ncase \"worker\":\n\treturn workerCmd(args[1:], stdout, stderr)\ncase \"check-determinism\":\n\treturn checkDeterminism(args[1:], stdout, stderr)\n}"
    },
    "example": {
      "in": "$ diaspore run -config examples/kv/diaspore.yaml -seed 1",
      "out": "seed 1: queue empty at 59441011 us after 1152 steps\ntrace: runs/seed-1/trace.jsonl\nsha256: a30bf8b25ee0…\nacked-writes: FAIL, 1 violations\n  get by c3 (req 35) of \"k4\" at 2143922 returned \"c3-25\", but put \"c2-33\" by c2 was acked at 1096516"
    }
  },
  {
    "id": "yaml",
    "label": "diaspore.yaml",
    "sub": "the run's setup",
    "g": "input",
    "x": 170,
    "y": 520,
    "file": "internal/config/config.go",
    "what": "One YAML file that describes a whole run: the floret program, how many copies, the workload, the faults, the checkers and the run length.",
    "takes": [
      [
        "diaspore.yaml",
        "YAML text, version 1"
      ]
    ],
    "gives": [
      [
        "config.Config",
        "the resolved config: every field checked, every default filled, durations in µs, chances in ppm"
      ],
      [
        "errors",
        "all problems at once, each with line, column and field path"
      ]
    ],
    "uses": [
      "goccy/go-yaml in strict mode",
      "registries for workload types, fault kinds and checkers"
    ],
    "steps": [
      "Decode the YAML into Go structs. Unknown keys are errors.",
      "Turn durations (120s, 1ms-50ms) into microseconds and chances (0.02) into parts per million.",
      "Fill defaults (watchdog 10s) and validate each section with its own type's rules.",
      "Return the resolved config. It drives the run and is copied into every .pappus."
    ],
    "example": {
      "in": "version: 1\nflorets: { command: [\"./kvnode\"], count: 3 }\nrun: { duration: 120s }\nfaults:\n  - { fault: drop, chnace: 0.02 }",
      "out": "diaspore.yaml:5:20: faults[0]: unknown field \"chnace\"\n  did you mean \"chance\"?"
    }
  },
  {
    "id": "seed",
    "label": "Master seed",
    "sub": "one uint64",
    "g": "input",
    "x": 170,
    "y": 180,
    "file": "internal/seed/seed.go",
    "what": "The one number that decides every random choice in a run. Same seed, same run.",
    "takes": [
      [
        "--seed",
        "a number from the command line, or one seed from a sweep range"
      ]
    ],
    "gives": [
      [
        "seed.Source",
        "the root that hands out one named random stream per purpose"
      ]
    ],
    "uses": [
      "seed.NewSource"
    ],
    "steps": [
      "Read the seed from --seed, or take the next one from --seeds 1-500.",
      "Build a seed.Source from it. Nothing draws from the master seed directly.",
      "Save it in the .pappus so the run can be replayed."
    ],
    "code": {
      "title": "internal/seed/seed.go (main)",
      "src": "type Source struct {\n\tmasterSeed uint64\n\tstreams    map[string]*rand.Rand\n}\n\nfunc NewSource(masterSeed uint64) *Source {\n\tsMap := make(map[string]*rand.Rand)\n\treturn &Source{\n\t\tmasterSeed: masterSeed,\n\t\tstreams:    sMap,\n\t}\n}"
    },
    "example": {
      "in": "--seed 8837421",
      "out": "src := seed.NewSource(8837421)"
    }
  },
  {
    "id": "streams",
    "label": "Seed streams",
    "sub": "one generator per purpose",
    "g": "world",
    "x": 580,
    "y": 180,
    "file": "internal/seed/seed.go",
    "what": "Turns the master seed into a separate random generator for each purpose, so changing one part of a run never shifts the random numbers of another.",
    "takes": [
      [
        "masterSeed",
        "uint64"
      ],
      [
        "name",
        "a fixed purpose name: delay, drop, workload, floret/3 …"
      ]
    ],
    "gives": [
      [
        "*rand.Rand",
        "a PCG generator for that name, the same one on every call"
      ]
    ],
    "uses": [
      "crypto/sha256",
      "encoding/binary (big-endian)",
      "math/rand/v2 PCG"
    ],
    "steps": [
      "If this name already has a stream, return it.",
      "Build the input: master seed as 8 big-endian bytes, then the name's bytes.",
      "SHA-256 the input. Read bytes 0–7 and 8–15 as two big-endian uint64 values.",
      "Seed rand.NewPCG with them, cache the generator under the name and return it."
    ],
    "code": {
      "title": "internal/seed/seed.go (main)",
      "src": "func (s *Source) Stream(name string) *rand.Rand {\n\tif existing, ok := s.streams[name]; ok {\n\t\treturn existing\n\t}\n\n\tinput := make([]byte, 8)\n\tbinary.BigEndian.PutUint64(input, s.masterSeed)\n\tinput = append(input, name...)\n\n\tdigest := sha256.Sum256(input)\n\tseedHi := binary.BigEndian.Uint64(digest[0:8])\n\tseedLo := binary.BigEndian.Uint64(digest[8:16])\n\n\tgen := rand.New(rand.NewPCG(seedHi, seedLo))\n\ts.streams[name] = gen\n\treturn gen\n}"
    },
    "example": {
      "in": "src := seed.NewSource(8837421)\nd := src.Stream(\"delay\").IntN(50_000)\nw := src.Stream(\"workload\").IntN(3)",
      "out": "d and w are the same on every machine, every run.\nAdding src.Stream(\"duplicate\") later does not change d or w."
    }
  },
  {
    "id": "clock",
    "label": "Virtual clock",
    "sub": "int64 microseconds",
    "g": "engine",
    "x": 990,
    "y": 180,
    "file": "internal/sim/clock.go",
    "what": "Diaspore's own time. A number in microseconds that only the main loop moves. It never reads a wall clock.",
    "takes": [
      [
        "advanceTo(t)",
        "the time of the event the loop just popped"
      ]
    ],
    "gives": [
      [
        "Now()",
        "the current virtual time, vtime.Time"
      ],
      [
        "ErrBackward",
        "if asked to move back"
      ]
    ],
    "uses": [
      "errors (no time package at all)"
    ],
    "steps": [
      "Starts at 0.",
      "The loop calls advanceTo with each popped event's time, so time jumps straight to the next event.",
      "Moving backwards returns ErrBackward.",
      "advanceTo is unexported, so only package sim can move time. Everyone else can read Now()."
    ],
    "code": {
      "title": "internal/sim/clock.go (main)",
      "src": "// Time is virtual time in microseconds.\ntype Time int64\n\nvar ErrBackward = errors.New(\"clock cannot move backward\")\n\ntype Clock struct {\n\tcurrTime Time\n}\n\nfunc (c *Clock) Now() Time {\n\treturn c.currTime\n}\n\nfunc (c *Clock) advanceTo(t Time) error {\n\tif t < c.currTime {\n\t\treturn ErrBackward\n\t}\n\tc.currTime = t\n\treturn nil\n}"
    },
    "example": {
      "in": "c.advanceTo(1250); c.advanceTo(21250); c.advanceTo(900)",
      "out": "Now() = 21250, then ErrBackward"
    }
  },
  {
    "id": "queue",
    "label": "Event queue",
    "sub": "earliest first",
    "g": "engine",
    "x": 990,
    "y": 350,
    "file": "internal/sim/queue.go",
    "what": "Holds everything scheduled for the future: message arrivals, timers, client requests, crashes and restarts.",
    "takes": [
      [
        "push(Event)",
        "an event with its virtual Time"
      ]
    ],
    "gives": [
      [
        "pop() (Event, bool)",
        "the earliest event; false when empty"
      ],
      [
        "peek()",
        "the earliest event without removing it"
      ]
    ],
    "uses": [
      "container/heap (min-heap)"
    ],
    "steps": [
      "push stamps each event with an increasing pushOrder counter.",
      "Less compares Time first; equal times compare pushOrder, so first pushed comes out first.",
      "pop returns the earliest event. An empty queue returns false, which is a normal way for a run to end.",
      "Events are stored as values, so changing one after pushing it changes nothing in the queue."
    ],
    "code": {
      "title": "internal/sim/queue.go (main)",
      "src": "func (h itemHeap) Less(i, j int) bool {\n\tif h[i].event.Time != h[j].event.Time {\n\t\treturn h[i].event.Time < h[j].event.Time\n\t}\n\treturn h[i].pushOrder < h[j].pushOrder\n}\n\nfunc (q *eventQueue) push(event Event) {\n\theap.Push(&q.items, item{event: event, pushOrder: q.nextPushOrder})\n\tq.nextPushOrder++\n}\n\nfunc (q *eventQueue) pop() (Event, bool) {\n\tif len(q.items) == 0 {\n\t\treturn Event{}, false\n\t}\n\treturn heap.Pop(&q.items).(item).event, true\n}"
    },
    "example": {
      "in": "push({Time: 300000, Type: \"timer\"})\npush({Time: 1250,   Type: \"message\"})\npush({Time: 1250,   Type: \"crash\"})",
      "out": "pop → message @1250   (pushed before crash)\npop → crash   @1250\npop → timer   @300000\npop → false   (empty)"
    }
  },
  {
    "id": "loop",
    "label": "Main loop",
    "sub": "pop · deliver · apply",
    "g": "engine",
    "x": 1400,
    "y": 350,
    "file": "internal/sim/loop.go",
    "what": "The heart of a run. A single-threaded cycle that repeats until the run's duration is reached or the queue is empty.",
    "takes": [
      [
        "config.Config",
        "resolved setup"
      ],
      [
        "*seed.Source",
        "for every random draw"
      ],
      [
        "the event queue",
        "seeded with init, workload and fault events"
      ]
    ],
    "gives": [
      [
        "Result",
        "pass, or a failure with kind, time, step and reason"
      ],
      [
        "trace lines",
        "one per step, to the trace writer"
      ],
      [
        "history",
        "via the workload"
      ]
    ],
    "uses": [
      "Clock",
      "Event queue",
      "Lockstep driver",
      "Network",
      "Timers",
      "Storage",
      "Trace writer",
      "Workload"
    ],
    "steps": [
      "Pop the earliest event. Stop if the queue is empty or its time is past run.duration.",
      "Skip stale events: a cancelled timer, a message for a crashed floret.",
      "clock.advanceTo(event.Time).",
      "Floret event → lockstep driver → validated reply. Client event → workload.",
      "Apply the reply in order: store, cancel_timers, set_timers, send, log.",
      "Write one trace line. Repeat."
    ],
    "example": {
      "in": "queue: [c1→n1 put @1250, n1 timer @300000]",
      "out": "step 1  t=1250    n1 ← message from c1, reply: store x, send ×2\n        queue now: [n1→n2 @21250, n1 timer @300000]"
    }
  },
  {
    "id": "trace",
    "label": "Trace and hash",
    "sub": "trace.jsonl + SHA-256",
    "g": "engine",
    "x": 1400,
    "y": 180,
    "file": "internal/trace/trace.go",
    "what": "A line-by-line record of the run plus its fingerprint. Two runs are identical exactly when their hashes match.",
    "takes": [
      [
        "Step(event, reply)",
        "after every floret reply"
      ],
      [
        "fault lines",
        "kind: drop, duplicate … from"
      ]
    ],
    "gives": [
      [
        "trace.jsonl",
        "one JSON object per line"
      ],
      [
        "Hash()",
        "SHA-256 of the whole file, 64 lowercase hex"
      ]
    ],
    "uses": [
      "encoding/json (HTML escaping off)",
      "crypto/sha256",
      "io.MultiWriter",
      "protocol, vtime"
    ],
    "steps": [
      "Build a line: step, time, node, kind, the event sent and the reply received.",
      "Encode it with fixed settings and a trailing \\n on every OS.",
      "Write it through io.MultiWriter to the file and the hasher at once, so the file is never read back.",
      "At the end, Hash() returns the hex digest. sha256sum trace.jsonl gives the same value."
    ],
    "example": {
      "in": "step 3: n1 got c1's put, replied with one send",
      "out": "{\"step\":3,\"time\":1250,\"node\":\"n1\",\"kind\":\"step\",\"event\":{\"type\":\"message\",\"time\":1250,\"from\":\"c1\",\"body\":{\"op\":\"put\"}},\"reply\":{\"type\":\"done\",\"send\":[{\"to\":\"n2\",\"body\":{\"op\":\"replicate\"}}]}}\n\nHash() = 3f9c1e…(64 hex)"
    }
  },
  {
    "id": "timers",
    "label": "Timers",
    "sub": "set · cancel · fire",
    "g": "engine",
    "x": 990,
    "y": 520,
    "file": "internal/capitulum/timers.go",
    "what": "How a floret waits without sleeping. It asks for a timer in its reply and later gets a timer event.",
    "takes": [
      [
        "set_timers",
        "[{id, after}] from a reply, after in µs ≥ 1"
      ],
      [
        "cancel_timers",
        "[id, …] from a reply"
      ]
    ],
    "gives": [
      [
        "timer events",
        "pushed into the queue at now + after"
      ],
      [
        "protocol.Timer",
        "{type: timer, time, id} delivered to the floret"
      ]
    ],
    "uses": [
      "Event queue",
      "Clock"
    ],
    "steps": [
      "cancel_timers first: mark each pending id cancelled. Unknown ids are ignored.",
      "set_timers next: push a timer event at now + after. Setting a pending id replaces it.",
      "If one reply names the same id twice, the later entry wins.",
      "When a timer pops and isn't cancelled, deliver {type: timer, id} to its floret."
    ],
    "example": {
      "in": "now = 21250, reply: \"set_timers\":[{\"id\":\"election\",\"after\":300000}]",
      "out": "queue: timer n1/election @321250\n(the older election timer @300000 is now stale and skipped)"
    }
  },
  {
    "id": "storage",
    "label": "Storage",
    "sub": "survives crashes",
    "g": "engine",
    "x": 990,
    "y": 690,
    "file": "internal/capitulum/storage.go",
    "what": "The only state a floret keeps through a crash. Diaspore holds it for the floret, like a disk that never fails.",
    "takes": [
      [
        "store",
        "map of key → string, or null to delete, from a reply"
      ]
    ],
    "gives": [
      [
        "stored",
        "the floret's full map, sent in init after a restart"
      ]
    ],
    "uses": [
      "a map[string]string per floret"
    ],
    "steps": [
      "Applied first, before anything else in the reply, so a crash can't leave half a write.",
      "Listed keys are set, null deletes, unlisted keys stay as they were.",
      "On restart, the whole map goes into init.stored."
    ],
    "example": {
      "in": "stored {\"term\":\"0\"} + reply \"store\":{\"x\":\"5\",\"term\":null}",
      "out": "stored {\"x\":\"5\"}"
    }
  },
  {
    "id": "network",
    "label": "Simulated network",
    "sub": "seeded delays",
    "g": "world",
    "x": 580,
    "y": 520,
    "file": "internal/network/network.go",
    "what": "Florets never talk directly. Every message goes through Diaspore, which decides when it arrives, or whether it does.",
    "takes": [
      [
        "send",
        "[{to, body}] from a reply, in listed order"
      ],
      [
        "delay stream",
        "seed.Stream(\"delay\")"
      ],
      [
        "fault rules",
        "from"
      ]
    ],
    "gives": [
      [
        "message events",
        "pushed into the queue at now + delay, zero, one or two copies"
      ],
      [
        "fault trace lines",
        "kind: drop, duplicate"
      ]
    ],
    "uses": [
      "Seed streams",
      "Fault rules",
      "Event queue",
      "Trace writer"
    ],
    "steps": [
      "Take each send in the order listed. Never sort: each one draws random numbers.",
      "Check the target is a peer or client and not the sender.",
      "Draw a delay from the delay stream.",
      "Run the fault rules: drop, duplicate, extra delay.",
      "Push each surviving copy as a message event at now + delay."
    ],
    "example": {
      "in": "t=1250 n1 send → n2, → n3 (delay 1ms-50ms, drop 0.02)",
      "out": "n2: delay 20000 → arrives @21250\nn3: drop roll 0.013 < 0.02 → dropped, trace kind \"drop\""
    }
  },
  {
    "id": "faults",
    "label": "Fault rules",
    "sub": "delay · drop · duplicate",
    "g": "world",
    "x": 580,
    "y": 690,
    "file": "internal/network/network.go",
    "what": "Building blocks that say which messages, what goes wrong and how often. Combining them makes complex failures.",
    "takes": [
      [
        "faults:",
        "rules from the resolved config"
      ],
      [
        "a message",
        "from, to"
      ],
      [
        "fault streams",
        "one per rule kind"
      ]
    ],
    "gives": [
      [
        "a verdict per message",
        "drop it, duplicate it, or add delay"
      ]
    ],
    "uses": [
      "Seed streams",
      "a registry of fault kinds"
    ],
    "steps": [
      "Each rule kind registers itself by name: delay, drop, duplicate.",
      "For each message, every matching rule rolls from its own stream.",
      "chance is in parts per million: roll IntN(1_000_000) < chance.",
      "The result goes back to the network and into the trace."
    ],
    "example": {
      "in": "- { fault: drop, chance: 1 }",
      "out": "every matching message dropped (chance 0 drops none)"
    }
  },
  {
    "id": "crash",
    "label": "Crashes, partitions",
    "sub": "kill · restart · split",
    "g": "world",
    "x": 580,
    "y": 860,
    "file": "internal/faults/crash.go",
    "what": "Faults that hit whole florets: killing a process, restarting it later, or splitting the network into groups.",
    "takes": [
      [
        "crash rule",
        "every: 5s-20s, restart_after: 1s-3s"
      ],
      [
        "partition rule",
        "groups and duration"
      ],
      [
        "crash stream",
        "seed.Stream(\"crash\")"
      ]
    ],
    "gives": [
      [
        "crash / restart events",
        "in the queue"
      ],
      [
        "init with stored",
        "for the restarted floret"
      ]
    ],
    "uses": [
      "Seed streams",
      "Event queue",
      "Process driver",
      "Storage",
      "Timers"
    ],
    "steps": [
      "Pick crash times and restart delays from the crash stream.",
      "On crash: SIGKILL (Linux, macOS) or TerminateProcess (Windows). No warning, no last reply.",
      "While down: its timers are cancelled, messages to it are dropped.",
      "On restart: spawn a fresh process and send init with the current time, stored and a new rand_seed.",
      "Partitions block messages between groups until they heal."
    ],
    "example": {
      "in": "crash n1 @400000, restart_after 1.5s",
      "out": "@400000  kill n1 (election timer cancelled)\n@1900000 → {\"type\":\"init\",\"node\":\"n1\",\"time\":1900000,\"stored\":{\"term\":\"1\",\"x\":\"5\"},\"rand_seed\":55120931,...}"
    }
  },
  {
    "id": "lockstep",
    "label": "Lockstep driver",
    "sub": "one event, one reply",
    "g": "boundary",
    "x": 1400,
    "y": 1130,
    "file": "internal/lockstep/lockstep.go",
    "what": "Sends one event to one floret and waits for its one reply before anything else happens. This is what keeps runs identical.",
    "takes": [
      [
        "event",
        "protocol.Init, Message or Timer for one floret"
      ]
    ],
    "gives": [
      [
        "*protocol.Done",
        "the validated reply"
      ],
      [
        "error",
        "protocol break, exit, or hang after the watchdog"
      ]
    ],
    "uses": [
      "Process driver",
      "protocol.DecodeReply",
      "a real-time watchdog (10s default)"
    ],
    "steps": [
      "Encode the event and write it as one line to the floret's stdin.",
      "Wait for exactly one line on stdout, with a real-time watchdog running.",
      "Decode it strictly with protocol.DecodeReply, plus checks that need context (send targets).",
      "Return the reply. Only one floret process is ever running."
    ],
    "example": {
      "in": "n1 ← {\"type\":\"timer\",\"time\":321250,\"id\":\"election\"}",
      "out": "n1 → {\"type\":\"done\",\"store\":{\"term\":\"1\"},\"send\":[...],\"set_timers\":[...]}\nround trip ≈ 7.7 µs for a Go floret (E4)"
    }
  },
  {
    "id": "driver",
    "label": "Process driver",
    "sub": "spawn · pipes · kill",
    "g": "boundary",
    "x": 1400,
    "y": 1300,
    "file": "internal/floret/process.go",
    "what": "Starts each floret as a real OS process and connects to it through stdin, stdout and stderr.",
    "takes": [
      [
        "florets.command",
        "argv from the config"
      ],
      [
        "node name",
        "n1, n2, n3"
      ],
      [
        "init",
        "protocol.NewInit(...)"
      ]
    ],
    "gives": [
      [
        "a running process",
        "with line-based stdin/stdout"
      ],
      [
        "stderr file",
        "per floret, never parsed"
      ],
      [
        "error",
        "if the init reply's protocol isn't 1"
      ]
    ],
    "uses": [
      "os/exec",
      "bufio",
      "goroutines (only here, design `12)"
    ],
    "steps": [
      "exec.Command(argv...) without a shell, once per floret.",
      "A goroutine reads stdout line by line; stderr goes to a file.",
      "Send init. The reply must carry protocol: 1, or the run stops before it starts.",
      "Kill on crash or at the end of the run."
    ],
    "example": {
      "in": "argv [\"./kvnode\"], node n1",
      "out": "→ {\"type\":\"init\",\"protocol\":1,\"node\":\"n1\",\"peers\":[\"n2\",\"n3\"],\"rand_seed\":918273,\"time\":0,\"stored\":{}}\n← {\"type\":\"done\",\"protocol\":1,\"set_timers\":[{\"id\":\"election\",\"after\":300000}]}"
    }
  },
  {
    "id": "protocol",
    "label": "Floret protocol v1",
    "sub": "3 events in, 1 reply out",
    "g": "boundary",
    "x": 990,
    "y": 1130,
    "file": "internal/protocol/protocol.go",
    "what": "The contract between Diaspore and any floret: three events in (init, message, timer), one reply out (done), as JSON lines.",
    "takes": [
      [
        "reply line",
        "[]byte from a floret's stdout"
      ],
      [
        "event fields",
        "to build init, message, timer"
      ]
    ],
    "gives": [
      [
        "*protocol.Done",
        "or an error naming the problem"
      ],
      [
        "Init / Message / Timer",
        "values ready to encode"
      ]
    ],
    "uses": [
      "encoding/json with DisallowUnknownFields",
      "vtime.Time",
      "schema/*.json (checked against the Go code in tests)"
    ],
    "steps": [
      "Replies are strict: unknown fields, trailing data, wrong types are errors.",
      "Events are lenient: florets ignore fields they don't know.",
      "validate() checks what the decoder can't: type is done, after is 1 to 2^53 − 1, send has a to and an object body.",
      "Every integer stays within 0 to 2^53 − 1 so JavaScript florets read it exactly."
    ],
    "code": {
      "title": "internal/protocol/protocol.go (main)",
      "src": "type Done struct {\n\tType         string             `json:\"type\"`\n\tProtocol     *int               `json:\"protocol,omitempty\"`\n\tSend         []Send             `json:\"send,omitempty\"`\n\tSetTimers    []SetTimer         `json:\"set_timers,omitempty\"`\n\tCancelTimers []string           `json:\"cancel_timers,omitempty\"`\n\tStore        map[string]*string `json:\"store,omitempty\"`\n\tLog          []string           `json:\"log,omitempty\"`\n}\n\n// DecodeReply parses one reply line strictly: unknown fields and trailing data are errors.\nfunc DecodeReply(line []byte) (*Done, error) {\n\tdec := json.NewDecoder(bytes.NewReader(line))\n\tdec.DisallowUnknownFields()\n\tvar d Done\n\tif err := dec.Decode(&d); err != nil {\n\t\treturn nil, fmt.Errorf(\"invalid reply: %w\", err)\n\t}\n\tif _, err := dec.Token(); err != io.EOF {\n\t\treturn nil, errors.New(\"invalid reply: extra data after the JSON object\")\n\t}\n\tif err := d.validate(); err != nil {\n\t\treturn nil, err\n\t}\n\treturn &d, nil\n}"
    },
    "example": {
      "in": "{\"type\":\"done\",\"set_timer\":[{\"id\":\"e\",\"after\":5}]}",
      "out": "invalid reply: json: unknown field \"set_timer\""
    }
  },
  {
    "id": "failures",
    "label": "Protocol breaks",
    "sub": "stop the run",
    "g": "boundary",
    "x": 990,
    "y": 1300,
    "file": "internal/floret/process.go",
    "what": "When a floret breaks the protocol, the run stops and counts as a failure, because the same seed reproduces it.",
    "takes": [
      [
        "errors",
        "from the lockstep driver and process driver"
      ]
    ],
    "gives": [
      [
        "Failure{kind: protocol}",
        "with floret, time, step and reason"
      ],
      [
        "a .pappus",
        "like a checker failure"
      ]
    ],
    "uses": [
      "Lockstep driver",
      "Pappus writer"
    ],
    "steps": [
      "Invalid JSON, invalid reply, unknown field, send to an unknown name or to itself: stop.",
      "Output before the first event, or more than one line per event: stop.",
      "Floret exits on its own: stop, with the last lines of its stderr. Never restarted.",
      "No reply within the watchdog: stop, marked as a hang.",
      "Exception: protocol version mismatch on init is a plain error before the run, with no pappus."
    ],
    "example": {
      "in": "n2 replies: {\"type\":\"done\",\"send\":[{\"to\":\"n2\",\"body\":{}}]}",
      "out": "FAIL protocol at step 512: floret n2: send to itself, use a timer instead\nwrote runs/run-8837421.pappus"
    }
  },
  {
    "id": "floret",
    "label": "Florets n1 · n2 · n3",
    "sub": "your program, any language",
    "g": "florets",
    "x": 1400,
    "y": 1520,
    "file": "examples/kv/main.go",
    "what": "The system under test. A separate program that loops: read one event, update its state, write one reply.",
    "takes": [
      [
        "stdin",
        "events, one JSON line each: init, message, timer"
      ]
    ],
    "gives": [
      [
        "stdout",
        "one done reply per event, flushed"
      ],
      [
        "stderr",
        "free debug text, saved but never parsed"
      ]
    ],
    "uses": [
      "only its own memory, rand_seed and the event's time; no network, clock or sleep"
    ],
    "steps": [
      "Read a line, parse the event.",
      "init: restore state from stored. message: handle a client request or a peer's message. timer: do periodic work.",
      "Describe every effect in the reply: send, set_timers, store, log.",
      "Write the reply as one line and flush."
    ],
    "example": {
      "in": "{\"type\":\"message\",\"time\":1250,\"from\":\"c1\",\"body\":{\"op\":\"put\",\"key\":\"x\",\"value\":5}}",
      "out": "{\"type\":\"done\",\"store\":{\"x\":\"5\"},\"send\":[{\"to\":\"c1\",\"body\":{\"op\":\"put_ok\",\"key\":\"x\"}}]}"
    }
  },
  {
    "id": "contract",
    "label": "Determinism rules",
    "sub": "what florets must do",
    "g": "florets",
    "x": 990,
    "y": 1520,
    "file": "PROTOCOL.md",
    "what": "The rules a floret follows so that the same seed gives the same run. Diaspore can't enforce them, but check-determinism catches breaks.",
    "takes": [
      [
        "a floret",
        "any language"
      ]
    ],
    "gives": [
      [
        "determinism",
        "same events in, same replies out"
      ]
    ],
    "uses": [
      "check-determinism to catch breaks"
    ],
    "steps": [
      "Flush stdout after every reply. Exactly one line per event.",
      "Never read a real clock or sleep. Use the event's time and timers.",
      "Never open network connections. Use send.",
      "Only use a random generator seeded from rand_seed.",
      "Never depend on map iteration order, threads, env vars, hostnames or files.",
      "Keep anything that must survive a crash in store."
    ],
    "example": {
      "in": "floret reads time.Now() to decide an election timeout",
      "out": "check-determinism: traces differ at step 41 (n2 reply)"
    }
  },
  {
    "id": "workload",
    "label": "Workload clients",
    "sub": "c1 · c2 · c3, in Diaspore",
    "g": "world",
    "x": 580,
    "y": 350,
    "file": "internal/workload/",
    "what": "Simulated users that send requests to florets. They are Go code inside Diaspore, not processes.",
    "takes": [
      [
        "workload:",
        "type kv, clients, ops, timeout"
      ],
      [
        "workload stream",
        "seed.Stream(\"workload\")"
      ],
      [
        "client messages",
        "replies florets send to c1, c2, c3"
      ]
    ],
    "gives": [
      [
        "request events",
        "message events from cN into the queue"
      ],
      [
        "history entries",
        "request, result, start and end time"
      ]
    ],
    "uses": [
      "Seed streams",
      "Event queue",
      "History writer"
    ],
    "steps": [
      "From the workload stream, pick each client's next op, key, value, target floret and time.",
      "Push it as a message event from cN.",
      "When a floret sends to cN, match it to the open request and record the result.",
      "If the client's timeout passes first, record the outcome as unknown."
    ],
    "example": {
      "in": "clients: 3, ops: 200",
      "out": "c1 → n1 {\"op\":\"put\",\"key\":\"x\",\"value\":5} @1250\nc2 → n3 {\"op\":\"get\",\"key\":\"x\"}          @3400"
    }
  },
  {
    "id": "history",
    "label": "History",
    "sub": "history.jsonl",
    "g": "verdict",
    "x": 170,
    "y": 1130,
    "file": "internal/workload/history.go",
    "what": "What every client asked and got back, with times. The evidence the checkers judge.",
    "takes": [
      [
        "invoke",
        "client, op, key, value, start time"
      ],
      [
        "complete",
        "result and end time, or unknown on timeout"
      ]
    ],
    "gives": [
      [
        "history.jsonl",
        "one entry per request"
      ]
    ],
    "uses": [
      "encoding/json"
    ],
    "steps": [
      "Open an entry when a client sends a request.",
      "Close it with the result when the reply arrives.",
      "Mark it unknown if the client gave up.",
      "Write history.jsonl at the end."
    ],
    "example": {
      "in": "c1 put x=5 acked at 41900",
      "out": "{\"client\":\"c1\",\"op\":\"put\",\"key\":\"x\",\"value\":5,\"result\":\"ok\",\"start\":1250,\"end\":41900}"
    }
  },
  {
    "id": "checkers",
    "label": "Checkers",
    "sub": "acked-writes · linearizability",
    "g": "verdict",
    "x": 170,
    "y": 1300,
    "file": "internal/check/",
    "what": "Read the history after the run and decide whether a rule broke. This is where a bug becomes a failure.",
    "takes": [
      [
        "history",
        "[]workload.Entry"
      ],
      [
        "checkers:",
        "names from the config"
      ]
    ],
    "gives": [
      [
        "[]check.Result",
        "one per checker, in config order, each with its violations"
      ]
    ],
    "uses": [
      "History",
      "Porcupine (linearizability)"
    ],
    "steps": [
      "acked-writes: once a put is acked, every later get on the key sees it or a newer write.",
      "linearizability: one key at a time, every request must fit one order, each at an instant between its start and end.",
      "Unknown puts may happen any time after they start; failed requests never happened.",
      "Every violation is reported; the first one goes into the .pappus."
    ],
    "code": {
      "title": "internal/check/linearizable.go (main, trimmed)",
      "src": "var linModel = porcupine.Model{\n\tInit: func() interface{} { return register{} },\n\tStep: func(state, input, output interface{}) (bool, interface{}) {\n\t\tin := input.(linInput)\n\t\tif in.put {\n\t\t\treturn true, register{set: true, value: in.value}\n\t\t}\n\t\treturn output.(register) == state.(register), state\n\t},\n}"
    },
    "example": {
      "in": "seed 1 of examples/kv/diaspore.yaml (the flush bug)",
      "out": "acked-writes: FAIL, 1 violations\n  get by c3 (req 35) of \"k4\" at 2143922 returned \"c3-25\", but put \"c2-33\" by c2 was acked at 1096516\nlinearizability: FAIL, 1 violations\n  key \"k4\": no single order of its 45 requests fits one copy of the data; the longest stops before get by c3 (req 35) ..."
    }
  },
  {
    "id": "pappus",
    "label": ".pappus file",
    "sub": "a failure you can replay",
    "g": "verdict",
    "x": 580,
    "y": 1300,
    "file": "internal/pappus/pappus.go",
    "what": "The replay file a sweep writes for each failing seed. Everything needed to reproduce the failure on another machine.",
    "takes": [
      [
        "seed",
        "uint64"
      ],
      [
        "config.Config",
        "as loaded"
      ],
      [
        "floret programs",
        "SHA-256 of the program and of any file argument"
      ],
      [
        "trace hash",
        "from the trace writer"
      ],
      [
        "Failure",
        "checker or run, time, reason, count"
      ]
    ],
    "gives": [
      [
        "runs/dandelion-<seeds>/seed-<n>.pappus",
        "indented JSON, trailing newline"
      ]
    ],
    "uses": [
      "encoding/json",
      "crypto/sha256"
    ],
    "steps": [
      "Describe the failure: the first checker violation, or the run's own error.",
      "Hash every file the floret command names.",
      "Store the config's folder relative to where the sweep ran, so a replay from the same place in any checkout finds the florets.",
      "Write no wall-clock time, so the same failure always gives the same bytes."
    ],
    "code": {
      "title": "internal/pappus/pappus.go (main)",
      "src": "type File struct {\n\tPappus    int            `json:\"pappus\"`\n\tDiaspore  string         `json:\"diaspore\"`\n\tProtocol  int            `json:\"protocol\"`\n\tSeed      uint64         `json:\"seed\"`\n\tDir       string         `json:\"dir\"`\n\tConfig    *config.Config `json:\"config\"`\n\tPrograms  []Program      `json:\"programs\"`\n\tTraceHash string         `json:\"trace_hash\"`\n\tFailure   Failure        `json:\"failure\"`\n}\n\ntype Failure struct {\n\tChecker string `json:\"checker\"` // a checker's name, or \"run\"\n\tTime    uint64 `json:\"time\"`\n\tReason  string `json:\"reason\"`\n\tCount   int    `json:\"count,omitempty\"`\n}"
    },
    "example": {
      "in": "seed 1 failed acked-writes",
      "out": "{\n  \"pappus\": 1, \"diaspore\": \"dev\", \"protocol\": 1,\n  \"seed\": 1, \"dir\": \"examples/kv\",\n  \"config\": { ... },\n  \"programs\": [{ \"path\": \"./kvnode\", \"sha256\": \"a1b2…\" }],\n  \"trace_hash\": \"9d3c…\",\n  \"failure\": { \"checker\": \"acked-writes\", \"time\": 2143922,\n               \"reason\": \"get by c3 (req 35) of \"k4\" at 2143922 returned \"c3-25\", but put \"c2-33\" by c2 was acked at 1096516\",\n               \"count\": 1 }\n}"
    }
  },
  {
    "id": "replay",
    "label": "Replay",
    "sub": "same seed, same hash",
    "g": "verdict",
    "x": 580,
    "y": 1470,
    "file": "cmd/diaspore/replay.go",
    "what": "Reruns a saved failure from its .pappus and proves it happened the same way.",
    "takes": [
      [
        "file.pappus",
        "path"
      ],
      [
        "-dir",
        "where the florets are, if not where the pappus says"
      ]
    ],
    "gives": [
      [
        "exit 0, same trace",
        "the exact same run happened"
      ],
      [
        "warning",
        "a floret program or version changed; it still runs"
      ],
      [
        "exit 1, different trace",
        "the run changed, for example after a fix"
      ]
    ],
    "uses": [
      "Pappus reader",
      "run.Seed",
      "Trace writer"
    ],
    "steps": [
      "Read the seed, config and program hashes from the pappus.",
      "Hash the floret programs on disk. If one differs, warn, and run anyway.",
      "Run the seed through run.Seed, writing the same outputs as diaspore run.",
      "Compare the new trace hash with the stored one."
    ],
    "code": {
      "title": "cmd/diaspore/replay.go (main, trimmed)",
      "src": "for _, line := range p.Changed(now) {\n\tfmt.Fprintln(stderr, \"warning: floret program\", line)\n}\nres, runErr := execute(cfg, p.Seed, *outDir)\nprintChecks(stdout, res.Checks)\nif res.TraceHash != p.TraceHash {\n\tfmt.Fprintf(stdout, \"DIFFERENT trace: sha256 %s, the .pappus expects %s\", res.TraceHash, p.TraceHash)\n\treturn exitFail\n}\nfmt.Fprintf(stdout, \"same trace: sha256 %s\", res.TraceHash)\nreturn exitPass"
    },
    "example": {
      "in": "$ diaspore replay runs/dandelion-1-500/seed-1.pappus",
      "out": "replay: seed 1, expecting acked-writes: get by c3 (req 35) of \"k4\" ...\nacked-writes: FAIL, 1 violations\nsame trace: sha256 9d3c26fe93e0…"
    }
  },
  {
    "id": "determinism",
    "label": "check-determinism",
    "sub": "run twice, compare",
    "g": "verdict",
    "x": 170,
    "y": 1470,
    "file": "cmd/diaspore/determinism.go",
    "what": "Catches florets (or Diaspore bugs) that break determinism, before they make replays lie.",
    "takes": [
      [
        "--seed",
        "one seed"
      ],
      [
        "diaspore.yaml",
        "the setup"
      ]
    ],
    "gives": [
      [
        "ok",
        "both traces byte for byte equal"
      ],
      [
        "first difference",
        "step number and both lines"
      ]
    ],
    "uses": [
      "Main loop ×2",
      "Trace writer"
    ],
    "steps": [
      "Run the seed once and keep its trace.",
      "Run it again.",
      "Compare line by line and report the first line that differs. CI runs this on every commit."
    ],
    "example": {
      "in": "$ diaspore check-determinism --seed 42",
      "out": "traces differ at line 41\n  run 1: {\"step\":41,\"node\":\"n2\",...,\"reply\":{\"set_timers\":[{\"id\":\"e\",\"after\":300000}]}}\n  run 2: {\"step\":41,\"node\":\"n2\",...,\"reply\":{\"set_timers\":[{\"id\":\"e\",\"after\":287113}]}}"
    }
  },
  {
    "id": "dandelion",
    "label": "Dandelion sweep",
    "sub": "many seeds in parallel",
    "g": "scale",
    "x": 170,
    "y": 1700,
    "file": "internal/dandelion/sweep.go",
    "what": "Runs many seeds to hunt for ones that fail. This is how Diaspore finds bugs, not just replays them.",
    "takes": [
      [
        "-seeds",
        "a range like 1-500"
      ],
      [
        "-workers",
        "seeds at once, default the CPU count"
      ],
      [
        "-first",
        "stop at the first failure"
      ]
    ],
    "gives": [
      [
        "seed-<n>.pappus",
        "one per failing seed"
      ],
      [
        "sweep.json",
        "seeds per second, floret wait, per-worker use"
      ]
    ],
    "uses": [
      "run.Seed",
      "metrics.Sweep",
      "goroutines between seeds, never inside a run"
    ],
    "steps": [
      "Each worker goroutine takes the next seed from a shared counter.",
      "It runs a full simulation, single-threaded inside, timed by metrics.Hook.",
      "Failures are collected and sorted by seed, so the result never depends on the worker count.",
      "Write a pappus for each failure and the sweep metrics."
    ],
    "code": {
      "title": "internal/dandelion/sweep.go (main, trimmed)",
      "src": "for w := 1; w <= opt.Workers; w++ {\n\tgo func(name string) {\n\t\tdefer wg.Done()\n\t\tfor {\n\t\t\ts, ok := take()\n\t\t\tif !ok {\n\t\t\t\treturn\n\t\t\t}\n\t\t\tout := Seed(cfg, s, name)\n\t\t\tres.Metrics.Add(out.Stat)\n\t\t\tmu.Lock()\n\t\t\tif out.Found != nil {\n\t\t\t\tres.Failed = append(res.Failed, *out.Found)\n\t\t\t\tif opt.First {\n\t\t\t\t\tstop()\n\t\t\t\t}\n\t\t\t}\n\t\t\tmu.Unlock()\n\t\t}\n\t}(fmt.Sprintf(\"%sw%d\", opt.Prefix, w))\n}"
    },
    "example": {
      "in": "$ diaspore dandelion -config examples/kv/diaspore.yaml -seeds 1-500",
      "out": "dandelion: seeds 1-500 on 24 workers\nran 500 of 500 seeds in 2.795s: 178.9 seeds/s, 61 failed\n  seed 1: acked-writes: get by c3 (req 35) of \"k4\" ...\nreplay one with: diaspore replay runs/dandelion-1-500/seed-1.pappus"
    }
  },
  {
    "id": "coordinator",
    "label": "Coordinator",
    "sub": "workers across machines",
    "g": "scale",
    "x": 580,
    "y": 1700,
    "file": "internal/dandelion/coordinator.go",
    "what": "Spreads a dandelion across machines. The part of Diaspore that is itself a distributed system.",
    "takes": [
      [
        "-seeds",
        "the whole range"
      ],
      [
        "-range",
        "seeds per lease, default 10"
      ],
      [
        "-lease",
        "silence before a range is reassigned, default 30s"
      ]
    ],
    "gives": [
      [
        "failures from every worker",
        "each seed once, one pappus each"
      ],
      [
        "coordinator.json",
        "seeds per second, leases, reassignments, lease cost"
      ]
    ],
    "uses": [
      "net/http, JSON",
      "dandelion.Seed on each worker"
    ],
    "steps": [
      "A worker checks its Diaspore, config and floret hashes match the job, or refuses to join.",
      "Workers lease small ranges as they ask, and renew the lease while they run.",
      "A lease not renewed in time goes back out, minus seeds already reported.",
      "The first report of a seed counts; a later one is a duplicate, and a different hash is a mismatch."
    ],
    "code": {
      "title": "internal/dandelion/wire.go (main)",
      "src": "// POST /v1/lease\ntype LeaseReply struct {\n\tID    uint64        `json:\"id,omitempty\"`\n\tSeeds Range         `json:\"seeds,omitempty\"`\n\tDone  bool          `json:\"done,omitempty\"`\n\tWait  time.Duration `json:\"wait,omitempty\"`\n}\n\n// POST /v1/report\ntype Report struct {\n\tID       uint64        `json:\"id\"`\n\tWorker   string        `json:\"worker\"`\n\tSeeds    []SeedReport  `json:\"seeds\"`\n\tLeaseRTT time.Duration `json:\"lease_rtt\"`\n}"
    },
    "example": {
      "in": "seeds 1-3000, 2 worker processes, machine-b killed after 3s",
      "out": "ran 3000 of 3000 seeds in 25.342s: 118.4 seeds/s, 390 failed\n306 leases to 12 workers, 6 reassigned, 0 duplicate seeds; lease handling p50 2 us, worker wait p50 230 us"
    }
  }
];

export const EDGES: Edge[] = [
  {
    "from": "cli",
    "to": "seed",
    "label": "--seed n",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "cli",
    "to": "yaml",
    "label": "reads",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "seed",
    "to": "streams",
    "label": "split by name",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "yaml",
    "to": "workload",
    "label": "workload:",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "yaml",
    "to": "faults",
    "label": "faults:",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "yaml",
    "to": "driver",
    "label": "florets.command",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "streams",
    "to": "workload",
    "label": "workload stream",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "streams",
    "to": "network",
    "label": "delay stream",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 300
  },
  {
    "from": "streams",
    "to": "driver",
    "label": "rand_seed per floret",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "workload",
    "to": "queue",
    "label": "client requests",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "queue",
    "to": "loop",
    "label": "pop earliest",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "loop",
    "to": "clock",
    "label": "advanceTo(t)",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "loop",
    "to": "trace",
    "label": "Step(ev, reply)",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "loop",
    "to": "lockstep",
    "label": "event → ← reply",
    "main": true,
    "both": true,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "lockstep",
    "to": "driver",
    "label": "one line each way",
    "main": true,
    "both": true,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "driver",
    "to": "floret",
    "label": "stdin / stdout",
    "main": true,
    "both": true,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "protocol",
    "to": "lockstep",
    "label": "DecodeReply",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "contract",
    "to": "floret",
    "label": "rules",
    "main": true,
    "both": false,
    "dashed": true,
    "bend": 0
  },
  {
    "from": "loop",
    "to": "timers",
    "label": "set / cancel",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "timers",
    "to": "queue",
    "label": "timer events",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "loop",
    "to": "storage",
    "label": "store",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "storage",
    "to": "driver",
    "label": "stored on init",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "loop",
    "to": "network",
    "label": "each send",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "faults",
    "to": "network",
    "label": "drop / dup",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "network",
    "to": "queue",
    "label": "arrival events",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "crash",
    "to": "queue",
    "label": "crash / restart",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "crash",
    "to": "driver",
    "label": "kill / respawn",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "loop",
    "to": "workload",
    "label": "replies to clients",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 120
  },
  {
    "from": "workload",
    "to": "history",
    "label": "records",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 160
  },
  {
    "from": "lockstep",
    "to": "failures",
    "label": "break or hang",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "failures",
    "to": "pappus",
    "label": "recorded",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "history",
    "to": "checkers",
    "label": "read at end",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "checkers",
    "to": "pappus",
    "label": "on failure",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "trace",
    "to": "pappus",
    "label": "trace_hash",
    "main": false,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "pappus",
    "to": "replay",
    "label": "input",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "replay",
    "to": "trace",
    "label": "compare hash",
    "main": false,
    "both": false,
    "dashed": true,
    "bend": 0
  },
  {
    "from": "determinism",
    "to": "trace",
    "label": "run twice, diff",
    "main": false,
    "both": false,
    "dashed": true,
    "bend": 0
  },
  {
    "from": "dandelion",
    "to": "seed",
    "label": "seed range",
    "main": false,
    "both": false,
    "dashed": true,
    "bend": 160
  },
  {
    "from": "coordinator",
    "to": "dandelion",
    "label": "hands out ranges",
    "main": true,
    "both": false,
    "dashed": false,
    "bend": 0
  },
  {
    "from": "dandelion",
    "to": "pappus",
    "label": "one per failing seed",
    "main": false,
    "both": false,
    "dashed": true,
    "bend": 0
  }
];
