#!/usr/bin/env python3
"""Report CI timing for a GitHub Actions workflow over a date range.

Push-to-check is the required job's completed_at minus the run's created_at.
Per job: queue is started_at minus created_at, setup is the first step's start
minus started_at, execution is completed_at minus the first step's start.
Runner-minutes add completed_at minus started_at over every job that ran.

Percentiles interpolate linearly between the closest ranks (numpy's default).

Usage:
  python3 scripts/ci/timing.py --workflow ci.yml --since 2026-10-28 --until 2026-11-06 \\
      --filter-job "Backend tests"
  python3 scripts/ci/timing.py --workflow ci.yml --since 2026-12-01 --until 2026-12-07 --json

Job names match on equality or on their last " / " segment, so "ci-ok" matches
"ci / ci-ok". --filter-job matches a substring and keeps a run only when a job
with that name ran (not skipped). Runs whose required job did not finish with
success or failure are left out. A rerun counts once, with its latest attempt's
jobs timed from the first attempt's created_at, so reruns read long. The token
comes from `gh auth token`.

Every response for a finished run or a past day is cached under .cache/ci-timing/
(git-ignored), so a repeat costs only the API calls for new data. The script stops
when the shared quota drops below 500 calls left, and prints the calls it used.
A full 10-day pull of a busy workflow costs about one call per run.
"""

import argparse
import datetime as dt
import hashlib
import json
import subprocess
import sys
import threading
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

API = "https://api.github.com"
COUNTED = {"success", "failure"}
CACHE_DIR = Path(__file__).resolve().parents[2] / ".cache" / "ci-timing"
MIN_REMAINING = 500


def parse_time(value):
    return dt.datetime.fromisoformat(value.replace("Z", "+00:00")) if value else None


def seconds(start, end):
    return (parse_time(end) - parse_time(start)).total_seconds()


def percentile(values, p):
    if not values:
        return None
    ordered = sorted(values)
    rank = (len(ordered) - 1) * p / 100
    low = int(rank)
    high = min(low + 1, len(ordered) - 1)
    return ordered[low] + (ordered[high] - ordered[low]) * (rank - low)


def name_matches(job_name, wanted):
    return job_name == wanted or job_name.rsplit(" / ", 1)[-1] == wanted


def job_ran(job):
    return job.get("conclusion") != "skipped" and bool(job.get("steps")) and job.get("started_at")


def split_job(job):
    """Queue, setup and execution seconds for a job that ran."""
    first_step = min(s["started_at"] for s in job["steps"] if s.get("started_at"))
    return {
        "queue": seconds(job["created_at"], job["started_at"]),
        "setup": seconds(job["started_at"], first_step),
        "execution": seconds(first_step, job["completed_at"]),
    }


def measure_run(run, jobs, required_job, filter_job):
    """One run's timings, or None when the run does not count."""
    if filter_job and not any(filter_job in j["name"] and job_ran(j) for j in jobs):
        return None
    required = [j for j in jobs if name_matches(j["name"], required_job)]
    if not required or required[0].get("conclusion") not in COUNTED or not required[0].get("completed_at"):
        return None
    ran = [j for j in jobs if job_ran(j) and j.get("completed_at")]
    return {
        "id": run["id"],
        "push_to_check": seconds(run["created_at"], required[0]["completed_at"]),
        "runner_minutes": sum(seconds(j["started_at"], j["completed_at"]) for j in ran) / 60,
        "jobs": {j["name"]: split_job(j) for j in ran},
    }


def summarize(measured):
    def stats(values):
        return {"n": len(values), "p50": percentile(values, 50), "p95": percentile(values, 95)}

    by_job = {}
    for run in measured:
        for name, parts in run["jobs"].items():
            for part, value in parts.items():
                by_job.setdefault(name, {}).setdefault(part, []).append(value)
    return {
        "runs": len(measured),
        "push_to_check": stats([r["push_to_check"] for r in measured]),
        "runner_minutes": {**stats([r["runner_minutes"] for r in measured]),
                           "total": sum(r["runner_minutes"] for r in measured)},
        "jobs": {name: {part: stats(vals) for part, vals in parts.items()} for name, parts in sorted(by_job.items())},
    }


class QuotaLow(Exception):
    pass


class GitHub:
    """GET with an on-disk cache keyed by URL; stops before the shared quota runs low."""

    def __init__(self, token, cache_dir=CACHE_DIR):
        self.token = token
        self.cache_dir = cache_dir
        self.calls = 0
        self.lock = threading.Lock()
        cache_dir.mkdir(parents=True, exist_ok=True)
        (cache_dir / ".gitignore").write_text("*\n")

    def get(self, path, cache=True):
        url = path if path.startswith("http") else API + path
        cached = self.cache_dir / (hashlib.sha256(url.encode()).hexdigest() + ".json")
        if cache and cached.exists():
            entry = json.loads(cached.read_text())
            return entry["body"], entry["link"]
        req = urllib.request.Request(url, headers={
            "Authorization": f"Bearer {self.token}",
            "Accept": "application/vnd.github+json",
            "X-GitHub-Api-Version": "2022-11-28",
            "User-Agent": "ci-timing",
        })
        with self.lock:
            self.calls += 1
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                self.check_quota(resp.headers)
                body, link = json.load(resp), resp.headers.get("Link", "")
        except urllib.error.HTTPError as err:
            if err.code in (403, 429):
                raise QuotaLow(f"GitHub refused the request ({err.code}); quota resets at {reset_time(err.headers)}")
            raise
        if cache:
            cached.write_text(json.dumps({"url": url, "body": body, "link": link}))
        return body, link

    @staticmethod
    def check_quota(headers):
        remaining = headers.get("X-RateLimit-Remaining")
        if remaining is not None and int(remaining) < MIN_REMAINING:
            raise QuotaLow(f"only {remaining} API calls left in the shared quota (stop below {MIN_REMAINING}); "
                           f"resets at {reset_time(headers)}. Rerun then: cached responses cost nothing.")

    def pages(self, path, key, cache=True):
        url = path
        while url:
            body, link = self.get(url, cache)
            yield from body[key]
            url = next((part.split(";")[0].strip(" <>") for part in link.split(",") if 'rel="next"' in part), None)


