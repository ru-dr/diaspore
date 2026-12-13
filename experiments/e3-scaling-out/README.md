# E3: Scaling out across machines

Write-up: [REPORT.md, E3](../REPORT.md#e3-scaling-out-across-machines).

- `coordinator.sh <label> <range> [seeds]` starts `diaspore coordinator` over `examples/kv/diaspore.yaml` and writes to `results/<label>-r<range>/`. Start workers with `diaspore worker -coordinator http://<host>:7070 -config examples/kv/diaspore.yaml -workers <n>`.
- `plot.py` prints a table from every `results/*/coordinator.json` and `sweep.json`, and draws `e3-seeds-per-sec.png` when matplotlib is installed.
- `results/1m-4w-r{1,10,100}`: laptop, 4 workers, seeds 1 to 5,000.
- `results/ec2-1m-2w-r{1,10}`: one AWS t3.large, 2 workers, seeds 1 to 2,000. Only the JSON files are kept, here and above; rerun the sweep to get the `.pappus` files.
