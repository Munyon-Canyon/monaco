# Fast CI for the `mvp` branch

Written 2027-01-01. Research only: nothing in the repo, its workflows, settings or secrets was changed. It builds on `ci-cut.md` and decision CI1 (a backend-only PR gets its required check in under 1 minute).

## Under 1 minute is possible at p50 on free GitHub runners, with about 6 seconds to spare

**The estimate is 54 s for a PR that changes one module. Three changes carry it: stop cloning a database per test, test the changed module instead of everything that imports it, and run one job instead of 25.**

- Today the same kind of PR takes 9.3 min at p50 and 17.1 min at p95 (measured, 67 runs).
- Nothing here has run on a GitHub runner yet. The 54 s is an estimate built from measured parts.
- It does not hold for every PR. See "Which targets GitHub-hosted runners cannot reach".
- **Decided (Logan, 2027-01-01):** "affected packages only" means "the changed module". Read literally, it meant almost the whole suite.

**How numbers are labelled.** *Measured (CI)* comes from GitHub run data or job logs. *Measured (Mac)* was timed on this M2 with 4 CPUs allowed, while other work kept the load between 15 and 88, so treat it as slow and noisy. *Estimated* is worked out from those. *Vendor claim* is a seller's own number.

## Where the time goes today

### Most PRs are already fast, and backend PRs are not

**The last 150 finished CI runs had a p50 of 26 s, because 138 of them skipped the real jobs.**

There has been almost no CI since Nov 6, so the 150 runs cover **Nov 4 to Nov 6**. Only 3 of them were backend runs. For backend numbers I used every backend run from **Oct 28 to Nov 6**, which is 67 runs.

| Runs | n | p50 | p95 | Label |
|---|---|---|---|---|
| Last 150, push to `ci-ok` | 150 | 26 s | 297 s | measured (CI) |
| of which backend | 3 | 363 s | 385 s | measured (CI), tiny sample |
| of which scripts or mobile-core | 9 | 297 s | 320 s | measured (CI) |
| All backend runs, Oct 28 to Nov 6 | 67 | 562 s | 1,027 s | measured (CI) |

One backend run uses 25 jobs and 66 runner-minutes at p50 (measured, CI).

### The critical path is the slowest test leg, then a report job

**Queueing for the slowest leg, then running it, is most of the wait.** These are medians over 60 runs (measured, CI). They do not add up exactly, because each is its own median.

| Step on the critical path | p50 | p95 |
|---|---|---|
| Push to first job start | 3 s | 140 s |
| Plan job | 13 s | 33 s |
| Wait for the slowest leg to get a runner | 77 s | 487 s |
| Slowest backend test leg | 269 s | 337 s |
| Wait for the report job | 3 s | 148 s |
| Report job (coverage, flows) | 55 s | 68 s |
| Report finished to `ci-ok` finished | 20 s | 235 s |

### Queue, setup and execution per job

**Execution is the largest part of every slow job, and setup alone is already over the whole 15 s setup target.** Each cell is p50 / p95 in seconds, over the 67 backend runs (measured, CI).

| Job | Queue | Setup | Execution | Total |
|---|---|---|---|---|
| Backend tests, short legs (8) | 28 / 397 | 53 / 102 | 140 / 213 | 211 / 298 |
| Backend tests, rest leg | 33 / 357 | 74 / 124 | 179 / 234 | 263 / 338 |
| golangci-lint | 3 / 197 | 31 / 48 | 157 / 197 | 198 / 235 |
| nogo, comments, OpenAPI, migrations, vuln | 3 / 293 | 50 / 95 | 146 / 174 | 201 / 254 |
| Ready (vet, tidy, generated files) | 3 / 337 | 24 / 40 | 166 / 194 | 199 / 224 |
| E2E (3 legs) | 3 / 267 | 47 / 94 | 103 / 218 | 177 / 299 |
| mobile-core Swift | 18 / 170 | 62 / 84 | 160 / 214 | 228 / 288 |
| Backend report | 3 / 149 | 11 / 20 | 38 / 54 | 55 / 68 |
| Plan | 2 / 94 | 6 / 22 | 2 / 5 | 13 / 32 |

