import io
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))

from timing import GitHub, QuotaLow, measure_run, percentile, split_job, summarize  # noqa: E402

RUN = {"id": 1, "created_at": "2026-11-06T15:48:41Z"}


def job(name, created, started, first_step, completed, conclusion="success"):
    return {
        "name": name,
        "conclusion": conclusion,
        "created_at": created,
        "started_at": started,
        "completed_at": completed,
        "steps": [{"started_at": first_step}, {"started_at": completed}],
    }


SKIPPED_BACKEND = {
    "name": "ci / Backend tests (${{ matrix.name }})",
    "conclusion": "skipped",
    "created_at": "2026-11-06T15:49:00Z",
    "started_at": "2026-11-06T15:49:00Z",
    "completed_at": "2026-11-06T15:49:00Z",
    "steps": [],
}
PLAN = job("ci / Plan", "2026-11-06T15:48:42Z", "2026-11-06T15:48:44Z", "2026-11-06T15:48:45Z", "2026-11-06T15:48:59Z")
BACKEND = job("ci / Backend tests (api)", "2026-11-06T15:49:00Z", "2026-11-06T15:50:00Z",
              "2026-11-06T15:50:10Z", "2026-11-06T15:55:10Z")
CI_OK = job("ci / ci-ok", "2026-11-06T15:55:11Z", "2026-11-06T15:55:13Z", "2026-11-06T15:55:14Z", "2026-11-06T15:55:21Z")


class PercentileTest(unittest.TestCase):
    def test_interpolates_between_ranks(self):
        self.assertEqual(percentile([4, 1, 3, 2], 50), 2.5)
        self.assertAlmostEqual(percentile(list(range(1, 21)), 95), 19.05)

    def test_edges(self):
        self.assertIsNone(percentile([], 50))
        self.assertEqual(percentile([7], 95), 7)
        self.assertEqual(percentile([1, 9], 100), 9)


class SplitTest(unittest.TestCase):
    def test_queue_setup_execution(self):
        self.assertEqual(split_job(BACKEND), {"queue": 60, "setup": 10, "execution": 300})

    def test_push_to_required_job_and_runner_minutes(self):
        run = measure_run(RUN, [PLAN, SKIPPED_BACKEND, BACKEND, CI_OK], "ci-ok", "Backend tests")
        self.assertEqual(run["push_to_check"], 400)
        self.assertEqual(run["runner_minutes"], (15 + 310 + 8) / 60)
        self.assertNotIn(SKIPPED_BACKEND["name"], run["jobs"])

    def test_filter_drops_runs_where_the_job_was_skipped(self):
        self.assertIsNone(measure_run(RUN, [PLAN, SKIPPED_BACKEND, CI_OK], "ci-ok", "Backend tests"))
        self.assertIsNotNone(measure_run(RUN, [PLAN, SKIPPED_BACKEND, CI_OK], "ci-ok", None))

    def test_cancelled_required_job_does_not_count(self):
        cancelled = dict(CI_OK, conclusion="cancelled")
        self.assertIsNone(measure_run(RUN, [PLAN, BACKEND, cancelled], "ci-ok", None))

    def test_summary_groups_by_job(self):
        summary = summarize([measure_run(RUN, [PLAN, BACKEND, CI_OK], "ci-ok", None)])
        self.assertEqual(summary["push_to_check"], {"n": 1, "p50": 400, "p95": 400})
        self.assertEqual(summary["jobs"]["ci / Backend tests (api)"]["queue"]["p50"], 60)


class FakeResponse(io.BytesIO):
    def __init__(self, remaining):
        super().__init__(b'{"jobs": []}')
        self.headers = {"X-RateLimit-Remaining": str(remaining), "X-RateLimit-Reset": "0", "Link": ""}


class GitHubTest(unittest.TestCase):
    def test_second_read_comes_from_cache(self):
        with tempfile.TemporaryDirectory() as tmp, \
                mock.patch("urllib.request.urlopen", return_value=FakeResponse(4000)) as urlopen:
            gh = GitHub("t", Path(tmp))
            gh.get("/repos/o/r/actions/runs/1/attempts/1/jobs")
            gh.get("/repos/o/r/actions/runs/1/attempts/1/jobs")
            self.assertEqual((urlopen.call_count, gh.calls), (1, 1))

    def test_stops_below_500_remaining(self):
        with tempfile.TemporaryDirectory() as tmp, \
                mock.patch("urllib.request.urlopen", return_value=FakeResponse(499)):
            with self.assertRaises(QuotaLow):
                GitHub("t", Path(tmp)).get("/x")


if __name__ == "__main__":
    unittest.main()
