# Plots E4 results: events per second and message latency against floret count, Go vs JavaScript.
# Run from the repo root: python3 experiments/e4-lockstep/plot.py
import csv
import os
import statistics
from collections import defaultdict

import matplotlib

matplotlib.use("Agg")  # write PNG files, no window needed
import matplotlib.pyplot as plt
import matplotlib.ticker

HERE = os.path.dirname(os.path.abspath(__file__))
plt.style.use(os.path.join(os.path.dirname(HERE), "diaspore.mplstyle"))  # brand colours and type
RESULTS = os.path.join(HERE, "results", "results.csv")
OUT = os.path.join(HERE, "results")

# rows[(lang, nodes)] holds one dict per repeat
rows = defaultdict(list)
with open(RESULTS) as f:
    for r in csv.DictReader(f):
        rows[(r["lang"], int(r["nodes"]))].append(r)

langs = sorted({lang for lang, _ in rows})
labels = {"go": "Go floret", "node": "JavaScript floret"}
colors = {"go": "#5A1DC7", "node": "#F26B5E"}  # one colour per language


def series(lang, column):
    # Median across repeats (one cold start would drag a mean), with min and max as error bars.
    xs, mid, low, high = [], [], [], []
    for (l, n), reps in sorted(rows.items(), key=lambda kv: kv[0][1]):
        if l != lang:
            continue
        values = [float(r[column]) for r in reps]
        m = statistics.median(values)
        xs.append(n)
        mid.append(m)
        low.append(m - min(values))
        high.append(max(values) - m)
    return xs, mid, [low, high]


# Chart 1: messages per second, from the mean time to handle one message.
fig, ax = plt.subplots(figsize=(6.5, 3.6))
for lang in langs:
    xs, mean, err = series(lang, "msg_mean_us")
    rate = [1e6 / m for m in mean]
    ax.plot(xs, rate, marker="o", label=labels.get(lang, lang))
ax.set_xscale("log", base=2)
ax.set_xticks(sorted({n for _, n in rows}))
ax.get_xaxis().set_major_formatter(matplotlib.ticker.ScalarFormatter())
ax.set_xlabel("Florets in the run")
ax.set_ylabel("Messages handled per second")
ax.set_title("Throughput falls as florets are added, faster for JavaScript")
ax.set_ylim(bottom=0)
ax.grid(alpha=0.3)
ax.legend()
fig.tight_layout()
fig.savefig(os.path.join(OUT, "e4-throughput.png"), dpi=200)

# Chart 2: message latency p50 and p99, per language.
fig, ax = plt.subplots(figsize=(7.2, 2.4))
for lang in langs:
    xs, p50, err50 = series(lang, "msg_p50_us")
    _, p99, err99 = series(lang, "msg_p99_us")
    ax.errorbar(xs, p50, yerr=err50, marker="o", capsize=3, color=colors.get(lang), label=f"{labels.get(lang, lang)} p50")
    ax.errorbar(xs, p99, yerr=err99, marker="s", linestyle="--", capsize=3, color=colors.get(lang), label=f"{labels.get(lang, lang)} p99")
ax.set_xscale("log", base=2)
ax.set_xticks(sorted({n for _, n in rows}))
ax.get_xaxis().set_major_formatter(matplotlib.ticker.ScalarFormatter())
ax.set_xlabel("Florets in the run")
ax.set_ylabel("Time to handle one message (µs)")
ax.set_title("Per-message cost grows with ring size")
ax.set_ylim(bottom=0)
ax.grid(alpha=0.3)
ax.legend(fontsize=8, ncol=2)
fig.tight_layout()
fig.savefig(os.path.join(OUT, "e4-latency.png"), dpi=200)

# Chart 3: time to start one floret, per language.
fig, ax = plt.subplots(figsize=(6.5, 3.6))
width = 0.38
cap = 30  # y limit in ms, so one cold start does not flatten every bar
counts = sorted({n for _, n in rows})
for i, lang in enumerate(langs):
    xs, mid, err = series(lang, "start_mean_ms")
    pos = [counts.index(x) + (i - 0.5) * width for x in xs]
    ax.bar(pos, mid, width, yerr=err, capsize=3, label=labels.get(lang, lang))
    for p, m, hi in zip(pos, mid, err[1]):
        if m + hi > cap:
            ax.annotate(f"one cold start: {m + hi:.0f} ms", xy=(p, cap), xytext=(p + 0.3, cap * 0.88),
                        fontsize=8, arrowprops=dict(arrowstyle="->"))
ax.set_ylim(0, cap)
ax.set_xticks(range(len(counts)))
ax.set_xticklabels(counts)
ax.set_xlabel("Florets in the run")
ax.set_ylabel("Time to start one floret (ms)")
ax.set_title("A Go floret starts in about 2 ms, JavaScript in about 20 ms")
ax.grid(alpha=0.3, axis="y")
ax.legend()
fig.tight_layout()
fig.savefig(os.path.join(OUT, "e4-startup.png"), dpi=200)

print("wrote", ", ".join(f"results/{name}" for name in ["e4-throughput.png", "e4-latency.png", "e4-startup.png"]))
