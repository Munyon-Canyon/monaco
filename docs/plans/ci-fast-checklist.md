# 59 CI/CD optimizations (pasted by Logan, 2027-01-01)

## Measurement and observability
1. Track time from git push to the last required check passing (how long the agent actually waits).
2. Break every job into queue time, setup time and execution time.
3. Track p50 and p95 pipeline duration.
4. Visualize the whole GitHub Actions workflow in Perfetto (generate a .pftrace from a run URL).
5. Identify the critical path of every workflow before optimizing individual jobs.
6. Track compute cost per merged PR.
7. Set explicit time budgets for every required check.

## Runners and infrastructure
8. Keep runners warm to eliminate cold starts.
9. Bake the toolchain into the runner image.
10. Benchmark larger runners before adding more test shards.
11. Match test workers to available CPU cores.
12. Cancel in-progress runs when a newer commit lands on the same PR.
13. Use blobless clones where full history is unnecessary.
14. Start databases and background services while dependencies install.
15. Give every test shard its own disposable database.

## Caching and dependencies
16. Populate shared caches on pushes to main and restore them on PRs.
17. Track cache hit rates across workflows.
18. Benchmark caching node_modules directly vs reinstalling from a warm package cache.
19. Key dependency caches by lockfile, platform and runtime version.
20. Use remote build caching for unchanged packages in monorepos.
21. Cache TypeScript incremental build info.
22. Measure cache restore time against regenerate time (some caches make CI slower).
23. Remove unnecessary dependencies from the CI environment.

## Tooling and static analysis
24. Benchmark bun test vs vitest and jest.
25. Benchmark bun check vs tsc.
26. Benchmark bun lint vs oxlint and eslint.
27. Benchmark bun fmt vs oxfmt and prettier.
28. Avoid type-aware parsing for lint rules that only need syntax.
29. Run old and new tools side by side before switching (list everything the new tool misses).
30. Pin exact versions of experimental tooling.
31. Enable every lint rule you can reasonably enforce.

## Testing
32. Balance test shards by historical execution time, not file count.
33. Update test timings automatically after every full run on main.
34. Make every shard use the same snapshot of test timings.
35. Split the slowest test files before buying more machines.
36. Run only tests affected by a PR using the dependency graph.
37. Rerun the whole suite when shared config, lockfiles, generated clients or test infra change.
38. Deliberately introduce breaking changes to verify test selection works.
39. Build expensive fixtures once per process where isolation allows.
40. Reuse database schemas and reset mutable state between tests.
41. Profile the test environment itself.
42. Disable telemetry exporters and external integrations during tests.
43. Isolate modules instead of spawning a process per test file where possible.
44. Randomize test order to expose hidden dependencies.
45. Delete low-value tests that only detect implementation changes.
46. Require agents to explain the regression each new test would catch.
47. Fix flaky tests at the source (no blanket retries, sleeps or bigger timeouts).

## Pipeline architecture and deployment
48. Run lint, typecheck, build and tests in parallel.
49. Combine short checks into one job and parallelize internally (a 10 s job still bills a minute).
50. Skip unrelated workflows when changes are isolated to one package or service.
51. Build deployment artifacts once and promote them across environments.
52. Order Dockerfile layers by change frequency.
53. Benchmark overlayfs metacopy for Docker builds with expensive chown/chmod.
54. Run the full suite against the merged result in a merge queue before anything reaches main.
55. Automate post-deploy health checks and rollback on defined failure conditions.

## Local feedback loops
56. Format and lint staged files with lefthook or hk.
57. Run fast type checks and affected tests before pushing.
58. Give agents one local command that reproduces the required CI checks.
59. Have an agent audit CI performance daily and open a PR on a regression.

## Approach
- Give the agent the last 150 CI runs; find where time and money go; fix the biggest bottleneck first; before/after numbers from real runs for every change; enforce budgets so it does not come back.

## Target budgets
- pre-commit under 3 s
- pre-push under 10 s
- runner queue under 5 s
- environment setup under 15 s
- lint and formatting under 1 s each
- typecheck under 5 s
- tests under 30 s per shard
- PR feedback under 1 min p50, 2 min p95