Queueing is self-inflicted. In the quiet Nov 4 to 6 stretch, 90% of jobs in the sampled runs started within 5 s. Across the whole window the p95 was 240 s (measured, CI), because each backend PR starts about 25 jobs and the free plan runs 20 at once.

## Four findings drive the plan

### 1. Cloning a database for every test is the main cost of module tests

**In the governance module, creating and dropping databases filled about 161 s of a 166 s run.**

- 563 clones took 0.85 s each and 563 drops took 0.24 s each, across 4 parallel tests (measured, Mac, Postgres with its default durability settings).
- In that profiled run most tests failed after their clone, because of a log option I had added. Only the clone timings from it are used. Normal passing runs took 176 to 196 s.
- The race detector is not the problem here: 170 s with race and coverage, 196 s without (measured, Mac, noisy).
- Reusing a database and deleting its rows took **16 ms**. Cloning and dropping the same 24-table database took about **360 ms** (measured, Mac, 4 at once).
- `TRUNCATE` is the wrong tool: 163 ms (measured, Mac).
- CI uses an in-memory Postgres, so its clones should be cheaper. I could not measure by how much. Governance still took 66 to 108 s there (measured, CI, two runs).

### 2. "Affected packages" currently means nearly everything

**A change to `governance/domain` reaches packages holding 3,023 of the suite's 3,099 test-seconds.**

- The plain reverse-dependency set is 117 of 194 packages (measured from `go list`). The cause is that the `testkit` packages import 11 modules, and modules import each other.
- The current selector prunes some of that. It still picked a median of 118 packages in 14 PR runs (measured, CI logs).
- The module by itself is 6 packages and about 100 test-seconds.
- Selecting the packages took 14 s at p50 (measured, CI), mostly compiling the tool that selects them.

### 3. CI lint is slow because the wrong Go cache is restored

**With both caches warm, `golangci-lint ./...` takes 6 s. With an empty Go build cache it takes 182 s, even with its own cache warm (measured, Mac).**

- CI saves the Go cache from race-enabled test legs. Lint, `nogo` and `vet` need the normal build, which is mostly missing from it. That cause is inferred; the numbers fit.
- CI lint ran 168 s at p50 and reported a cache hit every time I checked. On Jan 1, with no Go change since that cache was saved, it still took 99 s (measured, CI).
- `nogo` shows the same pattern: 120 s in CI, and 110 s cold against 17 s warm on the Mac.

### 4. Linting the whole tree is never PR-sized

**Adding one constant to a domain package made `golangci-lint ./...` take 221 s with warm caches. Linting only that package took 4 s (measured, Mac).**

- A change in an outer package, `governance/adapters`, still cost 98 s for `./...` and 2.4 s for `governance/...`.
- So a PR lints its changed module, and the full run lints everything.

## The 1-minute budget

**Budget for a PR that changes one module, on one `ubuntu-24.04` runner (4 CPUs, 16 GB).** Numbers in brackets are checklist items.

| Line | Today | Label | Target (estimated) | What closes the gap |
|---|---|---|---|---|
| Queue | 3 s p50, 20 s p95 when quiet | measured (CI) | 3 s | One job per PR instead of 25 [12, 49] |
| Runner sets up the job | 1 s | measured (CI) | 1 s | Nothing to gain |
| Checkout | 5 s, full history | measured (CI) | 3 s | Depth 2, and a smaller tree after D7 [13] |
| Go toolchain | 7.5 s | measured (CI) | 0 s | Pin `go.mod` to the Go already on the image [9] |
| Restore caches | 5.7 + 9.8 s, one after the other | measured (CI) | 9 s | Restore both at once; save a normal build, not a race build [16, 22] |
| Start Postgres | 15 s p50, 46 s p90 | measured (CI) | 0 s on the path | Use the image's own Postgres 16, started during the cache restore [14] |
| NATS | 0 s | read from code | 0 s | Tests already run it inside the process |
| Install atlas, sqlc, golangci-lint | 3 s | measured (CI) | 0 s on the path | Keep the binaries in the tool cache [9, 23] |
| Build the template database | 7.6 s for 168 migrations | measured (Mac) | 0 s on the path | One baseline migration, run during the compile. One schema file loaded in 1.6 s [40] |
| Choose packages | 14 s | measured (CI) | 2 s | Prebuilt tool and the module rule. `go list` alone is 1.8 s on the Mac [36] |
| Compile, vet, lint, `nogo` | 35 s to the first test result; lint 168 s, `nogo` 120 s, vet about 146 s | measured (CI) | 15 s | Right cache, changed module only, all in parallel [20, 48] |
| Tests | 115 s p50 per leg, including package choice and compile | measured (CI) | 20 s | Reused databases, one module, no race or coverage [36, 40] |
| Generated files | about 9 s once compiled | measured (CI) | 0 s on the path | Only when queries, migrations or the API spec change, in parallel |
| Plan, report and `ci-ok` jobs | 13 + 55 + 5 s, plus waits | measured (CI) | 0 s | The one job is the required check [49] |
| Finish | 1 to 2 s | estimated | 1 s | No uploads on success |
| **Total** | **562 s p50** | measured (CI) | **54 s** | |

