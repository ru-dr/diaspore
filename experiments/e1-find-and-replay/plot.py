# Plots E1 results from results/summary.csv: the failure rate per bug and fault mix, and which checker caught each failure.
# Run from the repo root, after main.go: python3 experiments/e1-find-and-replay/plot.py
import csv
import os

import matplotlib

matplotlib.use("Agg")  # write PNG files, no window needed
import matplotlib.pyplot as plt

HERE = os.path.dirname(os.path.abspath(__file__))
plt.style.use(os.path.join(os.path.dirname(HERE), "diaspore.mplstyle"))  # brand colours and type
OUT = os.path.join(HERE, "results")

with open(os.path.join(OUT, "summary.csv")) as f:
    rows = list(csv.DictReader(f))

mixes = ["base", "slow", "slow+drop", "slow+drop+dup", "crash", "all"]
bugs = ["flush", "stale-reads", "none"]
labels = {"flush": "flush bug", "stale-reads": "stale-reads bug", "none": "no bug (control)"}
cell = {(r["bug"], r["mix"]): r for r in rows}

# Chart 1: share of seeds that fail, per fault mix, one bar per bug.
fig, ax = plt.subplots(figsize=(7.2, 2.8))
width = 0.27
for i, bug in enumerate(bugs):
    xs = [m + (i - 1) * width for m in range(len(mixes))]
    rate = [100 * float(cell[(bug, mix)]["fail_rate"]) for mix in mixes]
    ax.bar(xs, rate, width, label=labels[bug])
    for x, r in zip(xs, rate):
        ax.text(x, r + 1.5, f"{r:.0f}", ha="center", fontsize=7)
ax.set_xticks(range(len(mixes)))
ax.set_xticklabels([m.replace("+", "\n+") for m in mixes], fontsize=8)
ax.set_xlabel("Faults on top of the 1-20 ms base delay")
ax.set_ylabel("Seeds that fail (%)")
ax.set_ylim(0, 108)
ax.set_title("Each bug fails only under the fault that triggers it")
ax.grid(axis="y", alpha=0.3)
ax.legend(fontsize=8, loc="upper left")
fig.tight_layout()
fig.savefig(os.path.join(OUT, "e1-failure-rate.png"), dpi=200)

# Chart 2: for every cell that failed, how many failures both checkers caught and how many only linearizability caught.
failing = [(b, m) for b in bugs for m in mixes if int(cell[(b, m)]["failed"]) > 0]
names = [f"{b}, {m}" for b, m in failing]
both = [int(cell[c]["acked_writes_failed"]) for c in failing]  # no run failed acked-writes alone
lin_only = [int(cell[c]["lin_only"]) for c in failing]
fig, ax = plt.subplots(figsize=(7.5, 3.6))
ys = range(len(failing))
ax.barh(ys, both, label="caught by both checkers")
ax.barh(ys, lin_only, left=both, label="caught by linearizability only")
for y, b, l in zip(ys, both, lin_only):
    ax.text(b + l + 5, y, f"acked-writes missed {l} of {b + l}", va="center", fontsize=7)
ax.set_yticks(list(ys))
ax.set_yticklabels(names, fontsize=8)
ax.invert_yaxis()
ax.set_xlabel("Failing seeds out of 500")
ax.set_xlim(0, 700)  # room for the labels
ax.set_xticks(range(0, 501, 100))
ax.set_title("acked-writes misses failures that linearizability catches")
ax.grid(axis="x", alpha=0.3)
ax.legend(fontsize=8, loc="upper right")
fig.tight_layout()
fig.savefig(os.path.join(OUT, "e1-checkers.png"), dpi=200)
