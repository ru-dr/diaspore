# E3: seeds per second for each setup at each range size, from the coordinator's results.
# Run from the repo root: python3 experiments/e3-scaling-out/plot.py
# Each folder in results/ is one sweep, named <label>-r<range>, such as 2m-8w-r10.
import json
import os
import re
from collections import defaultdict

HERE = os.path.dirname(os.path.abspath(__file__))
RESULTS = os.path.join(HERE, "results")

rows = []
for name in sorted(os.listdir(RESULTS)):
    m = re.fullmatch(r"(.+)-r(\d+)", name)
    folder = os.path.join(RESULTS, name)
    if not m or not os.path.isfile(os.path.join(folder, "coordinator.json")):
        continue
    with open(os.path.join(folder, "coordinator.json")) as f:
        coord = json.load(f)
    with open(os.path.join(folder, "sweep.json")) as f:
        sweep = json.load(f)
    utils = [w["utilization"] for w in sweep["by_worker"].values()]
    machines = {w.split("/")[0] for w in sweep["by_worker"]}
    rows.append({
        "label": m.group(1), "range": int(m.group(2)), "machines": len(machines), "workers": len(utils),
        "seeds_per_sec": coord["seeds_per_sec"], "wall_s": coord["wall_seconds"], "leases": coord["leases"],
        "reassigned": coord["reassigned"], "duplicates": coord["duplicates"],
        "mismatches": len(coord["hash_mismatches"]), "failed": len(sweep["failed_seeds"]),
        "lease_handling_p50_us": coord["lease_handling"]["p50_us"], "lease_rtt_p50_us": coord["lease_rtt"]["p50_us"],
        "lease_rtt_p99_us": coord["lease_rtt"]["p99_us"], "min_util": min(utils) if utils else 0,
        "floret_wait_share": sweep["floret_wait_share"],
    })

cols = ["label", "range", "machines", "workers", "seeds_per_sec", "wall_s", "leases", "reassigned", "duplicates",
        "mismatches", "failed", "lease_handling_p50_us", "lease_rtt_p50_us", "lease_rtt_p99_us", "min_util",
        "floret_wait_share"]
print("| " + " | ".join(cols) + " |")
print("|" + "---|" * len(cols))
for r in rows:
    print("| " + " | ".join(f"{r[c]:.3g}" if isinstance(r[c], float) else str(r[c]) for c in cols) + " |")

try:
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    plt.style.use(os.path.join(os.path.dirname(HERE), "diaspore.mplstyle"))  # brand colours and type
except ImportError:
    print("matplotlib is not installed; the table above has every number")
    raise SystemExit(0)

# Chart: seeds per second for each setup, one bar group per range size.
by_range = defaultdict(dict)
labels = []
for r in rows:
    by_range[r["range"]][r["label"]] = r["seeds_per_sec"]
    if r["label"] not in labels:
        labels.append(r["label"])
ranges = sorted(by_range)
# Readable names for the setups we ran; any other label is shown as is.
NAMES = {"1m-4w": "laptop, 4 workers", "ec2-1m-2w": "t3.large, 2 workers"}
fig, ax = plt.subplots(figsize=(7.2, 2.4))
width = 0.8 / max(1, len(ranges))
for i, size in enumerate(ranges):
    xs = [j + i * width for j in range(len(labels))]
    ax.bar(xs, [by_range[size].get(l, 0) for l in labels], width, label=f"range {size}")
ax.set_xticks([j + width * (len(ranges) - 1) / 2 for j in range(len(labels))])
ax.set_xticklabels([NAMES.get(l, l) for l in labels])
ax.set_xlabel("Setup (one machine each)")
ax.set_ylabel("Seeds per second")
ax.set_title("Seeds per second by range size")
ax.grid(axis="y", alpha=0.3)
ax.legend()
fig.tight_layout()
out = os.path.join(RESULTS, "e3-seeds-per-sec.png")
fig.savefig(out, dpi=200)
print("wrote", out)
