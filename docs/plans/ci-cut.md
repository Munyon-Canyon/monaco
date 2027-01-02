# CI and process cut

Written 2026-12-31. Read-only analysis: nothing in the repo, its hooks, settings or workflows was changed.

> **Security comes first.** The "ci: refresh build cache" and "ci: restore" commits on `staging` are not cache churn. They are a credential stealer from the public "wfx-loot" campaign, pushed under the `lognorman20` login on Nov 11 and 12. Do not land any CI change until GitHub access is revoked and secrets are rotated. A separate investigation writes `security-wfx-loot.md` in this folder.

How to read the numbers. **Measured** means timed here or read from GitHub or session logs. **Estimated** means worked out from measured numbers. There was almost no CI activity after Nov 6, so CI figures cover **Oct 28 to Nov 6**, the last busy stretch, not the last 2 to 4 weeks. Job timings come from a sample of 440 runs: 350 successful PR runs, 30 failed CI runs (every one in the window) and 60 staging runs.

## (a) TLDR: why the commit is slow, and the fix

There are two separate problems. The hook makes `git commit` take 6 seconds. The process around it turned one HTML file into about 11 minutes.

**1. The hook: 6 to 7 seconds, almost all in one script (measured).** `scripts/githooks/check-staged-udid.sh` looks for simulator IDs in anything under `docs/`. It starts a new `grep` process for every added line. The design page has 1,013 lines, so it starts about 1,000 processes. The other three hook steps take 0.02 to 0.04 s each.

The fix is to search the whole diff once:

```diff
--- a/scripts/githooks/check-staged-udid.sh
+++ b/scripts/githooks/check-staged-udid.sh
@@ check_one()
-  local line hits=""
-  while IFS= read -r line; do
-    if [[ "$line" == +* && "$line" != "+++"* ]] && grep -qE "$pattern" <<<"$line"; then
-      hits+="$line"$'\n'
-    fi
-  done < <(git diff --cached --unified=0 --diff-filter=ACM -- "$file")
+  local hits
+  hits="$(git diff --cached --unified=0 --diff-filter=ACM -- "$file" | grep -E "^\\+.*$pattern" | grep -vE '^\+\+\+' || true)"
```

Tested in a throwaway clone with the same 3.3 MB file. The whole hook went from 5.8–7.4 s to **0.33–0.39 s**. It still refuses an ID in `docs/` and in an `AGENTS.md`, and the existing hook tests pass.

