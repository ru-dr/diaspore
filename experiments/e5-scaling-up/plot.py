# Plots E5 results: seeds per second and speedup against worker count, on one machine.
# Run from the repo root: python3 experiments/e5-scaling-up/plot.py [results folder]
# The folder holds results.csv and gets the charts; it defaults to results/, the E2 stand-in run.
import csv
import os
import sys
import statistics
from collections import defaultdict

import matplotlib

matplotlib.use("Agg")  # write PNG files, no window needed
import matplotlib.pyplot as plt

HERE = os.path.dirname(os.path.abspath(__file__))
plt.style.use(os.path.join(os.path.dirname(HERE), "diaspore.mplstyle"))  # brand colours and type
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, "results")
RESULTS = os.path.join(OUT, "results.csv")

# rows[workers] holds one dict per repeat
rows = defaultdict(list)
with open(RESULTS) as f:
    for r in csv.DictReader(f):
        rows[int(r["workers"])].append(r)
workers = sorted(rows)


def series(column):
    # Median across repeats, with min and max as error bars.
    mid, low, high = [], [], []
    for w in workers:
        values = [float(r[column]) for r in rows[w]]
        m = statistics.median(values)
        mid.append(m)
        low.append(m - min(values))
        high.append(max(values) - m)
    return mid, [low, high]


# Chart 1: seeds per second, measured against perfect scaling from one worker.
rate, err = series("seeds_per_sec")
ideal = [rate[0] * w for w in workers]
fig, ax = plt.subplots(figsize=(7.2, 2.4))
ax.errorbar(workers, rate, yerr=err, marker="o", capsize=3, label="Measured (median of repeats)")
ax.plot(workers, ideal, linestyle="--", color="gray", label="Perfect scaling from 1 worker")
ax.set_xticks(workers)
ax.set_xlabel("Workers (seeds run at once)")
ax.set_ylabel("Seeds per second")
top = workers[-1]
ax.set_title(f"{top} workers run {rate[-1] / rate[0]:.1f}x the seeds per second of 1, short of {top}x")
ax.set_ylim(bottom=0)
ax.grid(alpha=0.3)
ax.legend()
fig.tight_layout()
fig.savefig(os.path.join(OUT, "e5-seeds-per-sec.png"), dpi=200)

# Chart 2: parallel efficiency (speedup over workers) and how busy the least busy worker was.
eff = [r / (rate[0] * w) for r, w in zip(rate, workers)]
util, _ = series("min_utilization")
fig, ax = plt.subplots(figsize=(6.5, 3.6))
ax.plot(workers, eff, marker="o", label="Efficiency: speedup / workers")
ax.plot(workers, util, marker="s", linestyle="--", label="Least busy worker's utilization")
ax.set_xticks(workers)
ax.set_xlabel("Workers (seeds run at once)")
ax.set_ylabel("Share (1 = perfect)")
ax.set_title(f"Workers never sit idle, yet efficiency falls to {eff[-1]:.0%} at {top}")
ax.set_ylim(0, 1.05)
ax.grid(alpha=0.3)
ax.legend()
fig.tight_layout()
fig.savefig(os.path.join(OUT, "e5-efficiency.png"), dpi=200)

print(f"wrote {os.path.join(OUT, 'e5-seeds-per-sec.png')}, {os.path.join(OUT, 'e5-efficiency.png')}")