Two lines are the risk, and together they are 35 of the 54 seconds:

- **Compile, vet and lint (15 s).** Four CPUs share this work. A change to a widely imported domain package recompiles more; `go build ./...` after such an edit took 14 s by itself (measured, Mac, load 58).
- **Tests (20 s).** Taking the clone time out of the passing governance runs leaves about 15 to 35 s (estimated). Notify, social, treasury and ranking carry two to three times as much test time as governance. They need the MVP cut, smaller tests or a second job.

### What the single job does

1. Check out with depth 2.
2. Start together: restore the module cache, restore the build cache, start Postgres in memory. GitHub added parallel steps in [June 2026](https://github.blog/changelog/2026-06-25-actions-steps-can-now-be-run-in-parallel/).
3. Run `scripts/check.sh`, the same script as `just check`. It picks the module, then runs build, vet, lint, `nogo`, the comment check and tests in parallel.
4. Run the migration, query and API checks only when those files changed.

### What a one-module rule gives up

**A behaviour break in a different module is found by the full run, not by the PR.** Logan took this trade on 2027-01-01: a PR tests only the module it changed, and a red full run stops merges.

- Production code that stops compiling in another module is still caught, because the PR builds `./...`.
- A test file that stops compiling in another module is caught by the full run.
- **Shared code is the weak spot.** 100 of the last 176 backend commits touched `platform`, `testkit`, `events` or `errs` (measured). Many of those edits were to flow files and fakes, which can map to one module.
- **Decided:** for shared code, run that package's tests, build everything, and run one main flow per module. Expect 60 to 90 s (estimated).

## Which targets GitHub-hosted runners cannot reach

**The 1-minute p50 is within reach. The steady p95 and the setup target are the weak ones.**

| Target | On GitHub-hosted | Why |
|---|---|---|
| PR feedback under 1 min p50 | Yes, thin margin (estimated) | 54 s, for one-module PRs |
| PR feedback under 2 min p95 | Likely when quiet, not guaranteed | Queue p95 was 20 s when quiet and 240 s when busy (measured) |
| Queue under 5 s | p50 yes, p95 no | You cannot reserve a free runner |
| Setup under 15 s | Borderline: about 16 s with the queue, 13 s without (estimated) | Caches are copied in on every run |
| Lint and format under 1 s each | Format yes (0.45 s), lint no (2.4 to 4 s, measured, Mac) | Type-aware Go rules need compiled packages |
| Typecheck under 5 s | Only for outer packages | A domain change recompiles its importers |
| Tests under 30 s per shard | Yes for most modules, after the database change | See finding 1 |
| A PR that changes `go.sum` or the Go version | No | A cold build took 125 s (measured, Mac) |

### What would buy more margin

**Stay on GitHub-hosted for now. If p50 settles above 60 s after steps 1 to 9, try one job on a managed 8-CPU runner before anything else.**

- **Faster CPUs.** A benchmark by RunsOn, which sells a rival product, scores GitHub's 4-CPU runner at 2,401 on one thread, Blacksmith at 3,863 and Namespace at 4,548 ([RunsOn](https://runs-on.com/benchmarks/github-actions-runners/), vendor claim). I found no independent comparison. That could cut the 35 s of compile and tests to roughly 20 s (estimated).
- **Caches that stay attached.** Namespace mounts a cache volume in the runner instead of downloading it ([docs](https://namespace.so/docs/reference/github-actions/runner-configuration), vendor claim). That would remove most of the 9 s restore.
- **Price.** Namespace lists 8 CPUs at $0.008 per minute prepaid ([pricing](https://namespace.so/pricing), vendor claim), so about one cent per PR push. Blacksmith claims microVMs that boot in under 3 s ([docs](https://docs.blacksmith.sh/blacksmith-runners/overview), vendor claim). Depot uses a standby pool and gives no start time ([docs](https://depot.dev/docs/github-actions/overview)).
- **Not confirmed:** none of the vendor pages I read says how it treats pull requests from forks of a public repo. Ask before choosing one. `scripts/ci/check-runners.sh` also blocks non-GitHub labels today.
- **GitHub's own larger runners are a poor fit.** They need a Team or Enterprise plan, are billed even on public repos, and [may not be warm](https://docs.github.com/en/actions/reference/runners/larger-runners) on the first request. Baked [custom images](https://docs.github.com/en/actions/how-tos/manage-runners/larger-runners/use-custom-images) work only on those runners.
- **No self-hosted runner.** GitHub says they "should almost never be used for public repositories" ([secure use](https://docs.github.com/en/actions/reference/security/secure-use)), because a fork PR can take over the machine.

## Local loops

**One script, three sizes. Each hook runs the largest set that fits its limit.**

| Loop | Runs | Target | Evidence |
|---|---|---|---|
| Pre-commit | `.env` and simulator-ID checks, format staged files, comment check | under 3 s | Format 0.45 s (measured, Mac). Whole hook 0.33 to 0.39 s with the earlier patch (`ci-cut.md`). About 1 s in total (estimated) |
| Pre-push | Lint and vet the changed module, build all, `domain` and `app` tests without a database | under 10 s | Lint 2.4 to 4 s, vet 8.2 s, warm build 7.3 s (measured, Mac, load 30 to 60). Fits if run in parallel on a calm machine (estimated) |
| `just check` | The same `scripts/check.sh` as the required check | about the CI time | Estimated |

- **Move Go lint out of pre-commit.** One package took 4 s, which breaks the 3 s limit by itself.
- **Use built tools, not `go run`.** The hook compiles `nogo` and `monacoctl` on first use.
- **The result cache helps agents a lot.** Rerunning unchanged governance tests took 1.8 s instead of 176 s (measured, Mac). `just check` must not pass `-count=1`.
- **`just check` needs a local test Postgres.** Reuse the `postgres-test` container, never `monaco-postgres`.
- `ci-cut.md` recommends nothing required at push. This keeps that: pre-push is a fast default, and CI is the gate.
- Swift hook times were not measured.

## The 59 items

**39 apply, 10 apply in part and 10 do not apply.** Savings are for a backend PR unless noted. "M" is measured, "E" is estimated. "Path" means time on the critical path.

| # | Item | Applies | What it means here | Saving | Cost | Verdict |
|---|---|---|---|---|---|---|
| 1 | Push to last required check | Yes | `ci-ok` finish minus run creation | None by itself | Small script | Do first |
| 2 | Queue, setup, execution split | Yes | From the jobs API, as in this file | None by itself | Same script | Do first |
| 3 | p50 and p95 | Yes | Daily audit reports both | None by itself | Same script | Do |
| 4 | Perfetto view | Partly | One job has little to draw | None | One-off tool | Skip |
| 5 | Critical path first | Yes | Done above | Guides the rest | None | Done |
| 6 | Cost per merged PR | Partly | Free on a public repo, so track runner-minutes | 66 to about 1 runner-minute per run (M to E) | Same script | Track |
| 7 | Time budget per required check | Yes | A warning over 60 s, never a failure | Shows regressions | Small script | Do |
| 8 | Warm runners | Partly | GitHub keeps standard ones warm; you cannot reserve one | 0 s when quiet | Paid vendor | Later, if needed |
| 9 | Toolchain in the image | Partly | Use what `ubuntu-24.04` already has: Go 1.26.11, Postgres 16, Docker | 7.5 s (M) plus the Postgres pull | Follow image updates | Do |
| 10 | Bigger runner before more shards | Yes | Try 8 CPUs before a second job | About 15 s (E) | About 1 cent per run (vendor price) | Later, if needed |
| 11 | Workers match CPUs | Yes | Share 4 CPUs between `go test -p` and `-parallel` | Unknown | Tuning | Do, measure |
| 12 | Cancel superseded runs | Yes | `ci.yml` already does | Already in place | None | Carry over |
| 13 | Blobless or shallow clone | Yes | Depth 2 is enough for the diff | About 2 s (E) | None | Do |
| 14 | Start services during installs | Yes | Postgres starts during cache restore | 15 s p50, 46 s p90 (M) | None | Do |
| 15 | Disposable database per shard | Yes | Each job has its own Postgres already | Already in place | None | Carry over |
| 16 | Trunk saves caches, PRs restore | Yes | A push to `mvp` saves normal build, lint and module caches | Most of lint 168 s and `nogo` 120 s (M) | One job per push | Do |
| 17 | Cache hit rates | Yes | Lint reported hits while doing cold work, so log time too | Would have shown finding 3 | Same script | Do |
| 18 | Cache `node_modules` | No | No Node in backend CI | None | None | Not applicable |
| 19 | Key caches by lockfile, platform, version | Yes | `go.sum`, OS and Go version; the Go version is missing today | Avoids stale hits | None | Do |
| 20 | Remote build cache | Partly | The saved Go build cache does this job | Counted in 16 | None | No extra service |
| 21 | TypeScript build info | No | The Go build cache covers it | None | None | Not applicable |
| 22 | Restore time against rebuild time | Yes | 15.5 s to restore (M, CI), 125 s to rebuild (M, Mac) | Keep the cache, trim its size | Daily check | Do |
| 23 | Drop unneeded dependencies | Yes | D4 and MAR3 remove the EVM code; no vacuum or oasdiff unless the spec changed | A few seconds (E) | Comes with the cut | Do |
| 24 | `bun test` benchmark | No | `go test` is the only runner | None | None | Not applicable |
| 25 | `bun check` benchmark | No | The Go compiler is the typecheck | None | None | Not applicable |
| 26 | `bun lint` benchmark | No | golangci-lint already bundles the linters | None | None | Not applicable |
| 27 | `bun fmt` benchmark | No | Format takes 0.45 s (M) | None | None | Not applicable |
| 28 | No type-aware work for syntax rules | Yes | Run the comment check and format without loading types | Keeps pre-commit under 3 s | Small split | Do |
| 29 | Old and new tools side by side | Yes | Compare old and new test lists before dropping a leg | None | One comparison | Do once |
| 30 | Pin tool versions | Yes | Go, lint, atlas and sqlc are pinned; actions use moving tags | Security, not speed | Pin to commit SHAs | Do |
| 31 | Enable every reasonable lint rule | Yes | About 55 linters are on, plus custom ones (PLA3) | None | None | Keep |
| 32 | Balance shards by time | Partly | `.test-shards.tsv` does it; only the full run has shards | Full run only | None | Carry over |
| 33 | Update timings after full runs | Partly | By hand today; let the full run write them | Full run only | Small | Do with 32 |
| 34 | Same timings on every shard | Yes | The table is committed, so this holds | None | None | Keep |
| 35 | Split the slowest tests | Yes | Notify, social, treasury and ranking first | Keeps big modules near 30 s (E) | Test edits | Do |
| 36 | Run only affected tests | Yes | Changed module, not every importer | About 3,000 to 100 test-seconds (M) | Full run finds cross-module breaks | Do, rule decided |
| 37 | Full run on shared config changes | Partly | `go.mod`, lint config and `testkit` edits start the full run, not required | None | These PRs pass 60 s or rely on the full run | Do |
| 38 | Planted breaks test the selection | Yes | A test edits one file per module and checks what is picked | Protects 36 | One test | Do |
| 39 | Expensive fixtures once per process | Yes | Template database and NATS already work this way | Already in place | None | Keep |
| 40 | Reuse schema, reset rows | Yes | A pool of databases per process, cleared with `DELETE` | 360 to 16 ms per test (M, Mac) | Change `testkit.DB`; handle append-only tables and sequences | Do, biggest win |
| 41 | Profile the test environment | Yes | This is how finding 1 was found | Found 40 | None | Repeat on CI |
| 42 | No telemetry in tests | Yes | PR CI has no secrets and uses fakes | Already in place | None | Keep |
| 43 | No process per test file | Partly | Go uses one process per package | None | None | Nothing to do |
| 44 | Random test order | Yes | `-shuffle=on` is already used | None | None | Keep |
| 45 | Delete low-value tests | Yes | Governance has 491 tests in one package | Large but unmeasured | Judgement per test | Do during the port |
| 46 | Each new test names its bug | Yes | Already your testing rule | Slows growth | PR template line | Do |
| 47 | Fix flakes at the source | Yes | Reruns fixed only 0.7% of commits (`ci-cut.md`) | None | None | Keep |
| 48 | Lint, typecheck, build, tests in parallel | Yes | Parallel processes in one job | Counted in the budget | Script | Do |
| 49 | Merge short checks into one job | Yes | Replaces Plan, 9 legs, report, lint, Ready and `ci-ok` | 73 s of extra jobs plus waits (M) | New workflow | Do |
| 50 | Skip unrelated workflows | Yes | Job-level `if:`, so the required check never hangs | Already in place | None | Carry over |
| 51 | Build once and promote | No | Nothing deployed from PR CI; Render builds | None | None | Not for this goal |
| 52 | Dockerfile layer order | No | The PR check builds no image | None | None | Not for this goal |
| 53 | overlayfs metacopy | No | No image build | None | None | Not applicable |
| 54 | Full suite in a merge queue | Partly | Available to public organization repos, but every merge would wait for the full suite | None | Slower merges | Not now |
| 55 | Post-deploy checks and rollback | No | Useful, but separate from PR speed | None | None | Separate work |
| 56 | Staged format and lint | Yes | Keep the shell hook; lefthook adds nothing | Pre-commit under 3 s | Small edit | Do |
| 57 | Typecheck and tests before push | Yes | Pre-push set above | Saves failed CI rounds | Small script | Do |
| 58 | One local command for CI | Yes | `just check` and CI call one script | Saves failed CI rounds | Part of the new job | Do |
| 59 | Daily CI audit | Yes | See below | Stops regressions | Scheduled job | Do |

## Guards against getting slow again

**Slowness raises an alert and never fails a PR.** Logan decided this on 2027-01-01, because a red timing check would send agents into fix loops over a slow machine. It replaces the "fails a timing check" part of CI1.

### Alerts, not failures

- **PR over 60 s:** the job stays green and prints a warning in its summary, naming the slowest step. Queue time is not counted.
- **Step budgets, shown in the same summary:** setup 15 s, compile, vet and lint 20 s, tests 25 s, any single test 2 s.
- **Agents ignore the warning on their own PR.** The daily audit handles speed, from many runs and not one.
- **Hang limit only.** Set `timeout-minutes: 10` on the required job. It stops a stuck job and is not a speed budget.
- **Too many databases or packages:** also a warning, when tests create more databases than the pool allows, or a one-module change selects other modules.
- **Local scripts** warn when pre-commit passes 3 s or pre-push passes 10 s.

### Daily audit

- One scheduled script reports p50 and p95 from push to required check, the queue, setup and execution split, cache hits with the time of the step they serve, runner-minutes, and the 10 slowest tests.
- It updates **one** issue and alerts Logan there when p50 passes 60 s, p95 passes 120 s, or either is 20% worse than the 7-day average. The audit job itself stays green.
- One agent opens one PR for a regression that lasts more than a day. It never merges.
- Do not build it on `gardener.yml`, which failed every recent run.
- Give it only the built-in token with `issues: write`. No personal token.

## The full run has to be trusted, or the fast check is unsafe

**The PR check skips race, E2E, crash points and other modules, so a red full run stops new merges until it is fixed or reverted.**

- It was red in 51% of finished runs during the busy stretch (`ci-cut.md`). At that rate nobody will act on it.
- It runs the full suite with the race detector, E2E, every crash point, lint and `nogo` over `./...`, coverage for money code, and the vulnerability scan.
- **It starts on each push to `mvp`, in place of an hourly schedule (Logan, 2027-01-01).** One run at a time, and a newer push replaces a waiting one. This also avoids a schedule, which GitHub runs only from the default branch, `staging`.
- Money changes should not wait for the full run. For treasury, funding, trading and ledger PRs, also start race and crash tests as a check that is not required.

## Order of changes

1. **Secure the repo.** Pin actions, no secrets in PR jobs, branch rules. Depends on nothing. Every later step trusts the workflows.
2. **Protect `mvp` with branch rules.** Done (Logan, 2027-01-01): no deletion, no force push, PR required. The required check is added at step 11, once the PR job runs green.
3. **One-module rule and shared-code rule.** Decided (Logan, 2027-01-01). Step 7 builds them.
4. **Land the timing script.** It gives before and after numbers for everything below. Depends on 1.
5. **Start `mvp` with one baseline migration for the 24 tables.** Depends on D7 and DB1.
6. **Change `testkit.DB` to a pool of reused databases.** Depends on 5. Check that append-only ledger tables can be cleared, and keep a real clone for tests that need one.
7. **Replace the package selector with the module rule, and add the planted-break test.** Depends on nothing.
8. **Write `scripts/check.sh` and `just check`.** Depends on 6 and 7.
9. **Add the single PR job and the cache job together.** Pin `ubuntu-24.04`, Go and every action. Pushes to `mvp` save caches and PRs only restore them. Depends on 2 and 8.
10. **Add the full run on each push to `mvp`.** Depends on 9. It must be green before step 11.
11. **Make the single job the only required check on `mvp`.** Depends on 9 and 10.
12. **Turn on the timing warnings and the daily audit.** Depends on 4 and 11.
13. **Split the hooks into pre-commit and pre-push.** Depends on 8.
14. **Split or shrink tests in modules that stay over 25 s.** Depends on real numbers from 11.
15. **Try one managed 8-CPU runner, only if p50 is still over 60 s.** Depends on 14, and on the vendor's answer about fork PRs.

## Measure every CI change with `scripts/ci/timing.py`

**Run it on the same window before and after a change, and put both outputs in the PR.** It prints push to `ci-ok` at p50 and p95, runner-minutes, and queue, setup and execution per job. Add `--json` for a machine-readable version.

```sh
python3 scripts/ci/timing.py --workflow ci.yml --since 2026-10-28 --until 2026-11-06 --filter-job "Backend tests"
```

- `--filter-job` keeps only runs where a job with that name ran. `--branch` and `--required-job` narrow it further.
- Responses are cached in `.cache/ci-timing/`, so running a past window again costs no API calls. The first pull of the window above cost 1,253 calls.
- It stops when fewer than 500 calls are left in the shared 5,000-an-hour quota.
- Its numbers for that window are 65 runs, 584 s p50 and 1,057 s p95. The 67 / 562 / 1,027 above were counted differently, and only 65 of those runs are still in the API. Setup here means the runner's own setup, about 1 s. The setup column above also counts checkout and the test environment.

## Not checked

- The new job has never run on a GitHub runner. Step 9 is the first real proof.
- How long a database clone takes on CI's in-memory Postgres.
- Whether every test can share a reused database. Tests that depend on sequences, triggers or exact row counts may not.
- Swift hooks and mobile PRs. CI1 covers backend-only PRs.
- The `mvp` tree did not exist when I measured, so all numbers come from the old, larger code.
- Local timings were taken on a busy machine. Most were run once.

## Sources

- GitHub: [job limits](https://docs.github.com/en/actions/reference/limits), [runner sizes](https://docs.github.com/en/actions/reference/runners/github-hosted-runners), [larger runners](https://docs.github.com/en/actions/concepts/runners/larger-runners), [cache rules](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching), [merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue), [secure use](https://docs.github.com/en/actions/reference/security/secure-use)
- Software on the runner image: [Ubuntu 24.04 list](https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2404-Readme.md)
- Go: [race detector cost](https://go.dev/doc/articles/race_detector) (2 to 20 times slower for typical programs), [test cache misses after checkout](https://github.com/golang/go/issues/58571), still open
- Vendors, read as claims: [RunsOn](https://runs-on.com/benchmarks/github-actions-runners/), [Namespace](https://namespace.so/pricing), [Blacksmith](https://docs.blacksmith.sh/blacksmith-runners/overview), [Depot](https://depot.dev/docs/github-actions/overview)

