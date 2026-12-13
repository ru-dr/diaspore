import { mosaicLockupSvg } from "@/lib/brand";
import { Reveal } from "./components/Reveal";
import { HalftoneTitle } from "./components/HalftoneTitle";
import { MosaicScene, type Scene } from "./components/MosaicScene";
import { HeroArt } from "./components/HeroArt";

const REPO = "https://github.com/ru-dr/diaspore";
const base = process.env.NEXT_PUBLIC_BASE_PATH ?? "";

// One container for every section.
// 6×4 cells for the version tag, in the seed's ramps: green head, amber stalk, coral base
const TAG_CELLS = [
  "#1F7A5C", "#2FAE4E", "", "#B8F27A", "#5A1DC7", "",
  "#2FAE4E", "pulse", "#1F7A5C", "#2FAE4E", "#1F7A5C", "#5FD85A",
  "", "#EDB52B", "#D9821C", "#5A1DC7", "#FFD86B", "",
  "#F26B5E", "", "#D9402A", "#FF9E8A", "", "#0B0513",
];

const wrap = "mx-auto w-full max-w-[1920px] px-4 sm:px-6 lg:px-8";
const section = "py-[clamp(96px,12vw,168px)]";
const h2 =
  "font-display font-semibold text-[clamp(2.4rem,5vw,4.25rem)] leading-[0.98] tracking-[-0.035em] text-balance";
const lead =
  "mt-6 max-w-[54ch] text-[1.075rem] leading-relaxed text-muted text-pretty";
const btn =
  "group inline-flex h-12 items-center justify-center gap-2 px-6 text-[15px] font-medium transition duration-300 ease-out-expo active:scale-[0.97]";
const btnInk = `${btn} bg-ink text-paper hover:bg-ink/85`;

function GitHubIcon() {
  return (
    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
      <path
        fill="currentColor"
        d="M8 0C3.58 0 0 3.58 0 8a8 8 0 0 0 5.47 7.59c.4.07.55-.17.55-.38v-1.33c-2.23.48-2.7-1.07-2.7-1.07-.36-.92-.89-1.17-.89-1.17-.73-.5.06-.49.06-.49.8.06 1.23.83 1.23.83.72 1.22 1.87.87 2.33.67.07-.52.28-.87.5-1.07-1.78-.2-3.65-.89-3.65-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82a7.6 7.6 0 0 1 4 0c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48v2.2c0 .21.15.46.55.38A8 8 0 0 0 16 8c0-4.42-3.58-8-8-8Z"
      />
    </svg>
  );
}

// What Diaspore takes over from the outside world. Status follows docs/plan.md.
const WORLD = [
  {
    name: "Time",
    scene: "time" as Scene,
    band: 0 as const,
    body: "Diaspore keeps the clock. It moves only when the next thing is due, so two minutes of a busy system play out in under a second.",
    built: true,
  },
  {
    name: "The network",
    scene: "network" as Scene,
    band: 1 as const,
    body: "Every message passes through Diaspore. It can arrive late, twice, or not at all, and the seed decides which one and when.",
    built: true,
  },
  {
    name: "Chance",
    scene: "chance" as Scene,
    band: 2 as const,
    body: "Every random choice in the run grows from the same seed. Add a node and nothing else moves.",
    built: true,
  },
  {
    name: "Crashes",
    scene: "crash" as Scene,
    band: "mix" as const,
    body: "Machines fail and restart, and the network splits in two. Saved data already survives a crash; seeded crash schedules are next.",
    built: false,
  },
];

const FAQ = [
  [
    "What is Diaspore?",
    "A tool for testing distributed systems. It runs your nodes in a simulated world where time, the network and every fault come from one seed, so any failure it finds can be run again exactly.",
  ],
  [
    "Do I have to change my service?",
    "A little. Each service talks to Diaspore through one small, open protocol, and takes the time from Diaspore instead of the wall clock.",
  ],
  [
    "Which languages can I use?",
    "Any of them. There is no SDK to install. Examples in Go and JavaScript ship today, and they run together in one system.",
  ],
  [
    "Does it prove my system is correct?",
    "No. It finds bugs; it cannot show there are none. It also does not model real TCP behaviour, kernel scheduling or disk timing.",
  ],
  [
    "Can I use it today?",
    "This is v0.1, in active development. The deterministic core and the protocol are built and tested; seeded crashes, replay files and searching many seeds at once come next.",
  ],
  [
    "How is this different from chaos testing?",
    "Chaos testing breaks a real system at random, so a failure it finds is hard to see twice. Diaspore runs the whole system in a simulated world, so every failure comes with a seed that plays it again exactly.",
  ],
  [
    "What does a seed actually decide?",
    "Everything outside your code: when each message arrives, which ones are lost or doubled, when timers fire and every random choice. Share the seed and anyone can watch the same run.",
  ],
  [
    "Can it find bugs on its own?",
    "Not yet. Today you choose the seeds you run. Searching thousands of seeds in parallel, and keeping the ones that fail, is on the way.",
  ],
  [
    "What kind of systems is it for?",
    "Services that talk to each other over a network and have to stay correct when that network misbehaves: replicated stores, queues, coordinators and the like.",
  ],
  [
    "Is it open source?",
    "Yes. Diaspore is MIT licensed and developed in the open on GitHub, design notes and decision records included.",
  ],
];

