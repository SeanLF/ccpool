---
name: checking-usage
description: "Use when you need the current time and how much Claude usage budget is left (session/5h window + weekly pool). Triggers: deciding whether to keep going in a long or autonomous loop, or before claiming a budget-bounded task is done."
---

Get the time and the remaining Claude budget, then act on the verdict.

```bash
ccpool check
```

- Read the `VERDICT` for pace. It does not raise effort, widen scope or start new work.
- Full session window with weekly room: pause until reset. Do not stop for good.
- Weekly pool near full and reset far off: finish the current step, then stop. `COAST` (reset within 12h): keep going.
- Only if the user asked you to spend budget, and you are under pace: push harder.
- `BURN DOWN`: tell the user which work that can wait it could pay for. Start it only when asked.
- Exit 2, `STALE` or `UNKNOWN`: report it. Do not guess.
- Weekly % is the all-models window. Per-model caps are not in it. Say so to the user before a model-heavy push.
- Thresholds and pace profile: `ccpool config show`.

Done when you quote the VERDICT and act on it.