def reset_time(headers):
    reset = headers.get("X-RateLimit-Reset")
    return dt.datetime.fromtimestamp(int(reset)).strftime("%H:%M local") if reset else "unknown"


def fetch_runs(gh, repo, workflow, since, until, branch):
    # The runs list returns at most 1,000 results per query, so ask one day at a time.
    day = since
    while day <= until:
        query = f"created={day}T00:00:00Z..{day}T23:59:59Z&status=completed&per_page=100"
        if branch:
            query += f"&branch={branch}"
        past = day < dt.datetime.now(dt.timezone.utc).date()
        yield from gh.pages(f"/repos/{repo}/actions/workflows/{workflow}/runs?{query}", "workflow_runs", cache=past)
        day += dt.timedelta(days=1)


def fmt(value):
    return "-" if value is None else f"{value:,.0f}"


def print_table(summary, args):
    print(f"{args.repo} {args.workflow} {args.since}..{args.until}"
          f"{' branch=' + args.branch if args.branch else ''}"
          f"{' filter=' + repr(args.filter_job) if args.filter_job else ''} required={args.required_job}")
    p = summary["push_to_check"]
    rm = summary["runner_minutes"]
    print(f"\nruns counted: {summary['runs']}")
    print(f"push to {args.required_job}: p50 {fmt(p['p50'])} s, p95 {fmt(p['p95'])} s")
    print(f"runner-minutes per run: p50 {fmt(rm['p50'])}, p95 {fmt(rm['p95'])}, total {fmt(rm['total'])}\n")
    width = max([len(n) for n in summary["jobs"]] + [3])
    print(f"{'job':<{width}}  {'n':>4}  {'queue p50':>9} {'p95':>6}  {'setup p50':>9} {'p95':>6}  {'exec p50':>8} {'p95':>6}")
    for name, parts in summary["jobs"].items():
        q, s, e = parts["queue"], parts["setup"], parts["execution"]
        print(f"{name:<{width}}  {q['n']:>4}  {fmt(q['p50']):>9} {fmt(q['p95']):>6}  "
              f"{fmt(s['p50']):>9} {fmt(s['p95']):>6}  {fmt(e['p50']):>8} {fmt(e['p95']):>6}")
    print("\nall durations in seconds")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--repo", default="Munyon-Canyon/monaco")
    parser.add_argument("--workflow", required=True, help="workflow file name, e.g. ci.yml")
    parser.add_argument("--since", required=True, type=dt.date.fromisoformat, help="first day, YYYY-MM-DD (UTC)")
    parser.add_argument("--until", required=True, type=dt.date.fromisoformat, help="last day, inclusive")
    parser.add_argument("--branch")
    parser.add_argument("--required-job", default="ci-ok", help="job whose finish counts (default ci-ok)")
    parser.add_argument("--filter-job", help="count only runs where a job whose name contains this ran")
    parser.add_argument("--json", action="store_true", help="print the summary and per-run rows as JSON")
    args = parser.parse_args(argv)

    token = subprocess.run(["gh", "auth", "token"], capture_output=True, text=True, check=True).stdout.strip()
    gh = GitHub(token)
    try:
        runs = list(fetch_runs(gh, args.repo, args.workflow, args.since, args.until, args.branch))
        # A skipped run ran no jobs; a cancelled one can still hold a finished required job.
        candidates = [r for r in runs if r.get("conclusion") in COUNTED | {"cancelled"}]
        print(f"fetched {len(runs)} completed runs, reading jobs for {len(candidates)}", file=sys.stderr)

        def measure(run):
            # The attempt URL pins the jobs list, so a later rerun never serves a stale cache entry.
            path = f"/repos/{args.repo}/actions/runs/{run['id']}/attempts/{run['run_attempt']}/jobs?per_page=100"
            return measure_run(run, list(gh.pages(path, "jobs")), args.required_job, args.filter_job)

        with ThreadPoolExecutor(max_workers=8) as pool:
            measured = [m for m in pool.map(measure, candidates) if m]
    except QuotaLow as err:
        sys.exit(f"stopped after {gh.calls} API calls: {err}")
    print(f"{gh.calls} API calls (the rest came from {CACHE_DIR})", file=sys.stderr)
    summary = summarize(measured)
    if args.json:
        json.dump({"summary": summary, "runs": measured}, sys.stdout, indent=2)
        print()
    else:
        print_table(summary, args)


if __name__ == "__main__":
    main()