export default function Home() {
  return (
    <>
      {/* ───────────── Hero ───────────── */}
      <section
        className="relative flex min-h-svh flex-col"
        aria-labelledby="hero-h"
      >
        <header
          className={`${wrap} flex items-center justify-between py-4 sm:py-5`}
        >
          <a
            href={`${base}/`}
            aria-label="Diaspore home"
            className="-ml-2 block leading-none text-ink [&_svg]:h-11 [&_svg]:w-auto sm:[&_svg]:h-14"
            dangerouslySetInnerHTML={{ __html: mosaicLockupSvg("mg-top") }}
          />
          <nav
            className="flex items-center gap-1 text-[14.5px] text-muted"
            aria-label="Main"
          >
            <a
              href="#world"
              className="hidden px-3.5 py-2.5 transition-colors hover:text-ink md:block"
            >
              How it works
            </a>
            <a
              href={`${base}/architecture/`}
              className="px-3.5 py-2.5 transition-colors hover:text-ink"
            >
              Architecture
            </a>
            <a
              href={REPO}
              aria-label="GitHub"
              className="grid size-10 place-items-center transition-colors hover:bg-ink/[0.06] hover:text-ink"
            >
              <GitHubIcon />
            </a>
          </nav>
        </header>

        <div className={`${wrap} flex flex-1 flex-col pb-4 sm:pb-6`}>
          <HeroArt>
            <h1 id="hero-h" className="font-display text-ink">
              <span className="sr-only">Seeds for failures.</span>
              <HalftoneTitle lines={["Seeds for", "failures."]} />
            </h1>
            <div>
              <p className="mb-5 inline-flex items-center gap-2.5 border border-ink py-1 pr-3 pl-1 text-[13px] text-ink">
                {/* a pinch of the hero's mosaic: the seed's three bands, one cell still settling */}
                <span className="grid grid-cols-[repeat(6,5px)] grid-rows-[repeat(4,5px)]" aria-hidden="true">
                  {TAG_CELLS.map((c, k) => (
                    <span key={k} className={c === "pulse" ? "bg-[#5FD85A] motion-safe:animate-pulse" : ""} style={c && c !== "pulse" ? { background: c } : undefined} />
                  ))}
                </span>
                v0.1 · in active development
              </p>
              <p className="max-w-[40ch] text-[1.075rem] leading-relaxed text-muted text-pretty">
                Diaspore tests distributed systems in a world where time, the
                network and every fault come from one seed. The bug you saw once
                becomes the bug you can show anyone.
              </p>
              <div className="mt-7 flex flex-wrap gap-2.5">
                <a href={REPO} className={btnInk}>
                  <GitHubIcon /> View on GitHub
                </a>
                <a href={`${base}/architecture/`} className={`${btn} border border-ink text-ink hover:bg-ink/[0.05]`}>
                  Architecture diagram
                </a>
              </div>
            </div>
          </HeroArt>
        </div>
      </section>

      <main>
        {/* ───────────── What Diaspore owns ───────────── */}
        <section id="world" className={section} aria-labelledby="world-h">
          <div className={wrap}>
            <Reveal>
              <h2 id="world-h" className={`${h2} max-w-[14em]`}>
                Everything outside your code comes from the seed.
              </h2>
              <p className={lead}>
                Your services stay as they are, in any language. Diaspore builds
                the world around them: the clock, the network and every fault.
              </p>
            </Reveal>
            {/* Two by two. Each card draws its idea in the hero's mosaic; only the lines between cards are drawn. */}
            <ul className="mt-16 grid md:grid-cols-2">
              {WORLD.map((w, i) => (
                <li key={w.name} className="border-line not-last:border-b md:odd:border-r md:nth-[-n+2]:border-b md:nth-[n+3]:border-b-0 md:odd:pr-10 md:even:pl-10">
                  <Reveal delay={i * 50} className="flex h-full flex-col py-8 md:py-10">
                    <div className="relative h-[clamp(200px,19vw,300px)]">
                      <MosaicScene scene={w.scene} band={w.band} cell={12} className="absolute inset-0" />
                    </div>
                    <div className="mt-8 flex items-baseline justify-between gap-6">
                      <h3 className="font-display font-semibold text-[clamp(1.8rem,3vw,2.6rem)] leading-none tracking-[-0.03em]">{w.name}</h3>
                      <span className={"shrink-0 border px-3 py-1 text-[13px] " + (w.built ? "border-ink text-ink" : "border-line text-muted")}>
                        {w.built ? "Ready" : "Coming"}
                      </span>
                    </div>
                    <p className="mt-4 max-w-[52ch] text-[15.5px] leading-relaxed text-muted">{w.body}</p>
                  </Reveal>
                </li>
              ))}
            </ul>
          </div>
        </section>

        {/* ───────────── Questions ───────────── */}
        <section className={section} aria-labelledby="faq-h">
          <div
            className={`${wrap} grid gap-12 lg:grid-cols-[0.9fr_1.1fr] lg:gap-20`}
          >
            <Reveal>
              <h2 id="faq-h" className={h2}>
                Questions
              </h2>
              <p className={`${lead} max-w-[34ch]`}>
                Diaspore is MIT licensed and built in the open. The design and
                every decision record live{" "}
                <a
                  href={REPO}
                  className="text-ink underline decoration-line underline-offset-4 transition-colors hover:decoration-ink"
                >
                  on GitHub
                </a>
                .
              </p>
              <div className="relative mt-14 hidden aspect-[5/4] max-w-[620px] lg:block">
                <MosaicScene scene="ask" cell={14} className="absolute inset-0" />
              </div>
            </Reveal>
            <Reveal delay={60} className="border-t border-line">
              {FAQ.map(([q, a]) => (
                <details key={q} className="group border-b border-line">
                  <summary className="flex cursor-pointer list-none items-center justify-between gap-6 py-6 text-[17px] font-medium transition-colors hover:text-muted [&::-webkit-details-marker]:hidden">
                    {q}
                    <svg
                      viewBox="0 0 16 16"
                      width="14"
                      height="14"
                      aria-hidden="true"
                      className="shrink-0 text-muted transition-transform duration-300 ease-out-expo group-open:rotate-45"
                    >
                      <path
                        d="M8 3.5v9M3.5 8h9"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.5"
                        strokeLinecap="round"
                      />
                    </svg>
                  </summary>
                  <p className="max-w-[60ch] pr-10 pb-7 text-[15.5px] leading-relaxed text-muted">
                    {a}
                  </p>
                </details>
              ))}
            </Reveal>
          </div>
        </section>

        {/* ───────────── Closing ───────────── */}
        <section
          className="pt-[clamp(96px,12vw,168px)]"
          aria-labelledby="cta-h"
        >
          <div className={wrap}>
            <div className="relative grid overflow-hidden lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
              <div className="relative flex flex-col gap-10 py-14 sm:py-20 lg:py-24 lg:pr-10">
                <h2
                  id="cta-h"
                  className="w-full max-w-[860px] font-display text-ink"
                >
                  <span className="sr-only">
                    Make your next bug an address.
                  </span>
                  <HalftoneTitle
                    lines={["Make your next", "bug an address."]}
                  />
                </h2>
                <div>
                  <a href={REPO} className={btnInk}>
                    <GitHubIcon /> Star on GitHub
                  </a>
                </div>
              </div>
              <div className="relative h-64 sm:h-80 lg:h-auto">
                <MosaicScene scene="pin" cell={12} className="absolute inset-0" />
              </div>
            </div>
          </div>
        </section>
      </main>

      {/* The footer: one top rule, the links flush right. */}
      <footer className={`${wrap} pb-4 sm:pb-6`}>
        <div className="flex items-stretch border-t border-line text-[14px]">
          <p className="flex items-center py-3 text-muted">
            © 2026 Diaspore · v0.1
          </p>
          <a
            href={`${base}/architecture/`}
            className="ml-auto hidden h-12 items-center px-4 text-ink transition-colors hover:bg-ink/[0.05] sm:flex"
          >
            Architecture
          </a>
          <a
            href={`${REPO}/blob/main/LICENSE`}
            className="hidden h-12 items-center px-4 text-ink transition-colors hover:bg-ink/[0.05] sm:flex"
          >
            MIT license
          </a>
          <a
            href={REPO}
            className="-mr-4 ml-auto flex h-12 items-center px-4 text-ink sm:ml-0 transition-colors hover:bg-ink/[0.05]"
          >
            GitHub
          </a>
        </div>
      </footer>
    </>
  );
}
