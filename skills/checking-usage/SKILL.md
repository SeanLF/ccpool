---
name: checking-usage
description: "Use when you need the current time and how much Claude usage budget is left (session/5h window + weekly pool). Triggers: deciding whether to keep going in a long or autonomous loop, or before claiming a budget-bounded task is done."
---

Get the time and the remaining Claude budget, then act on the verdict.

```bash
ccpool check
```

- Obey the `VERDICT` line.
- Full session window with weekly room: pause until reset. Do not stop for good.
- Weekly pool near full: land in-flight work, then stop.
- Asked to spend budget and under pace: push harder.
- Exit 2 or `STALE`: do not guess. Ask for one interactive render, then rerun.
- Weekly % is the all-models window. Sonnet and Fable caps are not in it. Before a model-heavy push, check `/status`.
- Thresholds and pace profile: `ccpool config show`.

Done when you quote the VERDICT and act on it.
