# AGENTS.md

Guidelines for agents and contributors working in this repository.

## Keep the Repository Lean (No Large or Generated Files)

Do **not** commit large binary files, screenshots, generated reports, or regenerated test fixtures into Git:

- **Never commit:**
  - `reports/` (playthrough reports, screenshots, JSON logs, browser QA outputs)
  - `testdata/` (generated parity and legacy-save fixtures)
  - `*.png` (and any other captured screenshots or generated images)
  - `node_modules/`
  - `.civic-data/` (local server save directory)
  - Compiled binaries (`civic-frontier`, `*.exe`, `*.test`) and profiling outputs (`*.cpuprofile`, `*.memprofile`)
- **Do not use `git add -f`** to bypass `.gitignore` for any of the above.
- **Check staged files before committing:** Inspect `git status` and file sizes (`git diff --cached --stat`) to confirm no large artifacts or screenshots are included. Keep committed files small and text/source-focused.

## Regenerating Ignored Local Artifacts

- **Test fixtures (`testdata/`):** `simulation_test.go` reads `testdata/parity.json` and `testdata/legacy-save.json`. On a fresh clone where `testdata/` is absent, regenerate them locally before running Go tests:
  ```sh
  mkdir -p testdata && node tests/generate-parity.mjs
  go test ./...
  ```
- **Browser QA outputs (`reports/`):** Scripts under `tests/` (`browser.mjs`, `transport-browser.mjs`, `backend-browser.mjs`, `backend-restart.mjs`) write screenshots and JSON proofs into `reports/` locally; leave them untracked/ignored.

## Quick Commands

- Start the game server: `go run .` (serves at `http://127.0.0.1:8080`)
- Run Go tests: `go test ./...` / `go test -race ./...`
- Run Go benchmark: `go run . -benchmark 30`