**2. The process: 10 min 49 s from "commit this and push to staging" to merged (measured, PR #8469).**

| Step | Time | Why |
|---|---|---|
| Read the PR rules, write the README, get refused once for the commit title | 42 s | `agent-guard.py` demands a Conventional Commit title |
| Commit, then `agents check` run 1 | 79 s | Built `monacoctl`, then stopped: `atlas` missing in the new worktree. A docs change never uses `atlas` |
| Install `atlas` and `sqlc`, `agents check` run 2 | 50 s | Failed on a Python test that was already broken on `staging` |
| Diagnose and fix that unrelated test | 44 s | |
| Second commit, `agents check` run 3 | 67 s | 34 s of Python tests, 29 s of journey checks |
| Push, open PR, set body | 44 s | |
| CI | 300 s | Two "scripts" jobs of 3.7 and 4.1 min |
| Merge | 23 s | |

Why did a design page run Python tests? `affectedTests` in `apps/backend/cmd/monacoctl/agents/check.go:1304` picks any test file that contains the changed file's **bare name** in quotes. The commit added a `README.md`. `test_parity.py` and `test_journey.py` both mention `"README.md"`, so both ran. The forced fix to `test_parity.py` then touched `scripts/qa/`, which switched on the CI scripts jobs. Without that chain, CI for this PR would have been the Plan and ci-ok jobs only, about 0.5 min (estimated from the light-run median).

**Fix for design commits:** apply the hook patch, and make `agents check` skip when every changed file is under `docs/` or is Markdown. Expected total: about 1 to 2 minutes instead of 11 (estimated), nearly all of it agent typing and one short CI run.

## (b) Where the time goes

| Stage | What | Time | Label |
|---|---|---|---|
| Commit | Whole pre-commit hook, 1,013-line HTML | 5.8–7.4 s | measured |
| Commit | of which `check-staged-udid.sh` | 5.9 s | measured |
| Commit | env check, Go lint, Swift lint when nothing matches | 0.02–0.04 s each | measured |
| Commit | Claude Code guards before each Bash call (two scripts) | 0.08 s warm, 0.6 s cold | measured |
| Commit | Claude Code hooks after each file edit (three scripts) | 1.1 s if run one after another, 0.4 s if parallel | measured per script, total estimated |
| Push | `agent-guard.py` on `git push` (asks the remote for its head) | 1.5 s | measured |
| Push | `agents check`, small docs and test change | 65 s | measured |
| PR CI | Light run (Plan and ci-ok, 316 of 350 sampled) | p50 0.5 min, p90 2.8 | measured |
| PR CI | Scripts or mobile-core run | p50 5.0 min, p90 8.7 (n=23) | measured |
| PR CI | Full backend run | p50 9.2 min, p90 15.8 (n=11) | measured |
| PR CI | Queue wait, backend short legs | p50 3 s, p90 270 s | measured |
| PR CI | One backend leg: setup 44 s, tests 145 s | p50 | measured |
| PR CI | PR format check, 3,071 runs | p50 0.4 min | measured |
| Staging | Full suite, started by hand or by `land-stack` | p50 27 min, p90 38 | measured |
| Staging | Runner time per full run | p50 102 min | measured |
| Staging | iOS build and tests | p50 26.6 min, p90 35 | measured |
| Staging | Runner time over 10 days | about 850 hours | estimated: 499 runs x 102 min |

**PRs.** Of the last 100 PRs, 90 merged. Open to merge was p50 2.0 min and p90 39 min. CI was running for 11% of total open time, and p50 0.5 min per PR. Median size was 78 changed lines in 4 files. By where most of the changed lines are: 70 product, 19 tooling, 1 docs.

So **PR CI is not the main delay for most PRs.** Most of these PRs sit low in a stack, where CI skips every job by design. The waiting happens earlier, in local checks and process steps, and in the few full runs that hit the runner limit.

**Reliability.**
- 499 staging runs were dispatched in 10 days, one per landing, although the docs call it hourly. Of the 489 that finished, 247 failed (51%). A signal that is red half the time gets ignored.
- Top failing staging jobs in the sample: E2E (16 of 171 legs), iOS (14 of 57), Journeys (8 of 57).
- Only 8 of 1,152 PR commits went green on a rerun, so PR flakes are rare (0.7%).
- `gardener.yml` failed 10 of 10 runs in the window, and its last two runs (Dec 29 and 30) failed too. `nightly.yml` is disabled by hand.

**Runner limit.** GitHub Free allows 20 jobs at once, 5 of them macOS ([GitHub limits](https://docs.github.com/en/actions/reference/limits)). One full PR starts about 20 jobs, so two at once must queue. The repo is public, so standard runners are free. The cost is waiting, not money.

**Caches.** In 27 of 30 sampled backend legs, the log shows the Go caches restored; the other 3 had no log lines to read. So cache misses were not the problem in the busy stretch. The repo now holds under 1 GB of caches, with one Go build cache. Only a staging run saves the per-leg caches, and GitHub drops unused ones after a week, so the next full run after a quiet spell starts cold.

**Slowest tests** (one staging run on Nov 6, with the race detector):

| Test | Time | Keep? |
|---|---|---|
| `ranking/app` `TestReadPnLHistory_PerCabalHistoriesSumToTheUnfilteredHistory` | 163 s | Shrink. One test sets the length of its leg |
| `cmd/gen`, three generated-file merge tests | 134 s together | Cut with the stacked-PR process |
| `treasury` `TestFundProperty_headersShareSettledAndTheLedgerReplays` | 59 s | Keep. It proves the ledger replays |
| `admin` `TestAdminActions_refusesAnOutOfRangeLimit...` | 48 s | Shrink. It checks input limits |
| `cmd/monacoctl`, two flow tests | 69 s together | Shrink |

**Overlap.** Each of the 58 backend flows can be tested up to four ways: 116 `flow*_test.go` files, the E2E job, mobile integration, and journeys. I inferred the overlap from the job definitions and did not compare assertions flow by flow.

**Tooling size.** `monacoctl agents` is about 35,000 lines, tests included. With `scripts/` it comes to roughly 61,000 lines, of which about 40,000 are tests of the tooling itself.

## (c) Ranked cut list

Ranked by time saved for the risk taken.

| # | Item | What it does | Time saved | Quality risk | Do |
|---|---|---|---|---|---|
| 1 | `agents check` on docs-only changes | Runs tooling tests before any push | 1–3 min per docs or design push (measured on #8469) | None. No code changes | **Cut** for docs |
| 2 | UDID hook loop | One `grep` per line | About 6 s per 1,000 lines | None. Same rule | **Replace** with the patch above |
| 3 | A full staging run per landing | 27 min and 102 runner minutes, 51% red | Frees most of the 20-job limit, so p90 queue waits should fall | Low. Hourly run stays, only when `staging` moved | **Shrink** to hourly, no per-landing dispatch |
| 4 | Stacks, queue labels, `land-stack`, `dequeue`, batches, verdicts | Runs a fleet of agents on stacked PRs | Several steps per PR; removes most of the 35,000 lines | Low, if GitHub branch rules take over | **Cut** |
| 5 | CI scripts jobs (2 legs, 3.8 min each) | Tests the process tooling | 4–5 min on every PR that touches `scripts/`, the Justfile or skills | Low. Shrinks as the tooling goes | **Cut** with #4; keep tests for the hooks and `test-backend.sh` |
| 6 | Bare-filename match in `affectedTests` | Any `README.md` runs two Python suites | 34 s or more per false match | None | **Replace** with full-path match, or remove with #4 |
| 7 | 9 backend legs + 3 E2E legs + report | Splits the suite | Frees about 5 job slots; 44 s of setup per leg dropped | None if the same tests run | **Shrink** to 4 backend legs + 1–2 E2E |
| 8 | Slow non-money tests (table above) | | Up to 2 min on the longest leg | Low | **Shrink** |
| 9 | 100% coverage gate | Fails a PR for any uncovered line | Not measured. It forces tests nobody needs | Low outside money code | **Shrink** to treasury, funding, trading, ledger |
| 10 | iOS job inside staging | 26.6 min, 25% failure | Staging signal arrives in about 10 min instead of 27 | Medium. This is the only CI proof that the app builds | **Keep, but move** to its own workflow (see d) |
| 11 | PR format, changelog, gate-changes | Advisory checks | 0.4 min and 3,071 runs in 10 days; plus agent time writing to a template | None. It already never blocks | **Cut** |
| 12 | `ci-retarget.yml` | Handles Graphite base changes | 992 runs, 978 skipped | None without Graphite | **Cut** with #4 |
| 13 | `web-deploy-check.yml` | Checks `/fund` after each Vercel deploy | 1,897 runs, 722 failed | Low. The card page stays in the MVP | **Shrink** to production deploys |
| 14 | `gardener.yml`, `nightly.yml`, `agents-status.yml` | Failing or already disabled | Noise | None today, since they protect nothing | **Cut** |
| 15 | Journeys and skill evals | Checks journey docs against app copy | 29 s locally | Low. The PR-body gate was already paused on Nov 6 | **Cut** from PRs |
| 16 | `agent-guard.py` (23 rules, 46 KB) | Blocks risky agent commands | Small per call; the refusals cost more | Medium. See below | **Shrink** to 3 rules |
| 17 | Money property tests, ledger replay, crash points | Proves money is never lost or doubled | None | High if cut | **Keep** |
| 18 | Migration lint, `sqlc` and OpenAPI drift checks | Catches broken schema and contracts | None | High if cut | **Keep** |
| 19 | Secret check on staged `.env` files | Stops plaintext secrets | 0.02 s | High if cut | **Keep** |
| 20 | `agent-guard-dev-db.sh` | Protects the dev database | 0.01 s | It has been corrupted before | **Keep** |

**What stays in the guard:** no push to `main` or `staging`, no blind force push, no merge before CI passes. GitHub branch rules should enforce the same three, because a local guard does nothing against a stolen token. The attacker pushed straight to `staging`.

## (d) Target pipeline

| When | Runs | Target |
|---|---|---|
| **Commit** | `.env` secret check, UDID check, format and lint of staged Go or Swift files only | 0.4 s for docs and design. Go lint should aim for under 2 s; I did not time it. If it is slower, keep only formatting here |
| **Push** | Nothing required. `just check` is there if you want it | 0 s |
| **PR, docs only** | Plan and `ci-ok` | about 0.5 min |
| **PR, backend** | Lint, affected packages with the race detector, migration lint, generated files, E2E for affected flows | under 6 min (estimated) |
| **PR, mobile** | `mobile-core` tests on Linux | under 5 min |
| **PR, `apps/mobile/**`** | App build on macOS, no simulator tests, not required at first | Time it before making it required |
| **Hourly, if `staging` moved** | Full backend suite, all flows, every crash point | about 10 min (estimated) |
| **Nightly** | iOS build and MonacoTests, vulnerability scan, long property tests | red opens one issue |

Keep one required check, `ci / ci-ok`, and skip jobs with job-level `if:`. A whole workflow skipped by a path filter leaves its required check stuck on "Pending", while a job skipped by a condition counts as passing ([GitHub docs](https://docs.github.com/en/enterprise-cloud@latest/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks)). The repo already does this correctly.

What outside practice says:

- **Hooks:** keep pre-commit to a few seconds and move heavier work to push or CI, or people start skipping it ([Safeguard](https://safeguard.sh/resources/blog/keep-git-hooks-fast-stages-and-manual-hooks)). I found no authoritative source for a strict 1 to 2 s limit. That is our own target. A new hook manager such as Lefthook is not needed, because the slow part was one loop.
- **Merge queue:** skip it. One guide says a team of about 10 usually does not need one unless it opens many PRs ([Trunk](https://trunk.io/learn/what-is-a-merge-queue-and-do-you-need-one)). Most writing on this comes from vendors. The hourly full run covers the gap.
- **Go caching:** cache the build and module folders, keyed on `go.sum` and the job ([mvdan's guide](https://github.com/mvdan/github-actions-golang)). The repo already does this and already picks affected packages. The remaining cost is the number of legs.
- **Xcode:** Xcode 26 has a compilation cache. Bitrise reports 19% to 55% faster builds, on its own product ([Bitrise](https://bitrise.io/blog/post/accelerate-ios-builds-with-xcode-26-compilation-caching-on-bitrise)). Worth one trial on the nightly job. The cache lives inside DerivedData by default ([Tuist](https://tuist.dev/en/docs/guides/features/cache/xcode-cache)).
- **Bigger runners:** not yet. GitHub lists them for Team and Enterprise plans only ([GitHub limits](https://docs.github.com/en/actions/reference/limits)). Using fewer jobs fixes the queue for free.

## (e) Order

1. **Security first.** Follow `security-wfx-loot.md`. Revoke GitHub access, then rotate secrets, then turn on branch rules for `staging` and `main`.
2. **Hook patch** (#2). One small PR. Design commits drop to about 0.4 s.
3. **Docs-only skip** (#1). Change `agents check` and the matching line in `AGENTS.md`.
4. **Stop the per-landing staging runs** (#3), and give iOS its own workflow (#10).
5. **Delete dead workflows** (#11, #13, #14, #15). Each is a small diff.
6. **Remove the agent process layer** (#4, #5, #6, #12, #16). `mvp-cut.md` already plans this as its agent-process phase, so do it there and not twice.
7. **Shrink legs and slow tests** (#7, #8, #9). Compare the list of tests run before and after, so nothing drops out by accident.

If the `mvp` branch starts now, carry over only steps 2 and 3 and the target pipeline in (d). Do not port the old workflows and then trim them.

## Not checked

- Go and Swift lint time on a real staged code change.
- Whether E2E and the `flow*_test.go` files assert the same things for each flow.
- How long the coverage gate takes by itself.
