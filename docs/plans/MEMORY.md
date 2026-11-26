# Project map

Read [owner instructions](AGENTS.md) and [ownership](OWNERS.md) before owner work. [README](README.md) links the work. The layer manifest, capture, replay, and migration work and its verified implementation are tracked in [execution state](theme-001-layer-format/EXEC_STATE.md). The implementation is in `../../internal/`; the current model uses manifest-defined composition only. [Task zero](theme-000-meta/EXEC_STATE.md) maintains this plan home.

Last audited: 2026-11-11. Evidence: user direction, current checkout and upstream guide. Audited after implementation against the plan, source, and validation; audit on the next material change.

2026-11-11: User redirected the layer-format work toward multiple repositories and `git-clone` base operations. See the active plan; prior Codex-specific upstream model is being reassessed.

The layerctl authoring and management walkthrough is in `../../skills/layerctl/references/authoring.md`.

2026-11-11: Generated commit messages now use multiline TOML while retaining exact bytes. Graphs show explicit dependencies or the preceding enabled layer when omitted; `depends-on = []` declares none.

Completed layerctl follow-up: bare Git pre-checkout scripts return a commit or tree SHA, and clone `dir` can be omitted; see [plan](theme-001-layer-format/completed/plan-03%20Pre-checkout%20script.md).

Script operations and clone hooks use the workspace root as their current directory. Clone hooks retain bare Git context and expose `LAYERCTL_GITCLONE_BARE_DIR` and `LAYERCTL_GITCLONE_INDEX_FILE`; see the [completed follow-up](theme-001-layer-format/completed/plan-04%20Align%20script%20working%20directories.md).

2026-11-13: Removed the original `upstream.json` mode, legacy layers and migration command at the user’s request. Old definitions are rejected; incomplete projections made by earlier versions may require recreation.

2026-11-17: The standalone repository publishes versioned releases from tag-triggered GitHub Actions. The initial release and Go-install version fix are recorded in the [completed release plan](theme-001-layer-format/completed/plan-05%20Publish%20first%20release.md).
