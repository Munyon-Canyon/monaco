#!/usr/bin/env python3
"""Check, run and measure the app journeys in docs/journeys.

  journey.py check                          docs and their XCUITest files agree
  journey.py list                           every journey, its version and scenarios
  journey.py run <journey> [options]           run a journey's XCUITest and record the result
  journey.py run <journey> <journey>... [opts]  those journeys in requires order, one build, one backend
  journey.py run --all [options]               every journey in requires order, one build, one backend
  journey.py mutants <journey> [options]       run a journey against its seeded bugs
  journey.py report                         speed and correctness per journey
  journey.py report --evidence <journey>...  the journey-evidence block for the PR body
  journey.py affected --base <ref> [--json]  the journeys a diff touches
  journey.py gate --base <sha> --head <sha> --body-file <path>   CI: changed journeys need evidence

The rules the checks enforce are in docs/journeys/README.md. Results go to
.logs/qa/journeys/results.tsv, one row per scenario and one `*` row per run.
"""

import argparse
import contextlib
import datetime
import fcntl
import hashlib
import heapq
import json
import os
import random
import re
import shutil
import signal
import socket
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DOCS = ROOT / "docs" / "journeys"
QA = ROOT / "apps" / "mobile" / "qa" / "journeys"
PHOTO_FIXTURE = "photo.jpg"
OUT = ROOT / ".logs" / "qa" / "journeys"
DERIVED = OUT / "derived"
RESULTS = OUT / "results.tsv"
BUNDLE_ID = "xyz.monacolabs.app"
DRIVER = "xcuitest"
SIM_SLOT_HOLD = 86400

COLUMNS = [
    "time", "journey", "version", "scenario", "driver", "build", "run", "result", "expected",
    "truth", "wall_s", "steps_ms", "failed_step", "log",
]
# Appended after the columns older rows have, so those rows still parse.
PHASE_COLUMNS = [
    "build_s", "build_queue_s", "boot_s", "boot_queue_s", "backend_s", "setup_s", "switch_s", "truth_s", "uninstall_s",
]
COLUMNS += PHASE_COLUMNS

# Seconds spent per phase since the last run_once took them, and what earlier run_once calls took.
PHASES = {}
TAKEN = []


def add_phase(name, seconds):
    PHASES[name] = PHASES.get(name, 0.0) + max(seconds, 0.0)


@contextlib.contextmanager
def phase(name):
    started = time.time()
    try:
        yield
    finally:
        add_phase(name, time.time() - started)


def take_phases():
    """The phases measured since the last call, as the strings a results.tsv row holds."""
    taken = dict(PHASES)
    PHASES.clear()
    TAKEN.append(taken)
    return {name: "%.1f" % seconds for name, seconds in taken.items()}


def phase_line(values):
    """One line naming the phases that were measured; None when none were."""
    parts = ["%s %.1f s" % (name[:-2].replace("_", " "), values[name]) for name in PHASE_COLUMNS if name in values]
    return "phases: " + ", ".join(parts) if parts else None


def print_phase_summary():
    totals = {}
    for taken in TAKEN + [PHASES]:
        for name, seconds in taken.items():
            totals[name] = totals.get(name, 0.0) + seconds
    line = phase_line(totals)
    if line:
        print(line)


def read_lock_waited(path):
    """Whole seconds xcode-lock.sh appended to the MONACO_LOCK_WAITED file."""
    try:
        return sum(int(word) for word in Path(path).read_text().split())
    except (OSError, ValueError):
        return 0


class JourneyError(Exception):
    """A problem the person running the script can fix. Printed without a traceback."""


# ---------------------------------------------------------------- journey docs


def parse_front_matter(text):
    """The subset of YAML a journey doc uses: scalars, inline lists, one level of nesting."""
    lines = text.splitlines()
    if not lines or lines[0].strip() != "---":
        raise JourneyError("no front matter: the first line must be ---")
    try:
        end = lines[1:].index("---") + 1
    except ValueError:
        raise JourneyError("front matter is not closed with ---")
    meta, parent = {}, None
    for raw in lines[1:end]:
        line = re.sub(r"\s+#.*$", "", raw).rstrip()
        if not line.strip():
            continue
        if ":" not in line:
            raise JourneyError("front matter line has no key: %r" % raw)
        key, _, value = line.strip().partition(":")
        value = _scalar(value.strip())
        if line[0] in " \t":
            if parent is None:
                raise JourneyError("indented front matter line under no key: %r" % raw)
            meta[parent][key] = value
        elif value == "":
            meta[key], parent = {}, key
        else:
            meta[key], parent = value, None
    return meta, "\n".join(lines[end + 1:])


def _scalar(value):
    if value.startswith("[") and value.endswith("]"):
        return [_scalar(part.strip()) for part in value[1:-1].split(",") if part.strip()]
    if re.fullmatch(r"\d+", value):
        return int(value)
    return value.strip("\"'")


class Journey:
    def __init__(self, path, text=None):
        self.path = path
        self.text = path.read_text() if text is None else text
        meta, body = parse_front_matter(self.text)
        self.meta = meta
        self.id = meta.get("id", "")
        self.version = meta.get("version")
        self.requires = _as_list(meta.get("requires", []))
        self.actors = _as_list(meta.get("actors", []))
        self.flows = ["%02d" % flow if isinstance(flow, int) else flow for flow in _as_list(meta.get("flows", []))]
        self.xcuitest = _as_list(meta.get("xcuitest", []))
        funds = meta.get("funds", {})
        self.funds = funds if isinstance(funds, dict) else {}
        preconditions = meta.get("preconditions", {})
        self.preconditions = preconditions if isinstance(preconditions, dict) else {}
        self.simslim = meta.get("simslim", "")
        self.rpc = meta.get("rpc", "")
        self.timeout = meta.get("timeout")
        self.scenarios = re.findall(r"^### (S\d+) ", body, re.M)
        self.steps = re.findall(r"^\| (S\d+\.\d+) \|", body, re.M)
        self.known = parse_known(body, self.steps)

    def balance_needs(self):
        """{actor: whole USDC} the journey needs in cash: `funds`, raised by any `balance.<actor>` precondition."""
        needs = dict(self.funds)
        for key, amount in self.preconditions.items():
            if key.startswith("balance."):
                actor = key.partition(".")[2]
                needs[actor] = max(needs.get(actor, 0), amount) if isinstance(amount, int) else amount
        return needs

    def driver_files(self):
        return [ROOT / p for p in self.xcuitest]

    def mutants(self):
        folder = QA / (self.id + ".mutants")
        return sorted(folder.glob("*.patch")) if folder.is_dir() else []

    def truth_script(self):
        script = QA / (self.id + ".truth.sh")
        return script if script.exists() else None

    def setup_script(self):
        script = QA / (self.id + ".setup.sh")
        return script if script.exists() else None


KNOWN_SECTION = re.compile(r"^## Known failures on staging\n(.*?)(?=^## |\Z)", re.M | re.S)


def parse_known(body, steps):
    """{step id: (ticket, ...)} from the doc's "Known failures on staging" bullets or table.

    A bullet names its steps before the first colon and its tickets after "Blocked by". A table row
    names its steps in the first cell and its tickets in the last. "S1.2 to S1.5" is every step
    of the doc from S1.2 through S1.5.
    """
    section = KNOWN_SECTION.search(body)
    known = {}
    for line in (section.group(1) if section else "").splitlines():
        if line.startswith("|"):
            cells = line.strip().strip("|").split("|")
            where, tickets = cells[0], re.findall(r"#\d+", cells[-1])
        elif line.startswith("- "):
            where = line[2:].partition(":")[0]
            blocked = re.search(r"[Bb]locked by (.*)", line)
            tickets = re.findall(r"#\d+", blocked.group(1) if blocked else line)
        else:
            continue
        for first, last in re.findall(r"(S\d+\.\d+)(?: to (S\d+\.\d+))?", where):
            ids = steps[steps.index(first):steps.index(last) + 1] if last in steps and first in steps else [first]
            for step in ids:
                known[step] = tuple(dict.fromkeys(known.get(step, ()) + tuple(tickets)))
    return known


def classify_known(rows, known):
    """A scenario that failed at a known step becomes KNOWN; one that passed with a known step, FIXED.

    Returns {scenario: "FAIL"} for both, the doc's expectation. Any other failure stays FAIL.
    """
    expected = {}
    for row in rows:
        if row["result"] == "FAIL" and row["failed_step"] in known:
            row["result"] = "KNOWN"
        elif row["result"] == "PASS" and any(step.split(".")[0] == row["scenario"] for step in known):
            row["result"] = "FIXED"
        else:
            continue
        expected[row["scenario"]] = "FAIL"
    return expected


def _as_list(value):
    if value in ("", None):
        return []
    return value if isinstance(value, list) else [value]


def load_journeys():
    journeys = {}
    for path in sorted(DOCS.rglob("*.md")):
        if path.name == "README.md":
            continue
        journey = Journey(path)
        key = journey.id or str(path)
        journeys[key if key not in journeys else str(path)] = journey
    return journeys


def load_accounts(environ=None):
    """accounts.tsv, with MONACO_QA_<actor>_* from the environment taking over a row's value."""
    environ = os.environ if environ is None else environ
    accounts = {}
    header = None
    for line in (QA / "accounts.tsv").read_text().splitlines():
        if not line.strip() or line.startswith("#"):
            continue
        cells = line.split("\t")
        if header is None:
            header = cells
            continue
        row = dict(zip(header, cells))
        accounts[row["actor"]] = row
    for actor, row in accounts.items():
        for field in ("phone", "email", "code", "name"):
            row[field] = environ.get("MONACO_QA_%s_%s" % (actor, field.upper()), row[field])
    return accounts


def setup_failed(rows):
    """The run ended before its first scenario began, so no journey step ran and nothing was tested."""
    first = next((row for row in rows if row["scenario"] != "*"), None)
    return bool(first) and (first["result"] == "ERROR" or (
        first["result"] == "FAIL" and str(first.get("failed_step", "")).startswith("before ")))


def mutant_caught(rows):
    """A seeded bug is caught when every scenario it must fail failed or never ran after a failure,
    and at least one of them failed. A run that never reached its first step caught nothing."""
    if setup_failed(rows):
        return False
    expected = [row for row in rows if row["scenario"] != "*" and row.get("expected") == "FAIL"]
    return (bool(expected) and all(row["result"] in ("FAIL", "SKIP") for row in expected)
            and any(row["result"] == "FAIL" for row in expected))


def mutant_expectation(patch):
    """The scenarios a seeded bug must fail, from its `expect-fail:` line."""
    match = re.search(r"^expect-fail:\s*(.+)$", patch.read_text(), re.M)
    return re.findall(r"S\d+", match.group(1)) if match else []


# ---------------------------------------------------------------- check


def check_journeys(journeys, accounts, git_apply_check=None, base_text=None):
    """Every way a doc and its XCUITest can disagree. Returns a list of 'path: message'."""
    problems = []

    def bad(path, message):
        problems.append("%s: %s" % (os.path.relpath(str(path), str(ROOT)), message))

    by_id = {}
    for journey in journeys.values():
        if journey.id in by_id:
            bad(journey.path, "duplicate id %s in %s and %s" % (
                journey.id, os.path.relpath(str(by_id[journey.id].path), str(ROOT)),
                os.path.relpath(str(journey.path), str(ROOT))))
        else:
            by_id[journey.id] = journey

    for journey in journeys.values():
        expected_id = str(journey.path.relative_to(DOCS).with_suffix(""))
        if journey.id != expected_id:
            bad(journey.path, "id is %r, the path says %r" % (journey.id, expected_id))
        if not isinstance(journey.version, int) or journey.version < 1:
            bad(journey.path, "version must be a whole number from 1, got %r" % (journey.version,))
        for step in journey.known:
            if step not in journey.steps:
                bad(journey.path, "Known failures names %s, which is not a step of the doc" % step)
        if not journey.scenarios:
            bad(journey.path, "no scenario: add a '### S1 <name>' heading and its step table")
        for scenario in journey.scenarios:
            if not any(step.startswith(scenario + ".") for step in journey.steps):
                bad(journey.path, "scenario %s has no step rows (| %s.1 | …)" % (scenario, scenario))
        if not journey.actors:
            bad(journey.path, "actors is empty")
        for actor in journey.actors:
            if actor not in accounts:
                bad(journey.path, "actor %s has no row in apps/mobile/qa/journeys/accounts.tsv" % actor)
        for actor, amount in journey.funds.items():
            if actor not in journey.actors:
                bad(journey.path, "funds names actor %s, which is not in actors" % actor)
            if not isinstance(amount, int) or amount < 1:
                bad(journey.path, "funds for actor %s must be whole USDC from 1, got %r" % (actor, amount))
        for key, value in journey.preconditions.items():
            actor = key.partition(".")[2]
            if key.startswith("balance.") and actor in journey.actors and isinstance(value, int) and value >= 1:
                continue
            if key == "photos" and isinstance(value, int) and value >= 1:
                if not (QA / "fixtures" / PHOTO_FIXTURE).is_file():
                    bad(journey.path, "photos needs apps/mobile/qa/journeys/fixtures/%s, which does not exist" % PHOTO_FIXTURE)
                continue
            if key == "fresh_handle" and value == "true":
                if not journey.setup_script():
                    bad(journey.path, "fresh_handle needs a setup script that answers --check-handle")
                continue
            bad(journey.path, "preconditions %s: %r is not valid: use balance.<actor> and photos as whole numbers from 1, "
                "or fresh_handle: true, with each balance actor in actors" % (key, value))
        if journey.timeout is not None and not (isinstance(journey.timeout, int) and 0 < journey.timeout <= 1800):
            bad(journey.path, "timeout must be a whole number of seconds from 1 to 1800, not %r" % (journey.timeout,))
        if journey.simslim and not (ROOT / "ci" / "profiles" / ("%s.json" % journey.simslim)).is_file():
            bad(journey.path, "simslim names profile %r, which has no ci/profiles/%s.json" % (journey.simslim, journey.simslim))
        if journey.rpc not in ("", "fake", "fake-trade", "live"):
            bad(journey.path, "rpc is %r: the values are fake, fake-trade and live" % journey.rpc)
        if journey.rpc in ("fake", "fake-trade") and journey.funds:
            bad(journey.path, "rpc: %s and funds cannot both be set: a journey that moves real USDC reads the chain"
                % journey.rpc)
        for required in journey.requires:
            if required not in by_id:
                bad(journey.path, "requires %r, which is not a journey doc" % required)
        for flow in journey.flows:
            if not (ROOT / "packages" / "flows" / "backend" / (flow + ".tsv")).exists():
                bad(journey.path, "flows names %s, which has no packages/flows/backend/%s.tsv" % (flow, flow))
        files = journey.driver_files()
        missing = [f for f in files if not f.exists()]
        for f in missing:
            bad(f, "listed as a test file of %s but does not exist" % journey.id)
        if not files:
            bad(journey.path, "no files listed under xcuitest")
        elif not missing:
            combined = "\n".join(f.read_text() for f in files)
            try:
                generated = generated_path(journey)
            except JourneyError:
                generated = None
            if generated and generated.is_file():
                combined += "\n" + generated.read_text()
            # Swift files carry no comments here, so the stamp is the steps enum's constants.
            stamped_journey = re.search(r'static let id = "([\w/-]+)"', combined)
            stamped_version = re.search(r"static let version = (\d+)", combined)
            if not stamped_journey or stamped_journey.group(1) != journey.id:
                bad(files[0], 'does not declare static let id = "%s"' % journey.id)
            if not stamped_version:
                bad(files[0], "does not declare static let version = %s" % journey.version)
            elif int(stamped_version.group(1)) != journey.version:
                bad(files[0], "built from %s version %s, the doc is at version %s: rebuild it with the ios-journey-qa skill"
                    % (journey.id, stamped_version.group(1), journey.version))
            for step in journey.steps:
                if '"%s"' % step not in combined:
                    bad(files[0], "no step %s" % step)
            if not session_test(journey):
                bad(files[-1], "no testJourney: a journey is one test that runs every scenario in order")
            else:
                order = [combined.find('scenario("%s")' % scenario) for scenario in journey.scenarios]
                for scenario, at in zip(journey.scenarios, order):
                    if at < 0:
                        bad(files[-1], 'testJourney has no session.scenario("%s")' % scenario)
                if all(at >= 0 for at in order) and order != sorted(order):
                    bad(files[-1], "testJourney runs its scenarios out of the doc's order %s" % " ".join(journey.scenarios))
        for patch in journey.mutants():
            expected = mutant_expectation(patch)
            if not expected:
                bad(patch, "no 'expect-fail: S…' line")
            for scenario in expected:
                if scenario not in journey.scenarios:
                    bad(patch, "expects %s to fail, which is not a scenario of %s" % (scenario, journey.id))
            if git_apply_check and not git_apply_check(patch):
                bad(patch, "does not apply to this checkout for journey %s: regenerate this patch with the ios-journey-qa skill" % journey.id)

    for journey in journeys.values():
        if _has_cycle(journey, by_id):
            bad(journey.path, "requires form a cycle through %s" % journey.id)
    problems.extend(stale_generated(journeys))
    if base_text:
        problems.extend(unbumped_versions(journeys, base_text))
    return problems


def _has_cycle(journey, journeys):
    start = journey.id
    stack, seen = [r for r in journey.requires if r in journeys], set()
    while stack:
        current = stack.pop()
        if current == start:
            return True
        if current in seen:
            continue
        seen.add(current)
        stack.extend(r for r in journeys[current].requires if r in journeys)
    return False


def session_test(journey):
    """'Class/testJourney', the one test that runs the journey, or None when the files have none."""
    for path in journey.driver_files():
        if path.exists():
            text = path.read_text()
            class_name = re.search(r"final class (\w+): XCTestCase", text)
            if class_name and re.search(r"func testJourney\(", text):
                return "%s/testJourney" % class_name.group(1)
    return None


# ---------------------------------------------------------------- running


class BudgetExpired(Exception):
    """A journey run's budget ran out while a subprocess ran. Carries the output it wrote first."""

    def __init__(self, output="", where=""):
        super().__init__("budget expired")
        self.output = output or ""
        self.where = where


DEFAULT_RUN_TIMEOUT = 300


def run_timeout(args, journey):
    """--timeout when given, else the journey doc's `timeout`, else DEFAULT_RUN_TIMEOUT. It caps one run's wall
    clock (setup, tests, truth check) so a hung run ends; it is not a step's wait, which the tests set themselves."""
    if getattr(args, "timeout", None):
        return args.timeout
    if isinstance(journey.timeout, int) and journey.timeout > 0:
        return journey.timeout
    return DEFAULT_RUN_TIMEOUT


class Budget:
    """The seconds one journey run may take: setup scripts, test calls and the truth check together."""

    def __init__(self, seconds):
        self.seconds = seconds
        self.deadline = time.monotonic() + seconds

    def left(self):
        remaining = self.deadline - time.monotonic()
        if remaining <= 0:
            raise BudgetExpired()
        return remaining


def sh(args, timeout=None, **kwargs):
    """Run a command from the repo root. With a timeout, it runs in its own process group, and on
    expiry the group gets SIGTERM, then SIGKILL after 10 s, and BudgetExpired is raised."""
    if timeout is None:
        return subprocess.run(args, cwd=str(ROOT), universal_newlines=True, **kwargs)
    process = subprocess.Popen(args, cwd=str(ROOT), universal_newlines=True, start_new_session=True, **kwargs)
    try:
        stdout, _ = process.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:
        raise BudgetExpired(kill_group(process))
    return subprocess.CompletedProcess(args, process.returncode, stdout)


def kill_group(process, grace=10):
    """SIGTERM a process group, SIGKILL it after `grace` seconds, and return what it wrote."""
    with contextlib.suppress(ProcessLookupError):
        os.killpg(process.pid, signal.SIGTERM)
    try:
        stdout, _ = process.communicate(timeout=grace)
    except subprocess.TimeoutExpired:
        with contextlib.suppress(ProcessLookupError):
            os.killpg(process.pid, signal.SIGKILL)
        stdout, _ = process.communicate()
    # The leader can exit on SIGTERM while a child it started ignores it. macOS answers EPERM, not ESRCH,
    # when the group's only members are zombies not yet reaped.
    with contextlib.suppress(ProcessLookupError, PermissionError):
        os.killpg(process.pid, signal.SIGKILL)
    return stdout


def journey_api_base_url(slot=0):
    return os.environ.get("MONACO_API_BASE_URL", slot_base_url(slot))


def backend_is_running(base_url=None, opener=None):
    base_url = base_url or journey_api_base_url()
    health_url = base_url.rstrip("/") + "/healthz"
    try:
        response = (opener or urllib.request.urlopen)(health_url, timeout=2)
        status = getattr(response, "status", None)
        if status is None:
            status = response.getcode()
        close = getattr(response, "close", None)
        if close:
            close()
        return status == 200
    except (OSError, urllib.error.URLError):
        return False


# Three runs can share a Mac: slot 0 is api 8080 and worker 8081, slot 1 is 8180 and 8181, slot 2 is 8280 and 8281.
# A slot's api and worker take about 140 MB and its simulator about 1 GB; the machine-wide sim slots cap at three.
SLOT_PORTS = ((8080, 8081), (8180, 8181), (8280, 8281))
FAKES_PORTS = (8099, 8199, 8299)
NATS_PORTS = (4232, 4233, 4234)
NATS_IMAGE = "public.ecr.aws/docker/library/nats:2-alpine"
BACKEND_PORTS = SLOT_PORTS[0]
SLOT_LOCK = "/tmp/monaco-qa-slot%d.lock"
ACTOR_LOCK = "/tmp/monaco-qa-actor-%s-%s.lock"  # (slot, login): logins are not shared between slots
LANE_ACTOR_LOCK = "/tmp/monaco-qa-actor-lane-%s-%s.lock"  # (lane, login): a checkout's simulators and derived data are per login
LOCK_POLL_SECONDS = 2


def slot_base_url(slot):
    return "http://127.0.0.1:%d" % SLOT_PORTS[slot][0]


def slot_of(api_base_url):
    """The slot whose backend serves `api_base_url`, or "ext" for a backend the run did not start."""
    for slot in range(len(SLOT_PORTS)):
        if api_base_url == slot_base_url(slot):
            return str(slot)
    return "ext"


def try_lock(path):
    """The open, locked file, or None when another process holds the lock."""
    handle = open(path, "a")
    try:
        fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        handle.close()
        return None
    return handle


def run_lock_path(run_id):
    """The file a run holds for its whole life. prune.sh reads it as the run's liveness: held means live."""
    return "%s/monaco-qa-run-%s.lock" % (os.environ.get("MONACO_QA_LOCK_DIR", "/tmp"), run_id)


@contextlib.contextmanager
def run_lock(run_id):
    """Holds the run's flock, the one `/usr/bin/lockf -t 0 <path> true` fails on, until the run ends."""
    handle = try_lock(run_lock_path(run_id))
    try:
        yield
    finally:
        if handle:
            handle.close()


def take_qa_lock(path):
    """Wait for the lock at `path`. A slot's lock is the one `/usr/bin/lockf -k <path>` takes."""
    handle = try_lock(path)
    if handle is None:
        print("waiting for %s: another journey run holds it" % path, flush=True)
        handle = open(path, "a")
        fcntl.flock(handle, fcntl.LOCK_EX)
    return handle


def take_slot(forced=None, sleep=time.sleep):
    """(slot, lock handle): the first free slot, or the one --slot names. Waits when none is free."""
    if forced is not None and forced not in range(len(SLOT_PORTS)):
        raise JourneyError("--slot is 0 to %d" % (len(SLOT_PORTS) - 1))
    if forced is not None:
        return forced, take_qa_lock(SLOT_LOCK % forced)
    announced = False
    while True:
        for slot in range(len(SLOT_PORTS)):
            handle = try_lock(SLOT_LOCK % slot)
            if handle:
                return slot, handle
        if not announced:
            print("waiting for a journey slot: all %d are in use" % len(SLOT_PORTS), flush=True)
            announced = True
        sleep(LOCK_POLL_SECONDS)


def try_actor_lock(slot, lane, login):
    """The handles holding `login` for this slot and this checkout, or None when either is taken. Slots do not share
    a database, so one slot's login is free in the other; two runs of one checkout still need two logins, because
    a checkout names its simulator and derived data after the logins it holds."""
    first = try_lock(ACTOR_LOCK % (slot, login))
    if first is None:
        return None
    second = try_lock(LANE_ACTOR_LOCK % (lane, login))
    if second is None:
        first.close()
        return None
    return [first, second]


def claim_logins(actors, logins, sleep=time.sleep, slot="ext"):
    """({actor: login}, [lock handles]): each actor on a login no other run holds, its own when free.

    The L row is the link number, so only an actor named L takes it. When there are not enough free
    logins the run waits for them, holding none meanwhile."""
    spare = [login for login in logins if login != "L"]
    lane = lane_name() or "primary"
    announced = False
    while True:
        handles, mapping = [], {}
        for actor in actors:
            order = [actor] + [login for login in spare if login != actor] if actor in logins else spare
            for login in order:
                if login in mapping.values():
                    continue
                held = try_actor_lock(slot, lane, login)
                if held:
                    handles.extend(held)
                    mapping[actor] = login
                    break
        if len(mapping) == len(actors):
            return mapping, handles
        for handle in handles:
            handle.close()
        if not announced:
            print("waiting for a free login for actors %s" % ",".join(actors), flush=True)
            announced = True
        sleep(LOCK_POLL_SECONDS)


def logins_for(accounts, mapping):
    """accounts with each journey actor's row replaced by the login it was given."""
    result = {login: row for login, row in accounts.items() if login == "L" and "L" not in mapping}
    for actor, login in mapping.items():
        result[actor] = dict(accounts[login], actor=actor, login=login)
    return result


def listeners(ports=BACKEND_PORTS, run=None):
    """[(pid, cwd)] of the processes listening on the backend ports."""
    run = run or sh
    found = run(["lsof", "-nP", "-sTCP:LISTEN", "-t"] + ["-iTCP:%d" % port for port in ports],
                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout
    result = []
    for pid in sorted(set(found.split()), key=int):
        fields = run(["lsof", "-a", "-p", pid, "-d", "cwd", "-Fn"],
                     stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout
        cwd = next((line[1:] for line in fields.splitlines() if line.startswith("n")), "?")
        result.append((pid, cwd))
    return result


def refuse_busy_ports(busy, ports=BACKEND_PORTS):
    if busy:
        raise JourneyError(
            "port %s is already in use by %s: stop that backend first, journey.py starts its own" % (
                " or ".join(str(port) for port in ports),
                ", ".join("pid %s (%s)" % (pid, cwd) for pid, cwd in busy)))


RUNNER_ONLY_VARIABLES = ("MONACO_NO_SIMSLIM", "MONACO_LOCK_HOLD", "MONACO_LOCK_POLL", "MONACO_SIM_LOCK_DIR", "MONACO_SIM_SLOTS")


def backend_environment():
    """The runner's environment without the MONACO_ variables only the runner reads: config.Load refuses
    every MONACO_ variable it does not know, so one of these reaching a backend command stops it at boot."""
    return {key: value for key, value in os.environ.items()
            if key not in RUNNER_ONLY_VARIABLES and not key.startswith("MONACO_QA_")}


def slot_nats_url(slot):
    return "nats://127.0.0.1:%d" % NATS_PORTS[slot]


@contextlib.contextmanager
def slot_nats(slot):
    """A JetStream server of this slot's own, so the slot's worker is the only consumer of the slot's events.
    The shared Compose monaco-nats hands each message to whichever worker pulls first, and the other slot and the
    developer's own backend pull from it too. Removed when the slot's backend stops."""
    name, port = "monaco-qa-nats-slot%d" % slot, NATS_PORTS[slot]
    sh(["docker", "rm", "-f", name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    refuse_busy_ports(listeners((port,)), (port,))
    try:
        sh(["docker", "run", "-d", "--name", name, "-p", "127.0.0.1:%d:4222" % port, NATS_IMAGE, "-js"],
           stdout=subprocess.DEVNULL, check=True)
        deadline = time.monotonic() + 30
        while True:
            try:
                socket.create_connection(("127.0.0.1", port), timeout=1).close()
                break
            except OSError:
                if time.monotonic() > deadline:
                    raise JourneyError("%s did not accept connections on :%d within 30 s" % (name, port))
                time.sleep(0.5)
        yield slot_nats_url(slot)
    finally:
        sh(["docker", "rm", "-f", name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def slot_database_name(slot):
    """A fake-trade run (QA_FAKE_TRADE=1, set by fake_rpc_environment) has its own database: a plain journey makes
    the actors' wallets on real Privy, and the fakes cannot sign for those."""
    return "monaco_qa_slot%d%s" % (slot, "_trade" if os.environ.get("QA_FAKE_TRADE") == "1" else "")


def slot_database_url(url, slot):
    """`url` with its database swapped for the slot's own; the host, role and query stay."""
    parts = urllib.parse.urlsplit(url)
    return urllib.parse.urlunsplit(parts._replace(path="/" + slot_database_name(slot)))


def ensure_slot_database(url, slot, out):
    """Creates the slot's database on the server `url` names, when it is missing. The role in `url` owns it, as it
    owns the dev database. The database lives across runs: migrations only add, so nothing drops it."""
    name = slot_database_name(slot)
    psql = "apps/mobile/qa/journeys/psql.sh"
    admin = urllib.parse.urlunsplit(urllib.parse.urlsplit(url)._replace(path="/postgres"))
    env = dict(backend_environment(), DATABASE_URL=admin)
    found = sh([psql, "-tAc", "SELECT 1 FROM pg_database WHERE datname = '%s'" % name], env=env,
               stdout=subprocess.PIPE, stderr=out)
    if found.returncode != 0:
        raise JourneyError("could not look for database %s" % name)
    if found.stdout.strip() == "1":
        return False
    if sh([psql, "-c", 'CREATE DATABASE "%s"' % name], env=env, stdout=out, stderr=subprocess.STDOUT).returncode != 0:
        raise JourneyError("could not create database %s" % name)
    return True


IDENTITY_TABLES = ("users", "user_wallets")


def refuse_copied_identity(url, slot, out):
    """A slot database starts with no member and no wallet: sign-in provisions a wallet only when none is stored, and
    under fake RPC that wallet is one the fakes can sign for. A row copied from the dev database would bring a real
    Privy wallet along."""
    count = " + ".join("(SELECT count(*) FROM %s)" % table for table in IDENTITY_TABLES)
    found = sh(["apps/mobile/qa/journeys/psql.sh", "-tAc", "SELECT %s" % count],
               env=dict(backend_environment(), DATABASE_URL=slot_database_url(url, slot)),
               stdout=subprocess.PIPE, stderr=out)
    if found.returncode != 0 or found.stdout.strip() != "0":
        raise JourneyError("the new database %s holds identity rows (%s): it must start with none" % (
            slot_database_name(slot), found.stdout.strip() or "unreadable"))


def apply_event_streams(log, nats_url=None, dev_database_url=None, slot=0):
    """Brings the slot's database and the local JetStream streams up to this checkout, so a new migration or event
    subject on staging cannot stop the backend at boot (db_schema_behind, bus.VerifyStreams). Idempotent, local dev
    only. With `dev_database_url` the slot's own database is created when missing and migrated; with-local-env.sh
    keeps a DATABASE_URL already in the environment over its local default, so the override reaches
    migrate apply and bus apply."""
    env = backend_environment()
    if nats_url:
        env["NATS_URL"] = nats_url
    if dev_database_url:
        env["DATABASE_URL"] = slot_database_url(dev_database_url, slot)
    with open(str(log), "w") as out:
        for step in (["just", "build", "backend"], ["docker", "compose", "up", "-d", "--wait", "postgres"]):
            if sh(step, env=env, stdout=out, stderr=subprocess.STDOUT).returncode != 0:
                raise JourneyError("%s failed, see %s" % (" ".join(step[:3]), log))
        created = dev_database_url and ensure_slot_database(dev_database_url, slot, out)
        steps = [["scripts/with-local-env.sh", "bin/monacoctl", "bus", "apply"]]
        if dev_database_url:
            steps.insert(0, ["scripts/with-local-env.sh", "bin/monacoctl", "migrate", "apply"])
        for step in steps:
            if sh(step, env=env, stdout=out, stderr=subprocess.STDOUT).returncode != 0:
                raise JourneyError("%s failed, see %s" % (" ".join(step[:4]), log))
            if created and step[3] == "apply" and step[2] == "migrate":
                refuse_copied_identity(dev_database_url, slot, out)


def start_backend(base_url, timeout=300, trade_engine="stub", slot=0):
    log = OUT / ("backend-slot%d.log" % slot)
    OUT.mkdir(parents=True, exist_ok=True)
    print("starting the backend (log: %s)" % os.path.relpath(str(log), str(ROOT)))
    nats_url = slot_nats_url(slot)
    dev_database_url = os.environ.get("DATABASE_URL")
    apply_event_streams(log, nats_url, dev_database_url, slot)
    env = backend_environment()
    env["NATS_URL"] = nats_url
    if dev_database_url:
        env["DATABASE_URL"] = slot_database_url(dev_database_url, slot)
    api_port, worker_port = SLOT_PORTS[slot]
    env["MONACO_HTTP_ADDR"] = ":%d" % api_port
    env["MONACO_WORKER_HEALTH_ADDR"] = ":%d" % worker_port
    # Slots would fight over the fund page port (and a fresh worktree would npm ci); none needs the page.
    env["MONACO_FUND_PAGE_PORT"] = "off"
    # run-with-logs.sh names its folder after the second, so two backends started together would share one:
    # each slot logs api.log and worker.log under its own folder.
    log_dir = OUT / ("backend-slot%d-%s" % (slot, stamp()))
    log_dir.mkdir(parents=True, exist_ok=True)
    env["MONACO_LOG_DIR"] = str(log_dir)
    os.environ["QA_API_LOG"] = str(log_dir / "api.log")
    # Slot backends must not spend the shared CoinGecko key on price history.
    env["MARKET_HISTORY_ENABLED"] = "false"
    if env.get("QA_FAKE_RPC") == "1":
        env["SOLANA_RPC_URL"] = env.get("QA_FAKES_URL", "http://127.0.0.1:8099") + "/rpc/"
    if env.get("QA_FAKE_TRADE") == "1":
        fakes_url = env.get("QA_FAKES_URL", "http://127.0.0.1:8099")
        env.update(fake_trade_environment(fakes_url))
        require_fakes_only(env, fakes_url)
    env.setdefault("TRADE_ENGINE", trade_engine)
    if env["TRADE_ENGINE"] == "live" and env.get("QA_FAKE_TRADE") != "1":
        refuse_fake_money(env)
    with open(str(log), "a") as out:
        process = subprocess.Popen(["just", "run", "backend"], cwd=str(ROOT), env=env, stdout=out,
                                   stderr=subprocess.STDOUT, start_new_session=True)
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if backend_is_running(base_url):
            return process
        if process.poll() is not None:
            raise JourneyError("the backend stopped at boot, see %s" % log)
        time.sleep(2)
    stop_backend(process)
    raise JourneyError("the backend did not answer /healthz within %d s, see %s" % (timeout, log))


def backend_group(pgid, run=None):
    """[(pid, command)] of the processes in a process group."""
    run = run or sh
    listing = run(["ps", "-axo", "pid=,pgid=,command="], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout
    found = []
    for line in listing.splitlines():
        fields = line.split(None, 2)
        if len(fields) == 3 and fields[1] == str(pgid):
            found.append((int(fields[0]), fields[2]))
    return found


def stop_backend(process, grace=10, run=None, kill=os.kill, killpg=os.killpg, sleep=time.sleep):
    """Stops this run's backend and nothing else. `just stop backend` and the trap of `just run backend` both
    pkill bin/api and bin/worker by name, and the slots run the same binaries, so either would take the other
    slot's backend down too. This signals only the process group start_backend made: the wrappers die first,
    before their trap can run, then api and worker get SIGTERM and `grace` seconds, then the group gets SIGKILL."""
    group = backend_group(process.pid, run)
    services = (str(ROOT / "bin" / "api"), str(ROOT / "bin" / "worker"))
    for pid, command in group:
        if command not in services:
            with contextlib.suppress(ProcessLookupError):
                kill(pid, signal.SIGKILL)
    for pid, command in group:
        if command in services:
            with contextlib.suppress(ProcessLookupError):
                kill(pid, signal.SIGTERM)
    for _ in range(int(grace / 0.2)):
        # The leader is this process's child: until it is reaped, its zombie keeps the group listed.
        process.poll()
        if not [pid for pid, _ in backend_group(process.pid, run)]:
            break
        sleep(0.2)
    # EPERM, not ESRCH, is what macOS raises for a group that has only zombies left.
    with contextlib.suppress(ProcessLookupError, PermissionError):
        killpg(process.pid, signal.SIGKILL)
    with contextlib.suppress(subprocess.TimeoutExpired):
        process.wait(timeout=5)


FAKE_TRADE_URLS = ("SOLANA_RPC_URL", "MONACO_JUPITER_SWAP_BASE_URL", "MONACO_JUPITER_PRICE_BASE_URL",
                   "PRIVY_WALLET_BASE_URL")


def require_fakes_only(env, fakes_url):
    """Fails closed: a backend with the live trade engine starts only when every URL it trades through is the
    fakes'. A real one would spend real USDC or call real Privy wallets."""
    for name in FAKE_TRADE_URLS:
        if not str(env.get(name, "")).startswith(fakes_url):
            raise JourneyError("%s is not on the fakes (%s): refusing to start a live-trade-engine backend that "
                               "could trade for real" % (name, fakes_url))


def refuse_fake_money(env):
    """Fails closed the other way: a run that moves real USDC must not trade through the fakes."""
    for name in FAKE_TRADE_URLS:
        value = env.get(name) or with_local_env(["printenv", name])
        if value.startswith("http://127.0.0.1"):
            raise JourneyError("%s points at the fakes (%s): a journey that moves real USDC needs the real "
                               "upstreams in ~/.config/monaco/local.env" % (name, value))


def fake_trade_environment(fakes_url):
    """The backend variables of an `rpc: fake-trade` run: the live trade engine, with Jupiter, wallet signing and
    wallet creation going to the fakes at fakes_url, signed with the fakes' own authorization key. Privy auth and
    user lookup stay on PRIVY_BASE_URL."""
    with urllib.request.urlopen(fakes_url + "/_privy_authorization_key", timeout=10) as reply:
        key = json.load(reply)["key"]
    return {
        "MONACO_JUPITER_SWAP_BASE_URL": fakes_url + "/jupiter/swap/v2",
        "MONACO_JUPITER_PRICE_BASE_URL": fakes_url + "/jupiter/price/v3",
        "PRIVY_WALLET_BASE_URL": fakes_url + "/privy",
        "PRIVY_AUTHORIZATION_PRIVATE_KEY": key,
        "TRADE_ENGINE": "live",
    }


def start_fakes(slot):
    """The recorded fake Solana RPC (cmd/fakes) for this slot, built and listening: the process, or an error."""
    port = FAKES_PORTS[slot]
    refuse_busy_ports(listeners((port,)), (port,))
    OUT.mkdir(parents=True, exist_ok=True)
    binary, log = OUT / ("fakes-slot%d" % slot), OUT / ("fakes-slot%d.log" % slot)
    print("starting the fake RPC on :%d (log: %s)" % (port, os.path.relpath(str(log), str(ROOT))))
    sh(["go", "-C", "apps/backend", "build", "-o", str(binary), "./cmd/fakes"], check=True)
    env = dict(os.environ, FAKES_ADDR="127.0.0.1:%d" % port, FAKES_JOURNEY="1")
    with open(str(log), "w") as out:
        process = subprocess.Popen([str(binary)], cwd=str(ROOT), env=env, stdout=out, stderr=subprocess.STDOUT,
                                   start_new_session=True)
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if listeners((port,)):
            return process
        if process.poll() is not None:
            break
        time.sleep(0.5)
    stop_backend(process)
    raise JourneyError("the fake RPC did not listen on :%d, see %s" % (port, log))


@contextlib.contextmanager
def fake_rpc_environment(slot, trade=False):
    """Points this run's backend and setup scripts at a fake RPC of its own (QA_FAKE_RPC, QA_FAKES_URL), unless the
    caller already exported QA_FAKE_RPC and runs its own bin/fakes. The public Solana endpoint rate-limits (429)."""
    saved = {key: os.environ.get(key) for key in ("QA_FAKE_RPC", "QA_FAKES_URL", "QA_FAKE_TRADE")}
    own = "QA_FAKE_RPC" not in os.environ
    process = start_fakes(slot) if own else None
    if own:
        os.environ["QA_FAKE_RPC"] = "1"
        os.environ["QA_FAKES_URL"] = "http://127.0.0.1:%d" % FAKES_PORTS[slot]
    if trade:
        os.environ["QA_FAKE_TRADE"] = "1"
    try:
        yield
    finally:
        for key, value in saved.items():
            if value is None:
                os.environ.pop(key, None)
            else:
                os.environ[key] = value
        if process is not None:
            stop_backend(process)


@contextlib.contextmanager
def slot_database_environment(slot):
    """Points DATABASE_URL at the slot's own database for the run, so the backend, the setup and truth scripts, prune
    and the psql helper all read it from the environment. The dev database URL comes from the exported one, else from
    the local defaults; with neither the run goes on with the environment as it is."""
    dev_url = os.environ.get("DATABASE_URL") or with_local_env(["printenv", "DATABASE_URL"])
    if not dev_url:
        yield
        return
    saved = os.environ.get("DATABASE_URL")
    os.environ["DATABASE_URL"] = slot_database_url(dev_url, slot)
    try:
        yield os.environ["DATABASE_URL"]
    finally:
        if saved is None:
            os.environ.pop("DATABASE_URL", None)
        else:
            os.environ["DATABASE_URL"] = saved


@contextlib.contextmanager
def journey_backend(forced_slot=None, fake_rpc=False, fake_trade=False):
    """The api a run talks to. MONACO_API_BASE_URL names one that is already up; otherwise the run
    takes a slot's lock, refuses ports another process holds, and starts and stops its own backend. That backend
    runs the trade engine as a stub (TRADE_ENGINE=stub, local dev only) unless TRADE_ENGINE is set, which a run
    that moves real USDC does through cmd_run."""
    if "MONACO_API_BASE_URL" in os.environ:
        yield require_backend()
        return
    require_real_privy()
    slot, lock = take_slot(forced_slot)
    try:
        print("journey slot %d: api :%d, worker :%d" % ((slot,) + SLOT_PORTS[slot]), flush=True)
        refuse_busy_ports(listeners(SLOT_PORTS[slot]), SLOT_PORTS[slot])
        base_url = slot_base_url(slot)
        with fake_rpc_environment(slot, fake_trade) if fake_rpc else contextlib.nullcontext(), slot_nats(slot), \
                slot_database_environment(slot):
            with phase("backend_s"):
                process = start_backend(base_url, slot=slot)
            try:
                yield base_url
            finally:
                stop_backend(process)
    finally:
        lock.close()


def require_real_privy():
    """Journeys sign in with real Privy test logins, which the fakes' Privy app cannot verify."""
    if with_local_env(["printenv", "PRIVY_APP_ID"]) in ("", "verify-app"):
        raise JourneyError("journeys sign in with Privy test logins, so the backend needs a real Privy app: put "
                           "PRIVY_APP_ID, PRIVY_APP_SECRET, PRIVY_VERIFICATION_KEY and PRIVY_BASE_URL in "
                           "~/.config/monaco/local.env (README, Clone setup)")


def require_backend():
    base_url = journey_api_base_url()
    if not backend_is_running(base_url):
        raise JourneyError("the backend is not running: start it with just run backend")
    return base_url


def git_apply_check(patch):
    return sh(["git", "apply", "--check", str(patch)], stderr=subprocess.DEVNULL).returncode == 0


def check_setup_monacoctl(qa=None):
    """Name every setup or truth script line that mentions bin/monacoctl or cmd/monacoctl."""
    qa = QA if qa is None else qa
    problems = []
    for path in sorted(list(qa.rglob("*.setup.sh")) + list(qa.rglob("*.truth.sh"))):
        for number, line in enumerate(path.read_text().splitlines(), 1):
            if not line.lstrip().startswith("#") and ("bin/monacoctl" in line or "cmd/monacoctl" in line):
                problems.append(
                    "%s:%d: runs monacoctl itself: use scripts/qa/monacoctl.sh, which drops the app's API variables"
                    % (os.path.relpath(str(path), str(ROOT)), number)
                )
    return problems


def build_label(mutant=None):
    sha = sh(["git", "rev-parse", "--short", "HEAD"], stdout=subprocess.PIPE).stdout.strip()
    return "%s+mutant:%s" % (sha, mutant) if mutant else sha


def simulator_devices():
    result = sh(["xcrun", "simctl", "list", "devices", "--json"], stdout=subprocess.PIPE, check=True)
    return json.loads(result.stdout).get("devices", {})


def simulator_template(devices):
    gold = sh(["scripts/gold-sim-udid.sh"], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    if gold.returncode == 0:
        gold_udid = gold.stdout.strip()
        for runtime, items in devices.items():
            for item in items:
                if item.get("udid") == gold_udid:
                    return item["deviceTypeIdentifier"], runtime
    runtimes = json.loads(sh(["xcrun", "simctl", "list", "runtimes", "--json"], stdout=subprocess.PIPE,
                              check=True).stdout).get("runtimes", [])
    available = [runtime for runtime in runtimes if runtime.get("isAvailable") and runtime.get("platform") == "iOS"]
    if not available:
        raise JourneyError("no available iOS simulator runtime")
    runtime = max(available, key=lambda item: tuple(int(part) for part in item["version"].split(".")))
    phones = [item for item in runtime.get("supportedDeviceTypes", []) if item.get("productFamily") == "iPhone"]
    if not phones:
        raise JourneyError("the newest available iOS runtime has no iPhone device type")
    return phones[0]["identifier"], runtime["identifier"]


def named_simulator(devices, name):
    for items in devices.values():
        for item in items:
            if item.get("name") == name and item.get("isAvailable"):
                return item["udid"]
    return ""


def lane_name():
    """The lane this checkout is: a linked worktree's directory name, or None for the primary checkout."""
    result = subprocess.run(
        ["git", "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir", "--show-toplevel"],
        cwd=str(ROOT), universal_newlines=True, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    if result.returncode != 0:
        return None
    git_dir, common_dir, top = result.stdout.split("\n")[:3]
    return None if git_dir == common_dir else Path(top).name


def register_lane_simulator(udid, lane, name):
    """Record a lane's simulator where scripts/stop-mobile.sh looks for them (see scripts/lane-sim-udid.sh)."""
    common = sh(["git", "rev-parse", "--path-format=absolute", "--git-common-dir"],
                stdout=subprocess.PIPE, check=True).stdout.strip()
    with open(os.path.join(common, "monaco-lane-sims.tsv"), "a") as registry:
        registry.write("%s\t%s\t%s\n" % (udid, lane, name))


def journey_simulator_name(logins):
    """The simulator is per lane and per login set a run holds, so two runs never share one, even when a
    journey's actor A is remapped onto login C."""
    lane = lane_name()
    held = "-".join(sorted(set((logins or {}).values())))
    return " ".join(part for part in ("Monaco Journeys", lane, held) if part)


def held_logins(journey, accounts):
    """The login each of the journey's actors was given (the actor itself when it kept its own)."""
    return {actor: accounts.get(actor, {}).get("login", actor) for actor in journey.actors}


def use_derived_data(logins):
    """Each run builds into derived data named after the logins it holds, so two runs never share one."""
    global DERIVED
    DERIVED = OUT / ("derived-" + "-".join(sorted(set(logins.values()))))



def simslim_ensure(mode, udid, profile=""):
    """Slims a dedicated simulator when it is created, or repairs it once before a run. Raises when SimSlim is missing.
    A profile name selects ci/profiles/<name>.json; none leaves the script's base-slim default. `simslim on` boots
    the simulator for a moment, so this holds its machine-wide `sim` slot first; boot_simulator keeps that slot."""
    env = None
    if profile:
        env = dict(os.environ, SIMSLIM_PROFILE=str(ROOT / "ci" / "profiles" / ("%s.json" % profile)))
    take_sim_slot(udid)
    sh([str(ROOT / "scripts" / "simslim-ensure.sh"), mode, udid], check=True, env=env)


def resolve_simulator(override="", logins=None, profile=""):
    """The one simulator every actor of a run uses: --sim's, else the one named after the lane and the
    logins the run holds, created on first use."""
    if override:
        return override
    devices = simulator_devices()
    name = journey_simulator_name(logins)
    udid = named_simulator(devices, name)
    if udid:
        # `simslim verify` reads a booted simulator only: on a shut down one it fails, and the repair boots the
        # simulator, slims it again and shuts it down, 5 s every run before the run boots it once more.
        boot_simulator(udid)
        simslim_ensure("check", udid, profile)
        return udid
    device_type, runtime = simulator_template(devices)
    udid = sh(["xcrun", "simctl", "create", name, device_type, runtime], stdout=subprocess.PIPE, check=True).stdout.strip()
    print("created simulator %s" % name)
    lane = lane_name()
    if lane:
        register_lane_simulator(udid, lane, name)
    simslim_ensure("create", udid, profile)
    return udid


def check_simulator_api_environment(udid, api_base_url):
    boot_simulator(udid)
    value = sh(["xcrun", "simctl", "getenv", udid, "MONACO_API_BASE_URL"], stdout=subprocess.PIPE,
               stderr=subprocess.DEVNULL).stdout.strip()
    if value and value != api_base_url:
        raise JourneyError(
            "simulator %s has MONACO_API_BASE_URL=%s in its environment, which overrides the journey's API. "
            "Use another simulator with --sim, or clear it with: xcrun simctl spawn %s launchctl unsetenv "
            "MONACO_API_BASE_URL" % (udid, value, udid))


BOOTED = []
SIM_SLOTS = {}


def take_sim_slot(udid):
    """Holds one machine-wide `sim` slot (scripts/qa/xcode-lock.sh) for udid, waiting in the queue while two
    simulators are already up. The slot is held by a process that lives until release_sim_slot closes its stdin,
    or until this process dies."""
    if udid in SIM_SLOTS:
        return
    holder = subprocess.Popen(
        ["scripts/qa/xcode-lock.sh", "sim", "sh", "-c", "echo held; exec cat"], cwd=str(ROOT),
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, universal_newlines=True,
        env=dict(os.environ, MONACO_LOCK_HOLD=str(SIM_SLOT_HOLD)))
    with phase("boot_queue_s"):
        held = holder.stdout.readline().strip()
    if held != "held":
        holder.wait()
        raise JourneyError("could not take a simulator slot for %s (xcode-lock.sh sim exited %s)" % (udid, holder.returncode))
    SIM_SLOTS[udid] = holder


def release_sim_slot(udid):
    holder = SIM_SLOTS.pop(udid, None)
    if holder is None:
        return
    holder.stdin.close()
    holder.stdout.close()
    holder.wait()


def boot_simulator(udid):
    queued_before = PHASES.get("boot_queue_s", 0.0)
    started = time.time()
    take_sim_slot(udid)
    queued = PHASES.get("boot_queue_s", 0.0) - queued_before
    try:
        sh(["xcrun", "simctl", "boot", udid], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        sh(["xcrun", "simctl", "bootstatus", udid, "-b"], check=True,
           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except BaseException:
        release_sim_slot(udid)
        raise
    finally:
        add_phase("boot_s", time.time() - started - queued)
    if udid not in BOOTED:
        BOOTED.append(udid)


@contextlib.contextmanager
def simulator_shutdown(keep=False):
    """Shuts down every simulator the run booted when it ends, passes, fails or is interrupted. A simulator
    that was already booted before the run is left alone. keep=True (--keep-sims) skips the shutdown. Each
    simulator's `sim` slot is released after its shutdown, whether or not the simulator is kept."""
    del BOOTED[:]
    before = set()
    for items in simulator_devices().values():
        before.update(item["udid"] for item in items if item.get("state") == "Booted")
    handlers = {signum: signal.signal(signum, lambda signum, frame: (_ for _ in ()).throw(KeyboardInterrupt()))
                for signum in (signal.SIGTERM, signal.SIGHUP)}
    try:
        yield
    finally:
        for signum, handler in handlers.items():
            signal.signal(signum, handler)
        if not keep:
            for udid in BOOTED:
                if udid not in before:
                    sh(["xcrun", "simctl", "shutdown", udid], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        del BOOTED[:]
        for udid in list(SIM_SLOTS):
            release_sim_slot(udid)


def reset_journey_simulator(udid, explicit, fresh):
    """Uninstall the app from the dedicated simulator before one journey run."""
    if explicit and not fresh:
        return
    boot_simulator(udid)
    with phase("uninstall_s"):
        sh(["xcrun", "simctl", "uninstall", udid, BUNDLE_ID], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    print("reset app on simulator %s" % udid)


def cache_args():
    """Shared compilation cache and SourcePackages settings (scripts/xcode-cache-args.sh)."""
    out = sh(["scripts/xcode-cache-args.sh", str(DERIVED)], stdout=subprocess.PIPE, check=True).stdout
    return out.splitlines()


def xctestrun():
    """The newest xctestrun of the app scheme's test plan in DERIVED, which holds MonacoUITests, or None."""
    found = sorted(DERIVED.glob("Build/Products/Monaco_Monaco_iphonesimulator*.xctestrun"),
                   key=lambda path: path.stat().st_mtime)
    return found[-1] if found else None


def xcodebuild(sim, *extra):
    """A build runs under an Xcode build slot. A test of an existing build runs from its xctestrun,
    which skips the project load and package resolution and compiles nothing, so it takes no slot."""
    plan = xctestrun() if "test-without-building" in extra else None
    if plan:
        rest = [arg for arg in extra if arg != "test-without-building"]
        return ["xcodebuild", "test-without-building", "-xctestrun", str(plan),
                "-destination", "platform=iOS Simulator,id=%s" % sim] + rest
    return [
        "scripts/qa/xcode-lock.sh", "xcode", "xcodebuild",
        "-project", "apps/mobile/Monaco.xcodeproj", "-scheme", "Monaco", "-configuration", "Debug",
        "-destination", "platform=iOS Simulator,id=%s" % sim,
        "-derivedDataPath", str(DERIVED),
        "-skipMacroValidation", "-skipPackagePluginValidation",
        # Ad-hoc signed: an unsigned build drops the Privy session (docs/how-to/local-simulator.md).
        "CODE_SIGN_IDENTITY=-", "CODE_SIGNING_REQUIRED=NO", "CODE_SIGNING_ALLOWED=YES",
    ] + cache_args() + list(extra)


APP_SOURCES = ("apps/mobile", "packages/mobile-core")


def build_stamp():
    """sha256 of HEAD, the uncommitted diff of the app sources, and their untracked files."""
    digest = hashlib.sha256()
    git = lambda *args: sh(["git"] + list(args), stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout or ""
    digest.update(git("rev-parse", "HEAD").encode())
    digest.update(git("diff", "HEAD", "--", *APP_SOURCES).encode())
    untracked = git("ls-files", "--others", "--exclude-standard", "--", *APP_SOURCES)
    digest.update(untracked.encode())
    # The names alone miss an edit to a file that is not committed yet.
    for name in untracked.splitlines():
        with contextlib.suppress(OSError):
            digest.update((ROOT / name).read_bytes())
    return digest.hexdigest()


def stamp_file():
    return DERIVED / "build.stamp"


def build_is_current(current):
    """The last build is of these sources, its test bundle is still there, and the app is signed. Stage 0 builds
    the same folder unsigned, and an unsigned app drops the Privy session (docs/how-to/local-simulator.md)."""
    path = stamp_file()
    return (path.exists() and path.read_text().strip() == current
            and any((DERIVED / "Build" / "Products").glob("*.xctestrun")) and app_is_signed())


def app_is_signed():
    app = DERIVED / "Build" / "Products" / "Debug-iphonesimulator" / "Monaco.app"
    return sh(["codesign", "-v", str(app)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0


SHARED_BUILD = "derived-build"


def shared_build_folder():
    """The worktree's .build/DerivedData, where stage 0's xcode row builds the same scheme: a journey build after
    it only signs and packages (15 s against 40 s cold on 2026-11-04), and xcode-lock.sh serializes the two."""
    return ROOT / ".build" / "DerivedData"


@contextlib.contextmanager
def holding_derived_folder(folder, sleep=time.sleep):
    """Holds xcode-lock.sh's lock on `folder` (the directory <folder>.lock with its pid), so no xcodebuild writes
    the products while a run clones them. A lock whose pid is gone is taken over, as xcode-lock.sh does."""
    lock = Path(str(folder) + ".lock")
    lock.parent.mkdir(parents=True, exist_ok=True)
    announced = False
    while True:
        try:
            lock.mkdir()
            break
        except FileExistsError:
            owner = (lock / "pid").read_text().strip() if (lock / "pid").exists() else ""
            if owner.isdigit() and not pid_alive(int(owner)):
                shutil.rmtree(str(lock), ignore_errors=True)
                continue
            if not announced:
                print("waiting for %s: an xcodebuild holds it" % folder, flush=True)
                announced = True
            sleep(LOCK_POLL_SECONDS)
    try:
        (lock / "pid").write_text("%d\n" % os.getpid())
        (lock / "cwd").write_text(str(ROOT) + "\n")
        yield
    finally:
        shutil.rmtree(str(lock), ignore_errors=True)


def pid_alive(pid):
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    return True


def shared_build_lock():
    """The file journey.py locks around the shared build. xcode-lock.sh makes a directory named after the
    -derivedDataPath plus ".lock" for each xcodebuild, so a file of that name would block every build into it."""
    return OUT / (SHARED_BUILD + ".journey-lock")


@contextlib.contextmanager
def derived_in(folder):
    """DERIVED points at `folder` inside the block."""
    global DERIVED
    saved = DERIVED
    DERIVED = folder
    try:
        yield
    finally:
        DERIVED = saved


def clone_products(shared, current):
    """Gives this run's derived data a copy-on-write APFS clone of the shared build's products, so a run's
    logs and results never land in the shared folder and the clone costs no disk until a file changes."""
    products = DERIVED / "Build" / "Products"
    with contextlib.suppress(FileNotFoundError):
        stamp_file().unlink()
    shutil.rmtree(str(DERIVED / "Build"), ignore_errors=True)
    products.parent.mkdir(parents=True, exist_ok=True)
    clone = sh(["cp", "-c", "-R", str(shared / "Build" / "Products"), str(products)])
    if clone.returncode != 0:
        shutil.rmtree(str(products), ignore_errors=True)
        sh(["cp", "-R", str(shared / "Build" / "Products"), str(products)], check=True)
    stamp_file().write_text(current + "\n")


def ensure_build(sim, log, rebuild=False):
    """Build unless the stamp says the shared build of this worktree is of these sources, then give this run's
    derived data a clone of it. One lock covers the build and the clone, so two processes never build into the
    shared folder together. Returns True when it built."""
    current = build_stamp()
    run_folder = DERIVED
    shared = shared_build_folder()
    OUT.mkdir(parents=True, exist_ok=True)
    built = False
    with take_qa_lock(str(shared_build_lock())):
        with derived_in(shared):
            if not rebuild and build_is_current(current):
                print("reusing build %s" % current[:8])
                add_phase("build_s", 0.0)
                add_phase("build_queue_s", 0.0)
            else:
                build(sim, log, current)
                built = True
        if built or not build_is_current(current):
            with holding_derived_folder(shared):
                clone_products(shared, current)
    return built


def build(sim, log, current=None):
    """Build the app and the UI tests, and stamp the build with the sources it came from."""
    with contextlib.suppress(FileNotFoundError):
        stamp_file().unlink()
    print("building (log: %s)" % os.path.relpath(str(log), str(ROOT)))
    descriptor, waited = tempfile.mkstemp(prefix="journey-lock-waited-")
    os.close(descriptor)
    started = time.time()
    try:
        with open(str(log), "w") as out:
            code = sh(xcodebuild(sim, "build-for-testing"), stdout=out, stderr=subprocess.STDOUT,
                      env=dict(os.environ, MONACO_LOCK_WAITED=waited)).returncode
        queued = float(read_lock_waited(waited))
    finally:
        with contextlib.suppress(OSError):
            os.unlink(waited)
    add_phase("build_queue_s", queued)
    add_phase("build_s", time.time() - started - queued)
    if code != 0:
        raise JourneyError("the build failed, see %s" % log)
    DERIVED.mkdir(parents=True, exist_ok=True)
    stamp_file().write_text((current or build_stamp()) + "\n")


def new_run_id():
    """{QA.run}: a short id unique to one run, so a value a run writes never matches an earlier run's."""
    alphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
    return "".join(random.SystemRandom().choice(alphabet) for _ in range(6))


def write_run_accounts(accounts):
    """accounts.tsv as this run sees it: each actor's row holds the login the run gave that actor. Setup and
    truth scripts read it through QA_ACCOUNTS_FILE, so a doc actor remapped onto another login seeds that
    login's user. The name carries a hash of the rows, so runs with different logins never share a file."""
    header = next(line for line in (QA / "accounts.tsv").read_text().splitlines()
                  if line.strip() and not line.startswith("#")).split("\t")
    # A setup script also seeds as helper members the journey does not list (feed/browse seeds as B), so the
    # file keeps every login's own row and only the journey's actors take the login they hold.
    rows = dict(load_accounts(), **accounts)
    lines = ["\t".join(header)] + ["\t".join(row.get(column, "") for column in header)
                                    for _, row in sorted(rows.items())]
    text = "\n".join(lines) + "\n"
    OUT.mkdir(parents=True, exist_ok=True)
    path = OUT / ("accounts-%s.tsv" % hashlib.sha256(text.encode()).hexdigest()[:8])
    tmp = path.with_suffix(".tmp%d" % os.getpid())
    tmp.write_text(text)
    os.replace(str(tmp), str(path))
    return str(path)


def prepare_logins(journey, accounts, api_base_url):
    """Runs scripts/qa/ready-login.sh for each actor, so the login it holds opens the tab bar after sign-in."""
    env = dict(os.environ)
    env["QA_ACCOUNTS_FILE"] = write_run_accounts(accounts)
    env["MONACO_API_BASE_URL"] = api_base_url
    for actor in journey.actors:
        done = sh(["scripts/qa/ready-login.sh", actor], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        print(done.stdout.rstrip())
        if done.returncode != 0:
            raise JourneyError("could not prepare the login for actor %s" % actor)


def actor_environment(accounts, channel, run_id, prefix=""):
    env = {prefix + "MONACO_QA_JOURNEYS": "1", prefix + "MONACO_QA_CHANNEL": channel, prefix + "MONACO_QA_RUN": run_id}
    if os.environ.get("MONACO_QA_REFUND_ADDRESS"):
        env[prefix + "MONACO_QA_REFUND_ADDRESS"] = os.environ["MONACO_QA_REFUND_ADDRESS"]
    for actor, row in accounts.items():
        for field in ("phone", "email", "code", "name"):
            env["%sMONACO_QA_%s_%s" % (prefix, actor, field.upper())] = row[field]
    return env


def parse_steps(output, include_timings=False):
    """(total ms of finished steps, the step that began and never ended) from JOURNEYSTEP lines."""
    total, open_steps, timings = 0, [], []
    for line in output.splitlines():
        cells = line.split("\t")
        if len(cells) < 4 or cells[0] != "JOURNEYSTEP":
            continue
        if cells[1] == "begin":
            open_steps.append(cells[3])
        elif cells[1] == "end" and len(cells) >= 5:
            depth = len(open_steps) - 1
            ms = int(cells[4])
            timings.append((cells[3], ms, depth))
            if depth == 0:
                total += ms
            if cells[3] in open_steps:
                open_steps.pop(len(open_steps) - 1 - open_steps[::-1].index(cells[3]))
    # A step that wraps another (P1 signing out through S3) stays open with it: the innermost
    # open step is the one that failed.
    result = total, (open_steps[-1] if open_steps else "")
    return result + (timings,) if include_timings else result


def split_by_test(output):
    """{method: (verdict, seconds, its slice of the output)} from one xcodebuild test log."""
    tests = {}
    pattern = r"Test Case '-\[\S+ (\w+)\]' started\.(.*?)Test Case '-\[\S+ \1\]' (passed|failed|skipped) \((\d+\.\d+) seconds\)"
    for method, body, verdict, seconds in re.findall(pattern, output, re.S):
        tests[method] = (verdict, float(seconds), body)
    return tests


def split_by_scenario(output):
    """{scenario: (finished, ms, its slice of the output)} from a session test's JOURNEYSCENARIO lines."""
    spans, current, lines = {}, None, []
    for line in output.splitlines():
        cells = line.split("\t")
        if len(cells) >= 3 and cells[0] == "JOURNEYSCENARIO":
            if cells[1] == "begin":
                current, lines = cells[2], []
                spans[current] = (False, 0, "")
                continue
            if cells[1] == "end" and cells[2] == current and len(cells) >= 4:
                spans[current] = (True, int(cells[3]), "\n".join(lines))
                current = None
                continue
        if current:
            lines.append(line)
            spans[current] = (False, 0, "\n".join(lines))
    return spans


def switch_seconds(timings):
    """Seconds spent in the P1 steps (switching the signed-in actor) among (step, ms, depth) timings."""
    return sum(ms for step, ms, _ in timings if re.match(r"P1(\.|$)", step)) / 1000.0


def session_rows(scenarios, output, test, timed_out):
    """One row per scenario of a session test, each judged by its own steps.

    A scenario that began and ended passed. One that began and did not end failed at its innermost
    open step, or timed out. One after a failure never ran, because each scenario continues from the
    one before: it is SKIP. Returns (rows, step timing lines for steps.tsv).
    """
    verdict, _, body = split_by_test(output).get(test.split("/")[1], ("missing", 0.0, output))
    spans = split_by_scenario(body)
    rows, step_lines, stopped = [], [], ""
    for scenario in scenarios:
        result, seconds, steps_ms, failed_step, switched = "PASS", 0.0, 0, "", None
        if stopped:
            result, failed_step = "SKIP", "after %s" % stopped
        elif scenario in spans:
            finished, ms, part = spans[scenario]
            steps_ms, open_step, timings = parse_steps(part, include_timings=True)
            step_lines.extend("%s\t%s\t%d\t%d\n" % ((scenario,) + timing) for timing in timings)
            seconds = (ms if finished else steps_ms) / 1000.0
            switched = switch_seconds(timings)
            if not finished:
                result = "TIMEOUT" if timed_out else "FAIL"
                failed_step = open_step or (timed_out if timed_out else "outside a step")
        elif timed_out:
            result, failed_step = "TIMEOUT", timed_out
        elif verdict == "failed":
            result, failed_step = "FAIL", "before %s began" % scenario
        else:
            result, failed_step = "ERROR", "the test did not run %s (%s)" % (scenario, verdict)
        if result != "PASS" and not stopped:
            stopped = "%s %s" % (scenario, result)
        rows.append({"scenario": scenario, "result": result, "wall_s": "%.1f" % seconds,
                     "steps_ms": steps_ms, "failed_step": failed_step,
                     "switch_s": "" if switched is None else "%.1f" % switched})
    return rows, step_lines


def serve_setup(process, setup, folder, env, out, left):
    """Run `<journey>.setup.sh <scenario>` each time the session test asks for it, until the test ends.

    The test writes <folder>/<scenario>.request at the start of a scenario and waits for
    <folder>/<scenario>.done, which holds "ok" or why the setup failed. Returns (the scenarios whose
    setup failed, seconds spent in setup scripts).
    """
    failed, spent = [], 0.0
    while process.poll() is None:
        left()
        for request in sorted(folder.glob("*.request")):
            scenario = request.stem
            request.unlink()
            out.flush()
            started = time.time()
            try:
                code = sh([str(setup), scenario], env=env, stdout=out, stderr=subprocess.STDOUT,
                          timeout=left()).returncode
            except BudgetExpired:
                raise BudgetExpired(where="%s setup" % scenario)
            finally:
                spent += time.time() - started
            if code != 0:
                failed.append(scenario)
            answer = folder / (scenario + ".answer")
            answer.write_text("ok" if code == 0 else "exit %d, see %s" % (code, os.path.relpath(out.name, str(ROOT))))
            answer.rename(folder / (scenario + ".done"))
        time.sleep(0.2)
    return failed, spent


def run_session(journey, scenarios, sim, accounts, channel, run_dir, api_base_url, run_id, budget=None):
    """Run a journey's scenarios in order in one xcodebuild call: one app session on one simulator.

    The scenarios run through the last one asked for, since each continues from the one before.
    The test signs each actor in and out itself. With a setup script, the runner answers the
    test's request before each scenario. Returns (rows, wall seconds, where the budget ran out or None).
    """
    test = session_test(journey)
    last = max(scenarios, key=journey.scenarios.index)
    scenarios = journey.scenarios[:journey.scenarios.index(last) + 1]
    handoff = run_dir / "handoff.json"
    folder = run_dir / "setup"
    folder.mkdir(parents=True, exist_ok=True)
    for stale in folder.iterdir():
        stale.unlink()
    setup = journey.setup_script()
    left = budget.left if budget else (lambda: None)

    env = dict(os.environ)
    env.update(actor_environment(accounts, channel, run_id, prefix="TEST_RUNNER_"))
    env["TEST_RUNNER_MONACO_QA_HANDOFF"] = str(handoff)
    env["TEST_RUNNER_MONACO_QA_API_BASE_URL"] = api_base_url
    env["TEST_RUNNER_MONACO_QA_LAST_SCENARIO"] = last
    if os.environ.get("QA_API_LOG"):
        env["TEST_RUNNER_MONACO_QA_API_LOG"] = os.environ["QA_API_LOG"]
    setup_env = dict(os.environ)
    setup_env.update(actor_environment(accounts, channel, run_id))
    setup_env["QA_ACCOUNTS_FILE"] = write_run_accounts(accounts)
    setup_env["MONACO_QA_HANDOFF"] = str(handoff)
    setup_env["MONACO_QA_SIM_UDID"] = sim
    setup_env["MONACO_API_BASE_URL"] = setup_env["MONACO_QA_API_BASE_URL"] = api_base_url
    if setup:
        env["TEST_RUNNER_MONACO_QA_SETUP_DIR"] = str(folder)
    # A failed test otherwise waits up to 600 s for a sysdiagnose the journey log never reads.
    bundle = run_dir / "result.xcresult"
    shutil.rmtree(str(bundle), ignore_errors=True)
    args = xcodebuild(sim, "-only-testing:MonacoUITests/%s" % test, "-collect-test-diagnostics", "never",
                      "-resultBundlePath", str(bundle), "test-without-building")
    log, setup_log = run_dir / "xcuitest.log", run_dir / "setup.log"
    timed_out, failed_setup, spent = None, [], 0.0
    started = time.time()
    with open(str(log), "w") as out, open(str(setup_log), "w") as setup_out:
        process = subprocess.Popen(args, cwd=str(ROOT), universal_newlines=True, env=env, stdout=out,
                                   stderr=subprocess.STDOUT, start_new_session=True)
        try:
            if setup:
                failed_setup, spent = serve_setup(process, setup, folder, setup_env, setup_out, left)
            else:
                process.wait(timeout=left())
        except (BudgetExpired, subprocess.TimeoutExpired) as expired:
            kill_group(process)
            timed_out = getattr(expired, "where", "")
    wall = time.time() - started - spent
    output = log.read_text()
    if timed_out == "":
        begun = re.findall(r"^JOURNEYSCENARIO\tbegin\t(\S+)", output, re.M)
        timed_out = "%s test" % (begun[-1] if begun else scenarios[0])
    if failed_setup and timed_out is None:
        raise JourneyError("%s could not set up %s, see %s" % (
            os.path.relpath(str(setup), str(ROOT)), ", ".join(failed_setup), os.path.relpath(str(setup_log), str(ROOT))))
    rows, step_lines = session_rows(scenarios, output, test, timed_out)
    for row in rows:
        row["log"] = os.path.relpath(str(log), str(ROOT))
    (run_dir / "steps.tsv").write_text("".join(step_lines))
    export_evidence(run_dir, rows, output)
    add_phase("setup_s", spent)
    add_phase("switch_s", sum(float(row["switch_s"] or 0) for row in rows))
    return rows, "%.1f" % wall, timed_out



def failure_message(output):
    """The assertion message of the first `error:` line of an xcodebuild test log, or ''."""
    found = re.search(r": error: .*? : (.+)$", output, re.M)
    return found.group(1).strip() if found else ""


def failure_attachments(manifest):
    """(screenshot, hierarchy) file names a failure left, from the manifest.json of `xcresulttool export
    attachments`, which lists attachments newest first. The journey tests' own capture at the moment of the
    failure (named failure-screenshot and failure-hierarchy) wins, the newest one: a runtime warning such as
    SwiftUI's records an issue and a capture without failing the test, and the failure that ends the test comes
    last; then the newest one marked as belonging to a failure; then the newest one. '' when absent."""
    screenshots, hierarchies = [], []
    for test in manifest:
        for position, item in enumerate(test.get("attachments", [])):
            name = item.get("exportedFileName", "")
            label = item.get("suggestedHumanReadableName", "").lower()
            rank = 2 if label.startswith("failure-") else int(bool(item.get("isAssociatedWithFailure")))
            when = (item.get("timestamp", 0), -position)
            if "hierarchy" in label or "debug description" in label:
                hierarchies.append((rank, when, name))
            elif name.lower().endswith((".png", ".jpg", ".jpeg", ".heic")):
                screenshots.append((rank, when, name))

    def pick(items):
        if not items:
            return ""
        best = max(rank for rank, _, _ in items)
        ranked = [(when, name) for rank, when, name in items if rank == best]
        return max(ranked)[1]
    return pick(screenshots), pick(hierarchies)


def export_evidence(run_dir, rows, output):
    """Print the first failed row's step and message, and copy its screenshot and accessibility hierarchy out of
    result.xcresult as <run_dir>/<step>.png and <step>-hierarchy.txt. Best effort: a failed export is reported."""
    row = next((row for row in rows if row["result"] in ("FAIL", "ERROR")), None)
    if row is None:
        return
    step = row["failed_step"] if re.match(r"^[A-Z]\d+(\.\d+)*$", row["failed_step"]) else row["scenario"]
    print("  failed at %s: %s" % (step, failure_message(output) or "no assertion message in the log"))
    folder = run_dir / "attachments"
    try:
        shutil.rmtree(str(folder), ignore_errors=True)
        done = sh(["xcrun", "xcresulttool", "export", "attachments", "--path", str(run_dir / "result.xcresult"),
                   "--output-path", str(folder)], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=120)
        if done.returncode != 0:
            raise OSError("xcresulttool exited %d" % done.returncode)
        screenshot, hierarchy = failure_attachments(json.loads((folder / "manifest.json").read_text()))
        for name, target in ((screenshot, "%s%s" % (step, Path(screenshot).suffix)), (hierarchy, "%s-hierarchy.txt" % step)):
            if name:
                shutil.copyfile(str(folder / name), str(run_dir / target))
                print("  %s" % os.path.relpath(str(run_dir / target), str(ROOT)))
            else:
                print("  no %s attachment in the result bundle" % ("hierarchy" if target.endswith(".txt") else "screenshot"))
    except (OSError, ValueError, BudgetExpired) as error:
        print("  could not export the failure's screenshot and hierarchy: %s" % error)


def run_truth(journey, accounts, channel, run_id, handoff, budget=None, api_base_url=None):
    script = journey.truth_script()
    if not script:
        return "none"
    env = dict(os.environ)
    env.update(actor_environment(accounts, channel, run_id))
    env["QA_ACCOUNTS_FILE"] = write_run_accounts(accounts)
    env["MONACO_QA_HANDOFF"] = str(handoff)
    if api_base_url:
        env["MONACO_API_BASE_URL"] = env["MONACO_QA_API_BASE_URL"] = api_base_url
    try:
        with phase("truth_s"):
            return "ok" if sh([str(script)], env=env, timeout=budget.left() if budget else None).returncode == 0 else "fail"
    except BudgetExpired:
        return "timeout"


def upgrade_header():
    """Rows from before the phase columns are a prefix of today's: widen the header so new rows line up."""
    lines = RESULTS.read_text().split("\n", 1)
    header = lines[0].split("\t")
    if header != COLUMNS and header == COLUMNS[:len(header)]:
        RESULTS.write_text("\t".join(COLUMNS) + "\n" + (lines[1] if len(lines) > 1 else ""))


def record(journey, build_name, run_name, rows, summary, expected=None):
    """Append the scenario rows and the run's `*` row to results.tsv."""
    OUT.mkdir(parents=True, exist_ok=True)
    new_file = not RESULTS.exists()
    now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    if not new_file:
        upgrade_header()
    with open(str(RESULTS), "a") as out:
        if new_file:
            out.write("\t".join(COLUMNS) + "\n")
        for row in rows + [summary]:
            full = {"time": now, "journey": journey.id, "version": journey.version, "driver": DRIVER,
                    "build": build_name, "run": run_name,
                    "expected": (expected or {}).get(row["scenario"], "PASS")}
            full.update(row)
            out.write("\t".join(str(full.get(column, "")).replace("\t", " ") for column in COLUMNS) + "\n")


def run_once(journey, journeys, args, sim, accounts, build_name, run_name, scenarios, api_base_url, expected=None):
    run_dir = OUT / run_name
    run_dir.mkdir(parents=True, exist_ok=True)
    run_id = new_run_id()
    print("  {QA.run} is %s" % run_id)
    with run_lock(run_id):
        prune_qa_cabals(datetime.datetime.now(datetime.timezone.utc))
        budget = Budget(run_timeout(args, journey))
        rows, wall, timed_out = run_session(journey, scenarios, sim, accounts, args.channel, run_dir,
                                            api_base_url, run_id, budget)
        truth = run_truth(journey, accounts, args.channel, run_id, run_dir / "handoff.json", budget, api_base_url)
        if truth == "timeout" and not timed_out:
            timed_out = "* truth"
        if timed_out:
            print("%s timed out after %d s in %s" % (journey.id, budget.seconds, timed_out))
        for row in rows:
            row["truth"] = truth
        if expected is None:
            expected = classify_known(rows, journey.known)
        for row in rows:
            row["expected"] = expected.get(row["scenario"], "PASS")
        verdicts = [row["result"] for row in rows] + (["TIMEOUT"] if timed_out else [])
        overall = next((v for v in ("ERROR", "TIMEOUT", "FAIL") if v in verdicts), "PASS")
        summary = {"scenario": "*", "result": overall, "truth": truth, "wall_s": wall,
                   "steps_ms": sum(int(row.get("steps_ms") or 0) for row in rows) or ""}
        summary.update(take_phases())
        record(journey, build_name, run_name, rows, summary, expected)
        for row in rows:
            detail = (" at %s" if row["result"] != "SKIP" else " %s") % row["failed_step"] if row.get("failed_step") else ""
            if row["result"] == "KNOWN":
                detail += " (%s)" % ", ".join(journey.known[row["failed_step"]])
            timing = " %ss" % row["wall_s"] if row.get("wall_s") else ""
            print("  %s@%s %s %s%s%s" % (journey.id, journey.version, row["scenario"], row["result"], timing, detail))
        return rows, overall


def monacoctl():
    """The built bin/monacoctl, or go run of the source when it is not built."""
    if (ROOT / "bin" / "monacoctl").exists():
        return ["bin/monacoctl"]
    return ["go", "-C", "apps/backend", "run", "./cmd/monacoctl"]


def with_local_env(args):
    result = sh(["scripts/with-local-env.sh"] + args, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    return result.stdout.strip() if result.returncode == 0 else ""


def actor_user_id(row):
    """The actor's Monaco user id in the local database, or '' before the actor's first sign-in."""
    privy_user_id = row.get("privy_user_id", "")
    if not re.match(r"^did:privy:[a-z0-9]+$", privy_user_id):
        return ""
    query = "SELECT id FROM users WHERE privy_user_id = '%s'" % privy_user_id
    return with_local_env(["apps/mobile/qa/journeys/psql.sh", "-tAc", query])


def funding_notice(journey, accounts, user_id=actor_user_id):
    """What the person running a money journey must have sent before it starts, or '' for other journeys.
    Each actor is funded from the QA pot with monacoctl qa fund, or from the Phantom agent wallet."""
    if not journey.funds:
        return ""
    lines = ["this journey moves real USDC. Before it starts, fund each actor from one of the two QA wallets "
             "(docs/journeys/README.md, Journeys that move money):"]
    for actor, amount in sorted(journey.funds.items()):
        user = user_id(accounts.get(actor, {})) or "<%s's user id, after its first sign-in>" % actor
        lines.append("  actor %s, %s USDC: scripts/with-local-env.sh bin/monacoctl qa fund --user %s --usdc %s, "
                     "or send %s USDC from the Phantom agent wallet to %s's deposit address"
                     % (actor, amount, user, amount, amount, actor))
    return "\n".join(lines)


def actor_balance(actor, accounts, api_base_url):
    """(user id, available micros) of an actor from GET /v1/me/balance on the run's backend, the number the app
    shows as cash. (user id, None) when the backend does not answer; ("", None) before the actor's first sign-in."""
    user = actor_user_id(accounts.get(actor, {}))
    if not user:
        return "", None
    token = with_local_env(monacoctl() + ["dev", "token", "--user", user, "--ttl", "1h"])
    try:
        request = urllib.request.Request(api_base_url + "/v1/me/balance", headers={"Authorization": "Bearer " + token})
        with urllib.request.urlopen(request, timeout=30) as response:
            return user, int(json.load(response)["available_micros"])
    except (OSError, ValueError, KeyError):
        return user, None


def handle_check(journey, accounts, channel, run_dir):
    """The setup script's own --check-handle answer: '' when the journey's handle is free to take, else why not."""
    script = journey.setup_script()
    if not script:
        return "%s has no setup script to answer --check-handle" % journey.id
    env = dict(os.environ)
    env.update(actor_environment(accounts, channel, new_run_id()))
    env["QA_ACCOUNTS_FILE"] = write_run_accounts(accounts)
    env["MONACO_QA_HANDOFF"] = str(run_dir / "handoff.json")
    done = sh([str(script), "--check-handle"], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    return "" if done.returncode == 0 else (done.stdout or "").strip() or "--check-handle exited %d" % done.returncode


def check_preconditions(journey, accounts, api_base_url, balance=None, handle=None, channel="sms",
                        run_dir=None):
    """What must be fixed before the build starts, one line each with the command that fixes it.

    balance: cash per actor, read from the backend. photos: the fixture file exists, and the setup script
    adds it to the simulator with qa_add_photo (a Photos count is not cheap to read). fresh_handle: the
    setup script's --check-handle."""
    balance, handle = balance or actor_balance, handle or handle_check
    problems = []
    for actor, usdc in sorted(journey.balance_needs().items()):
        user, micros = balance(actor, accounts, api_base_url)
        if micros is not None and micros >= usdc * 1000000:
            continue
        have = "unknown" if micros is None else "$%.2f" % (micros / 1e6)
        problems.append("%s's cash is %s, under the $%d %s needs: run scripts/qa/monacoctl.sh qa fund --user %s --usdc %d"
                        % (actor, have, usdc, journey.id, user or "<%s's user id, after its first sign-in>" % actor, usdc))
    if journey.preconditions.get("photos") and not (QA / "fixtures" / PHOTO_FIXTURE).is_file():
        problems.append("the photo fixture is missing: run git checkout -- apps/mobile/qa/journeys/fixtures/%s" % PHOTO_FIXTURE)
    if journey.preconditions.get("fresh_handle") == "true":
        why = handle(journey, accounts, channel, run_dir or OUT)
        if why:
            problems.append("the handle %s needs is taken: %s" % (journey.id, why))
    return problems


def setup_needed(journey, problems):
    """Print what to fix, record a SETUP run and give its exit code."""
    for problem in problems:
        print("SETUP %s: %s" % (journey.id, problem))
    record(journey, "-", "%s-%s-setup" % (stamp(), journey.id.replace("/", "-")), [],
           {"scenario": "*", "result": "SETUP", "failed_step": problems[0]})
    return EXIT_CODES["SETUP"]


def refund_address():
    """{QA.refund_address}: where a money journey sends what is left. An exported MONACO_QA_REFUND_ADDRESS
    (the Phantom agent wallet) wins; otherwise it is the QA pot's address from monacoctl qa pot --address."""
    address = os.environ.get("MONACO_QA_REFUND_ADDRESS") or with_local_env(monacoctl() + ["qa", "pot", "--address"])
    if not address:
        raise JourneyError("this journey moves real USDC and has no refund address: put QA_POT_PRIVATE_KEY in "
                           "~/.config/monaco/local.env so monacoctl qa pot --address works, or export MONACO_QA_REFUND_ADDRESS, the Phantom "
                           "agent wallet's address (docs/journeys/README.md)")
    os.environ["MONACO_QA_REFUND_ADDRESS"] = address
    return address


def funding_refund(journey, accounts):
    """(notice, refund address) for a funds journey, shared by the run and mutants paths. Resolving the
    address exports MONACO_QA_REFUND_ADDRESS, which actor_environment passes to the test and the setup."""
    funding = funding_notice(journey, accounts)
    return funding, refund_address() if funding else ""


def stamp():
    return datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")


def pick(journeys, journey_id):
    if journey_id not in journeys:
        raise JourneyError("no journey %r. Known: %s" % (journey_id, ", ".join(sorted(journeys))))
    return journeys[journey_id]


# ---------------------------------------------------------------- setup inserts

CONSTRAINT_WORDS = {"primary", "constraint", "unique", "check", "foreign", "exclude", "like"}


def split_top_level(text):
    """Split on commas that sit outside parentheses."""
    parts, depth, start = [], 0, 0
    for i, char in enumerate(text):
        if char == "(":
            depth += 1
        elif char == ")":
            depth -= 1
        elif char == "," and depth == 0:
            parts.append(text[start:i])
            start = i + 1
    parts.append(text[start:])
    return [part.strip() for part in parts if part.strip()]


def column_state(definition):
    """Whether a column is NOT NULL and whether the database fills it when an INSERT omits it."""
    low = definition.lower()
    return {
        "not_null": bool(re.search(r"not null|primary\s+key", low)),
        "filled": bool(re.search(r"\bdefault\b|\bgenerated\b|serial", low)),
    }


def required_columns(migrations):
    """Table -> columns an INSERT must name, after replaying the migrations in filename order."""
    tables = {}
    for path in sorted(migrations.glob("*.sql")):
        text = re.sub(r"--[^\n]*", "", path.read_text())
        for statement in text.split(";"):
            statement = " ".join(statement.split())
            create = re.match(r"CREATE TABLE (\w+) \((.*)\)$", statement, re.I)
            alter = re.match(r"ALTER TABLE (\w+) (.*)$", statement, re.I)
            if create:
                columns = {}
                for item in split_top_level(create.group(2)):
                    name, _, rest = item.partition(" ")
                    if name.lower() not in CONSTRAINT_WORDS:
                        columns[name] = column_state(rest)
                    primary = re.match(r"(?:CONSTRAINT \w+ )?PRIMARY KEY \(([^)]*)\)", item, re.I)
                    for key in primary.group(1).split(",") if primary else []:
                        columns[key.strip()]["not_null"] = True
                tables[create.group(1)] = columns
            elif alter and alter.group(1) in tables:
                columns = tables[alter.group(1)]
                for clause in split_top_level(alter.group(2)):
                    add = re.match(r"ADD COLUMN (?:IF NOT EXISTS )?(\w+) (.*)$", clause, re.I)
                    drop = re.match(r"DROP COLUMN (?:IF EXISTS )?(\w+)", clause, re.I)
                    change = re.match(r"ALTER COLUMN (\w+) (SET|DROP) (NOT NULL|DEFAULT)", clause, re.I)
                    if add:
                        columns[add.group(1)] = column_state(add.group(2))
                    elif drop:
                        columns.pop(drop.group(1), None)
                    elif change and change.group(1) in columns:
                        column = columns[change.group(1)]
                        verb, what = change.group(2).upper(), change.group(3).upper()
                        if what == "NOT NULL":
                            column["not_null"] = verb == "SET"
                        else:
                            column["filled"] = verb == "SET"
    return tables


def check_setup_inserts(root=None):
    """Problems for journey scripts whose INSERT column list omits a NOT NULL column with no default."""
    root = root or ROOT
    tables = required_columns(root / "apps" / "backend" / "migrations")
    problems = []
    scripts = sorted((root / "apps" / "mobile" / "qa" / "journeys").rglob("*.sh"))
    for script in scripts:
        if not script.name.endswith((".setup.sh", ".truth.sh")):
            continue
        for table, listed in re.findall(r"INSERT\s+INTO\s+(\w+)\s*\(([^)]*)\)", script.read_text(), re.I):
            named = {name.strip().strip('"') for name in listed.split(",")}
            for column, state in tables.get(table, {}).items():
                if state["not_null"] and not state["filled"] and column not in named:
                    problems.append("%s: INSERT INTO %s omits required column %s (NOT NULL, no default)" % (
                        script.relative_to(root), table, column))
    return problems


# ---------------------------------------------------------------- identifier targets

ID_SOURCES = ("apps/mobile/Monaco", "packages/mobile-core/Sources")
ID_SHAPE = re.compile(r"^[a-z0-9]+(-[a-z0-9]+)*-?$")
PLACEHOLDER = re.compile(r"<[^<>`]*>|\{[^{}`]*\}")
STRING_LITERAL = re.compile(r'"((?:[^"\\]|\\.)*)"')
# A literal handed to something named identifier, id or prefix: a parameter label, a constant or a computed property.
NAMED_LITERAL = re.compile(
    r'(?i)((?:identifier|id|prefix)\w*)\s*(?::\s*String\s*)?(?:[:=]|\{)\s*(?:\{\s*)?(?:return\s+)?"((?:[^"\\]|\\.)*)"')
NAMED_CLOSURE = re.compile(r"(?i)(?:identifier|id|prefix)\w*\s*:\s*\{([^{}]*)\}")
ID_LITERAL = re.compile(r'"([a-z0-9][a-z0-9-]*(?:\\\([^"]*)?)"')
SWIFT_TARGET = re.compile(
    r"""(?:\belement\(\s*|\b\w+\[\s*)"((?:[^"\\]|\\.)*)"|identifier\s+BEGINSWITH\s+'([^']*)'""")


class AppIds:
    """The identifiers the app sets: exact ids, prefixes of interpolated ids and composed patterns."""

    def __init__(self):
        self.exact = set()
        self.prefixes = set()
        self.patterns = []

    def add_literal(self, literal):
        head, interpolated, _ = literal.partition("\\(")
        if not head:
            return
        (self.prefixes if interpolated else self.exact).add(head)

    def everything(self):
        return sorted(self.exact | self.prefixes | {pattern for pattern, _ in self.patterns})

    def covers(self, target, is_prefix):
        if any(regex.match(target) for _, regex in self.patterns):
            return True
        if not is_prefix:
            return target in self.exact or any(target.startswith(p) for p in self.prefixes)
        return (any(i.startswith(target) for i in self.exact)
                or any(p.startswith(target) or target.startswith(p) for p in self.prefixes))


def call_arguments(text):
    """The argument text of every `accessibilityIdentifier(` call in a Swift source."""
    for found in re.finditer(r"accessibilityIdentifier\(", text):
        depth, quoted, start, i = 1, False, found.end(), found.end()
        while i < len(text) and depth:
            char = text[i]
            if char == "\\" and quoted:
                i += 1
            elif char == '"':
                quoted = not quoted
            elif not quoted:
                depth += {"(": 1, ")": -1}.get(char, 0)
            i += 1
        yield text[start:i - 1].strip()


def literal_arguments(argument):
    """The literals of an argument that is one string or a choice between strings, else None."""
    if re.fullmatch(r'"(?:[^"\\]|\\.)*"', argument):
        return [argument[1:-1]]
    choice = re.fullmatch(r'[^"?]*\?\s*("(?:[^"\\]|\\.)*")\s*:\s*("(?:[^"\\]|\\.)*")', argument)
    return [choice.group(1)[1:-1], choice.group(2)[1:-1]] if choice else None


def pattern_regex(pattern):
    """A composed id as a regex: <…> and {…} match any id text. It matches the start of an id."""
    parts = PLACEHOLDER.split(pattern)
    return re.compile("[a-z0-9-]*".join(re.escape(part) for part in parts))


def file_ids(ids, text):
    """Add the identifiers one Swift source sets to `ids`. True when it builds an id argument at run time."""
    for label, literal in NAMED_LITERAL.findall(text):
        if literal and ID_SHAPE.match(literal.partition("\\(")[0]):
            ids.add_literal(literal)
    for body in NAMED_CLOSURE.findall(text):
        for literal in STRING_LITERAL.findall(body):
            if ID_SHAPE.match(literal.partition("\\(")[0]):
                ids.add_literal(literal)
    composing = False
    for argument in call_arguments(text):
        literals = literal_arguments(argument)
        if literals is None or any(literal.startswith("\\(") for literal in literals):
            composing = True
            for literal in ID_LITERAL.findall(text):
                if "-" in literal:
                    ids.add_literal(literal)
        else:
            for literal in literals:
                ids.add_literal(literal)
    return composing


def composed_rows():
    """[(pattern, file)] from ids-composed.tsv, without its header."""
    composed = QA / "ids-composed.tsv"
    if not composed.is_file():
        return []
    rows = [line.split("\t") for line in composed.read_text().splitlines()
            if line.strip() and not line.startswith("#")]
    return [tuple((row + ["", ""])[:2]) for row in rows[1:]]


def load_app_ids():
    """(AppIds, problems): the ids in the app sources and the rows of ids-composed.tsv."""
    ids, problems, composing, every = AppIds(), [], {}, []
    for source in ID_SOURCES:
        for path in sorted((ROOT / source).rglob("*.swift")):
            text = path.read_text()
            every.append(text)
            if file_ids(ids, text):
                composing[path] = text
    if (QA / "ids-composed.tsv").is_file():
        name = os.path.relpath(str(QA / "ids-composed.tsv"), str(ROOT))
        for pattern, file in composed_rows():
            path = ROOT / file
            if path not in composing:
                problems.append("%s: %r names %s, which has no accessibilityIdentifier( call that builds its argument at run time"
                                % (name, pattern, file))
            elif any(part.strip("-") and not any(part.strip("-") in text for text in every)
                     for part in PLACEHOLDER.split(pattern)):
                problems.append("%s: %r matches nothing: its fixed text is in no Swift file of the app" % (name, pattern))
            else:
                ids.patterns.append((pattern, pattern_regex(pattern)))
    return ids, problems


ABSENT = re.compile(r"^[^`]{0,12}(?:does not (?:exist|show)|is gone|is not there|not show)")
ABSENT_BEFORE = re.compile(r"\b(?:no|neither|without)\b[^`,.;]{0,40}$", re.I)
ABSENT_ROW = re.compile(r"^\s*(?:Neither|None of)\b")
SWIFT_ABSENT = re.compile(r"XCTAssertFalse\(|NonExistence|doesNotExist|\.exists\s*==\s*false")


def doc_targets(journey):
    """[(step, target, is_prefix, as written)] for each backticked id the step tables say must exist.

    Only the Target, Input and Expect columns count, and a token followed by "does not exist" is a
    thing that must be absent, not a target.
    """
    found, columns = [], []
    for line in journey.text.splitlines():
        if line.startswith("| Step |"):
            columns = [cell.strip() for cell in line.strip().strip("|").split("|")]
            continue
        row = re.match(r"\| (S\d+\.\d+) \|(.*)", line)
        if not row:
            continue
        cells = [row.group(1)] + row.group(2).rstrip().rstrip("|").split("|")
        text = "|".join(cell for name, cell in zip(columns, cells) if name in ("Target", "Input", "Expect"))
        absent_row = any(ABSENT_ROW.match(cell) for name, cell in zip(columns, cells) if name == "Expect")
        for token in re.finditer(r"`([^`]+)`", text):
            head = PLACEHOLDER.split(token.group(1), 1)[0]
            is_prefix = head != token.group(1)
            if absent_row or ABSENT.match(text[token.end():]) or ABSENT_BEFORE.search(text[:token.start()]):
                continue
            if ID_SHAPE.match(head) and head[0].isalpha() and "-" in head and (not is_prefix or head.endswith("-")):
                found.append((row.group(1), head, is_prefix, token.group(1)))
    return found


STEP_MARK = re.compile(r'"(S\d+\.\d+)|\bS\.s(\d+)p(\d+)')


def step_marks(lines):
    """[(line, step)] for each line naming a step, as "S1.2" or as the generated S.s1p2."""
    marks = []
    for number, line in enumerate(lines, 1):
        found = STEP_MARK.search(line)
        if found:
            marks.append((number, found.group(1) or "S%s.%s" % (found.group(2), found.group(3))))
    return marks


def swift_targets(path):
    """[(line, step, target, is_prefix)] for each id a journey test looks up.

    The step is the last one named above the line, or the first one below it in a helper above all steps.
    """
    lines = path.read_text().splitlines()
    steps = step_marks(lines)
    result = []
    for number, line in enumerate(lines, 1):
        if SWIFT_ABSENT.search(line):
            continue
        for exact, prefix in SWIFT_TARGET.findall(line):
            literal = exact or prefix
            target, interpolated, _ = literal.partition("\\(")
            if not target or not ID_SHAPE.match(target):
                continue
            before = [step for at, step in steps if at <= number]
            step = before[-1] if before else (steps[0][1] if steps else None)
            result.append((number, step, target, bool(prefix) or bool(interpolated) or target.endswith("-")))
    return result


def closest(target, candidates, count=3):
    import difflib
    scored = sorted(candidates, key=lambda c: (-difflib.SequenceMatcher(None, target, c).ratio(), c))
    return scored[:count]


def check_targets(journeys):
    """(errors, warnings, count): each journey target the app sets nowhere."""
    ids, errors = load_app_ids()
    warnings, count, everything = [], 0, ids.everything()
    seen = set()

    def miss(where, step, journey, target, shown):
        message = "%s: target %s is set nowhere in apps/mobile/Monaco (closest: %s)" % (
            where, shown, ", ".join(closest(target, everything)))
        tickets = journey.known.get(step)
        if tickets:
            warnings.append("%s [known failure %s]" % (message, " ".join(tickets)))
        else:
            errors.append(message)

    for journey in journeys.values():
        doc = os.path.relpath(str(journey.path), str(ROOT))
        for step, target, is_prefix, shown in doc_targets(journey):
            count += 1
            if not ids.covers(target, is_prefix):
                miss("%s %s" % (doc, step), step, journey, target, shown)
        for path in journey.driver_files():
            if not path.is_file():
                continue
            name = os.path.relpath(str(path), str(ROOT))
            for number, step, target, is_prefix in swift_targets(path):
                count += 1
                if not ids.covers(target, is_prefix) and (name, target) not in seen:
                    seen.add((name, target))
                    where = "%s:%d" % (name, number) + (" (after step %s in %s)" % (step, journey.id) if step else "")
                    miss(where, step, journey, target, target)
    return errors, warnings, count


# ---------------------------------------------------------------- expected copy

COPY_HELPER = re.compile(
    r"waitForText|waitForLabel|waitForToast|expectToast|expectText|expectLabel|staticTexts\[|label\s+(?:CONTAINS|BEGINSWITH)")
COPY_BREAK = re.compile(PLACEHOLDER.pattern + r"|[→≈]|[$£€]?\d[\d,.]*%?|…")
STEP_PREFIX = re.compile(r"^S\d+\.\d+\b")
PREDICATE_TEXT = re.compile(r"(?:CONTAINS|BEGINSWITH)\s+'([^']*)'")
PREDICATE_WORD = re.compile(r"\b(?:CONTAINS|BEGINSWITH)\b")
QUOTED = re.compile(r'"([^"]+)"')


HOLE = r"(?:[^.!?]|[.,](?=\d))*?"


def plain(text):
    """Text as shown: Swift unicode escapes resolved and curly quotes straightened."""
    text = re.sub(r"\\u\{([0-9a-fA-F]+)\}", lambda m: chr(int(m.group(1), 16)), text)
    return text.replace("\u2019", "'").replace("\u2018", "'").replace("\u201c", '"').replace("\u201d", '"')


class AppCopy:
    """Every string the app can show: whole literals, and the ordered fixed parts of interpolated ones."""

    def __init__(self):
        self.whole = []      # (text, file, line)
        self.parts = []      # (parts, file, line)
        self.blob = ""

    def add(self, literal, where):
        literal = plain(literal)
        if "\\(" not in literal:
            if literal.strip():
                self.whole.append((literal, where))
            return
        parts, depth, current, i = [], 0, "", 0
        while i < len(literal):
            if literal.startswith("\\(", i):
                depth, i = depth + 1, i + 2
                if depth == 1:
                    parts.append(current)
                    current = ""
                continue
            char = literal[i]
            if depth:
                depth += {"(": 1, ")": -1}.get(char, 0)
            else:
                current += char
            i += 1
        parts.append(current)
        if sum(len(part) for part in parts) >= 5:
            self.parts.append((parts, where))

    def finish(self):
        self.blob = "\n".join(text for text, _ in self.whole).lower()
        self.regexes = [(re.compile(HOLE.join(re.escape(p) for p in parts), re.I), len(parts[0].strip()) >= 3, where)
                        for parts, where in self.parts]

    def produces(self, quote):
        quote = plain(quote)
        segments = [s.strip().lower() for s in COPY_BREAK.split(quote) if re.search(r"[^\W\d_]|[^\x00-\x7f]", s)]
        if not segments:
            return True
        if re.search("[^\n]*".join(re.escape(s) for s in segments), self.blob):
            return True
        return any((regex.search(quote) if anchored else regex.match(quote)) for regex, anchored, _ in self.regexes)

    def nearest(self, quote):
        import difflib
        texts = {}
        for text, where in self.whole:
            texts.setdefault(text, where)
        matcher, best, found = difflib.SequenceMatcher(None, autojunk=False), 0.0, ""
        matcher.set_seq2(quote)
        for text in texts:
            matcher.set_seq1(text)
            if matcher.real_quick_ratio() > best and matcher.quick_ratio() > best:
                ratio = matcher.ratio()
                if ratio > best:
                    best, found = ratio, text
        return (found, texts[found]) if found else ("", "")


def load_app_copy():
    copy = AppCopy()
    for source in ID_SOURCES:
        for path in sorted((ROOT / source).rglob("*.swift")):
            name = os.path.basename(str(path))
            if "/Gallery/" in str(path) or "Sample" in name:
                continue
            for number, line in enumerate(path.read_text().splitlines(), 1):
                if line.lstrip().startswith("//"):
                    continue
                for literal in STRING_LITERAL.findall(line):
                    copy.add(literal, "%s:%d" % (name, number))
    copy.finish()
    return copy


def load_runtime_copy():
    """[regex] for each row of copy-runtime.tsv: copy that only the backend or a setup makes."""
    path = QA / "copy-runtime.tsv"
    if not path.is_file():
        return []
    rows = [line.split("\t") for line in path.read_text().splitlines() if line.strip() and not line.startswith("#")]
    return [re.compile(".*".join(re.escape(p) for p in PLACEHOLDER.split(row[0])), re.S) for row in rows[1:] if row[0]]


def doc_quotes(journey):
    """[(step, quote)] for each double-quoted span in the Expect cell of a step row."""
    found, columns = [], []
    for line in journey.path.read_text().splitlines():
        if line.startswith("| Step |"):
            columns = [cell.strip() for cell in line.strip().strip("|").split("|")]
            continue
        row = re.match(r"\| (S\d+\.\d+) \|(.*)", line)
        if not row:
            continue
        cells = [row.group(1)] + row.group(2).rstrip().rstrip("|").split("|")
        text = "|".join(cell for name, cell in zip(columns, cells) if name == "Expect")
        found.extend((row.group(1), quote) for quote in QUOTED.findall(text))
    return found


def swift_copy(path):
    """[(line, step, text)] for each fixed literal a journey test passes to a copy assertion."""
    lines = path.read_text().splitlines()
    steps = step_marks(lines)
    result = []
    for number, line in enumerate(lines, 1):
        if line.lstrip().startswith("//") or not COPY_HELPER.search(line) or re.search(r"\bfunc\b", line):
            continue
        for literal in STRING_LITERAL.findall(line) + PREDICATE_TEXT.findall(line):
            literal = plain(literal)
            if "\\(" in literal or not literal.strip() or STEP_PREFIX.match(literal) or ID_SHAPE.match(literal) or "%@" in literal:
                continue
            if PREDICATE_WORD.search(literal):
                continue
            before = [step for at, step in steps if at <= number]
            result.append((number, before[-1] if before else (steps[0][1] if steps else None), literal))
    return result


def quote_regex(quote):
    return re.compile(".*".join(re.escape(part) for part in PLACEHOLDER.split(quote)), re.S)


def check_copy(journeys):
    """(errors, warnings, count): doc quotes the app cannot show, and test copy the doc does not quote."""
    copy, runtime = load_app_copy(), load_runtime_copy()
    errors, warnings, count = [], [], 0

    def report(journey, step, message):
        tickets = journey.known.get(step)
        if tickets:
            warnings.append("%s [known failure %s]" % (message, " ".join(tickets)))
        else:
            errors.append(message)

    for journey in journeys.values():
        doc = os.path.relpath(str(journey.path), str(ROOT))
        quotes = doc_quotes(journey)
        for step, quote in quotes:
            count += 1
            if copy.produces(quote) or any(regex.fullmatch(quote) for regex in runtime):
                continue
            nearest, where = copy.nearest(quote)
            report(journey, step, '%s %s: "%s" is not app copy (closest: "%s", %s)' % (doc, step, quote, nearest, where))
        seen = set()
        for path in journey.driver_files():
            if not path.is_file():
                continue
            name = os.path.relpath(str(path), str(ROOT))
            for number, step, text in swift_copy(path):
                count += 1
                if (name, step, text) in seen:
                    continue
                seen.add((name, step, text))
                if any(text in quote or quote_regex(quote).fullmatch(text) for at, quote in quotes if at == step):
                    continue
                report(journey, step, '%s:%d %s: "%s" is not in %s %s' % (name, number, step, text, doc, step))
    return errors, warnings, count


# ---------------------------------------------------------------- generated steps

GENERATED_DIR = "apps/mobile/MonacoUITests/Journeys/Generated"
DEFAULT_STEP_SECONDS = 15
WITHIN_SECONDS = re.compile(r"\bwithin (\d+(?:\.\d+)?) s\b", re.I)
NAME_LIMIT = 60
SWIFT_LINE_LIMIT = 120


def step_rows(journey):
    """[{step, action, target, expect}] for each step row of a doc, in order."""
    rows, columns = [], []
    for line in journey.path.read_text().splitlines():
        if line.startswith("| Step |"):
            columns = [cell.strip() for cell in line.strip().strip("|").split("|")]
            continue
        row = re.match(r"\| (S\d+\.\d+) \|(.*)", line)
        if not row:
            continue
        cells = [row.group(1)] + [cell.strip() for cell in row.group(2).rstrip().rstrip("|").split("|")]
        named = dict(zip(columns, cells))
        rows.append({
            "step": row.group(1),
            "actor": named.get("Actor") or (journey.actors[0] if journey.actors else "A"),
            "action": named.get("Action", ""),
            "target": named.get("Target", ""),
            "expect": named.get("Expect", ""),
        })
    return rows


def step_table_text(text):
    return [line.strip() for line in text.splitlines() if re.match(r"\| S\d+\.\d+ \|", line)]


def steps_type(journey):
    """The X of the doc's first xcuitest file, <X>Journey.swift."""
    for name in journey.xcuitest:
        found = re.fullmatch(r"(\w+)Journey\.swift", Path(name).name)
        if found:
            return found.group(1)
    raise JourneyError("%s lists no <Name>Journey.swift under xcuitest, so gen has no type name" % journey.id)


def generated_path(journey):
    return ROOT / GENERATED_DIR / ("%sJourneySteps.swift" % steps_type(journey))


def swift_string(text):
    return '"%s"' % text.replace("\\", "\\\\").replace('"', '\\"')


def step_name(row):
    words = re.sub(r"[`\"]", "", "%s %s" % (row["action"].split(",")[0], row["target"])).split()
    name = ""
    for word in words:
        if len(name) + len(word) + 1 > NAME_LIMIT:
            break
        name = (name + " " + word).strip()
    return name or row["step"]


def step_seconds(expect):
    found = WITHIN_SECONDS.search(expect)
    if not found:
        return DEFAULT_STEP_SECONDS
    value = float(found.group(1))
    return int(value) if value == int(value) else value


def swift_step(row, indent="    "):
    quotes = QUOTED.findall(row["expect"])
    name = "s" + row["step"][1:].replace(".", "p")
    head = "%sstatic let %s = JourneyStep(" % (indent, name)
    fields = [
        "id: " + swift_string(row["step"]),
        "name: " + swift_string(step_name(row)),
        "actor: " + swift_string(row["actor"]),
        "seconds: %s" % step_seconds(row["expect"]),
    ]
    copy = "copy: [%s]" % ", ".join(swift_string(q) for q in quotes)
    one = head + ", ".join(fields + [copy]) + ")"
    if len(one) <= SWIFT_LINE_LIMIT:
        return one
    inner = indent + "    "
    lines = [head] + [inner + field + "," for field in fields]
    if len(inner + copy) <= SWIFT_LINE_LIMIT:
        lines.append(inner + copy)
    else:
        lines.append(inner + "copy: [")
        lines.extend(inner + "    " + swift_string(q) + "," for q in quotes)
        lines.append(inner + "]")
    lines.append(indent + ")")
    return "\n".join(lines)


def render_steps(journey):
    """The Swift enum for a doc: its stamp and one JourneyStep per step row."""
    lines = [
        "enum %sJourneySteps {" % steps_type(journey),
        "    static let id = %s" % swift_string(journey.id),
        "    static let version = %s" % journey.version,
        "",
    ]
    for row in step_rows(journey):
        lines.append(swift_step(row))
    lines.append("}")
    return "\n".join(lines) + "\n"


def stale_generated(journeys):
    """['path: message'] for each generated steps file that gen would write differently."""
    problems = []
    for journey in journeys.values():
        try:
            path = generated_path(journey)
        except JourneyError:
            continue
        if path.is_file() and path.read_text() != render_steps(journey):
            problems.append("%s: stale: run `scripts/qa/journey.py gen %s`" % (os.path.relpath(str(path), str(ROOT)), journey.id))
    return problems


def git_base_text(relative, root=ROOT):
    """The file at the merge base of HEAD and origin/staging, or None when the ref or the file is missing.

    The merge base, not the staging tip, so a bump that lands on staging mid-check does not fail older branches."""
    base = subprocess.run(["git", "merge-base", "HEAD", "origin/staging"], cwd=str(root), capture_output=True, text=True)
    if base.returncode != 0:
        return None
    result = subprocess.run(["git", "show", base.stdout.strip() + ":" + relative], cwd=str(root), capture_output=True, text=True)
    return result.stdout if result.returncode == 0 else None


def unbumped_versions(journeys, base_text=git_base_text):
    """['path: message'] for each doc whose step tables changed against the base with no higher version."""
    problems = []
    for journey in journeys.values():
        relative = os.path.relpath(str(journey.path), str(ROOT))
        base = base_text(relative)
        if base is None:
            continue
        try:
            base_meta, _ = parse_front_matter(base)
        except JourneyError:
            continue
        base_version = base_meta.get("version")
        if not isinstance(base_version, int) or not isinstance(journey.version, int):
            continue
        if step_table_text(base) != step_table_text(journey.path.read_text()) and journey.version <= base_version:
            problems.append("%s: the step tables changed against the merge base with origin/staging but version is still %s: bump it above %s"
                            % (relative, journey.version, base_version))
    return problems


def cmd_gen(args):
    journeys = load_journeys()
    picked = [pick(journeys, name) for name in args.journey] if args.journey else list(journeys.values())
    for journey in picked:
        try:
            path = generated_path(journey)
        except JourneyError:
            if args.journey:
                raise
            continue
        text = render_steps(journey)
        if not path.is_file() and not args.journey:
            continue
        if not path.is_file() or path.read_text() != text:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text)
            print("wrote " + os.path.relpath(str(path), str(ROOT)))
    return 0


# ---------------------------------------------------------------- commands


def cmd_check(args):
    journeys = load_journeys()
    problems = check_journeys(journeys, load_accounts(), git_apply_check, git_base_text)
    problems.extend(check_setup_inserts())
    problems.extend(check_setup_monacoctl())
    misses, warnings, targets = check_targets(journeys)
    problems.extend(misses)
    copy_misses, copy_warnings, quotes = check_copy(journeys)
    problems.extend(copy_misses)
    warnings.extend(copy_warnings)
    for warning in warnings:
        print("warning: " + warning)
    for problem in problems:
        print(problem)
    if problems:
        return 1
    print("%d journey%s checked: docs and tests agree; %d identifier targets and %d copy strings checked" % (
        len(journeys), "" if len(journeys) == 1 else "s", targets, quotes))
    return 0


def tsv_rows(path):
    lines = [line.split("\t") for line in path.read_text().splitlines() if line.strip()]
    if not lines:
        return []
    return [dict(zip(lines[0], cells)) for cells in lines[1:]]


def cmd_coverage(args):
    backend = ROOT / "packages" / "flows" / "backend"
    app = ROOT / "packages" / "flows" / "app"
    journeys = load_journeys()
    print("| ID | Flow | Backend | App | Journeys |")
    print("| --- | --- | --- | --- | --- |")
    uncovered = []
    for path in sorted(backend.glob("*.tsv")):
        rows = tsv_rows(path)
        if not rows:
            continue
        row = rows[0]
        flow_id = row.get("id", path.stem)
        app_rows = tsv_rows(app / (flow_id + ".tsv")) if (app / (flow_id + ".tsv")).exists() else []
        app_status = app_rows[0].get("status", "-") if app_rows else "-"
        listed = [item.id for item in journeys.values() if flow_id in item.flows]
        if not listed:
            uncovered.append(flow_id)
        print("| %s | %s | %s | %s | %s |" % (
            flow_id, row.get("flow", "-"), row.get("status", "-"), app_status,
            ", ".join(listed) or "-"))
    print("uncovered: %s" % (", ".join(uncovered) or "-"))
    return 0


def cmd_list(args):
    for journey in load_journeys().values():
        requires = " requires " + ", ".join(journey.requires) if journey.requires else ""
        print("%s@%s  %s  actors %s  %s%s" % (journey.id, journey.version, journey.meta.get("milestone", ""),
                                             ",".join(journey.actors), " ".join(journey.scenarios), requires))
    return 0


EXIT_CODES = {"PASS": 0, "FAIL": 1, "TIMEOUT": 1, "ERROR": 2, "SETUP": 2}


def prune_qa_cabals(started_at, runner=sh):
    """Close the QA cabals earlier runs left behind, at the start of every run once it holds its run lock
    (prune.sh holds the rules and skips the cabals of a run whose lock is held).
    A failure prints a warning and the run goes on."""
    env = dict(os.environ)
    env["JOURNEY_RUN_STARTED"] = started_at.strftime("%Y-%m-%dT%H:%M:%SZ")
    try:
        done = runner(["scripts/with-local-env.sh", "apps/mobile/qa/journeys/prune.sh"], timeout=120, env=env)
    except (OSError, BudgetExpired) as error:
        print("warning: prune of old QA cabals failed: %s" % error, file=sys.stderr)
        return
    if done.returncode != 0:
        print("warning: prune of old QA cabals failed (exit %d)" % done.returncode, file=sys.stderr)


def cmd_run(args):
    if args.all == bool(args.journey):
        raise JourneyError("name one or more journeys, or pass --all")
    if args.scenario and len(args.journey) != 1:
        raise JourneyError("--scenario names one journey's scenarios: name exactly one journey")
    warning = xcode_version_warning()
    if warning:
        print(warning, file=sys.stderr)
    builder = once_builder(args)
    os.environ.setdefault("TRADE_ENGINE", backend_trade_engine(args))
    with simulator_shutdown(args.keep_sims), journey_backend(
            args.slot, backend_fake_rpc(args), backend_fake_trade(args)) as api_base_url:
        if len(args.journey) == 1:
            code = run_journey(args, api_base_url, args.journey[0], builder)
        else:
            code = run_all(args, api_base_url, builder, only=args.journey)
        print_phase_summary()
        return code


def source_snapshot(root=ROOT, names=APP_SOURCES):
    """{path relative to root: (mtime_ns, size)} of every file under names."""
    snapshot = {}
    for name in names:
        for folder, dirs, files in os.walk(str(root / name)):
            dirs[:] = [d for d in dirs if d not in (".build", ".git", "DerivedData", "build")]
            for file in files:
                path = Path(folder) / file
                with contextlib.suppress(OSError):
                    info = path.stat()
                    snapshot[str(path.relative_to(root))] = (info.st_mtime_ns, info.st_size)
    return snapshot


def changed_paths(before, after):
    """The paths added, removed or modified between two source_snapshot results, sorted."""
    return sorted(path for path in set(before) | set(after) if before.get(path) != after.get(path))


def only_tests_changed(paths, tests="apps/mobile/MonacoUITests/"):
    """True when there are changes and every one is under the UI test bundle."""
    return bool(paths) and all(path.startswith(tests) for path in paths)


def watched_snapshot(journey, root=ROOT):
    """source_snapshot of the app sources plus the journey's doc and Swift files, which `dev --watch` polls."""
    snapshot = source_snapshot(root)
    for path in [journey.path] + journey.driver_files():
        with contextlib.suppress(OSError):
            info = path.stat()
            snapshot[str(path)] = (info.st_mtime_ns, info.st_size)
    return snapshot


def cmd_dev(args):
    """Keep one backend, simulator and installed app up and rerun a journey through one scenario on demand."""
    args.journey, args.all, args.fresh = [args.journey], False, False
    warning = xcode_version_warning()
    if warning:
        print(warning, file=sys.stderr)
    os.environ.setdefault("TRADE_ENGINE", backend_trade_engine(args))
    if args.actor:
        os.environ["TEST_RUNNER_MONACO_QA_ACTOR"] = args.actor
        print("actor: %s" % args.actor)
    journeys = load_journeys()
    journey = pick(journeys, args.journey[0])
    if args.scenario and args.scenario not in journey.scenarios:
        raise JourneyError("%s has no scenario %s" % (journey.id, args.scenario))
    scenarios = journey.scenarios[:journey.scenarios.index(args.scenario or journey.scenarios[-1]) + 1]
    try:
        with simulator_shutdown(args.keep_sims), journey_backend(
            args.slot, backend_fake_rpc(args), backend_fake_trade(args)) as api_base_url:
            with actor_logins(journey, load_accounts(), api_base_url) as accounts:
                return dev_loop(args, api_base_url, journeys, journey, scenarios, accounts)
    except KeyboardInterrupt:
        return 0


def dev_loop(args, api_base_url, journeys, journey, scenarios, accounts):
    OUT.mkdir(parents=True, exist_ok=True)
    problems = check_preconditions(journey, accounts, api_base_url, channel=args.channel)
    if problems:
        return setup_needed(journey, problems)
    use_derived_data(held_logins(journey, accounts))
    sim = resolve_simulator(args.sim, held_logins(journey, accounts), journey.simslim)
    check_simulator_api_environment(sim, api_base_url)
    prepare_logins(journey, accounts, api_base_url)
    reset_journey_simulator(sim, bool(args.sim), False)
    built = None
    for index in range(1, 10 ** 6):
        started = time.time()
        current = build_stamp()
        if build_is_current(current):
            print("reusing build %s" % current[:8])
            add_phase("build_s", 0.0)
            add_phase("build_queue_s", 0.0)
        else:
            if built is not None and only_tests_changed(changed_paths(built, source_snapshot())):
                print("only files under apps/mobile/MonacoUITests changed: Xcode recompiles only the test bundle")
            build(sim, OUT / ("build-%s.log" % DERIVED.name.partition("-")[2]), current)
        built = source_snapshot()
        run_name = "%s-%s-dev%d" % (stamp(), journey.id.replace("/", "-"), index)
        print("dev iteration %d" % index)
        run_once(journey, journeys, args, sim, accounts, "dev", run_name, scenarios, api_base_url)
        print("%s\n%s" % (phase_line(TAKEN[-1]) or "phases: none", "iteration took %.1f s" % (time.time() - started)))
        try:
            if args.watch:
                before = watched_snapshot(journey)
                print("watching the doc, the journey's Swift files and the app sources (Ctrl-C to stop)")
                while watched_snapshot(journey) == before:
                    time.sleep(1)
                time.sleep(1)
            else:
                input("press Enter to rerun, Ctrl-C to stop ")
        except EOFError:
            return 0
    return 0


def picked_journeys(args):
    journeys = load_journeys()
    return list(journeys.values()) if args.all else [pick(journeys, name) for name in args.journey]


def journey_fake_rpc(journey):
    return journey.rpc != "live" and not journey.funds


def journey_fake_trade(journey):
    return journey.rpc == "fake-trade" and not journey.funds


def backend_fake_trade(args):
    """True when a journey of the run declares `rpc: fake-trade`: the backend then also executes trades against the
    fakes (Jupiter, Privy wallet signing) while Privy auth stays live."""
    return any(journey_fake_trade(journey) for journey in picked_journeys(args))


def backend_fake_rpc(args):
    """True unless a journey of the run has `funds` or declares `rpc: live`: the backend then reads Solana from
    the recorded fakes, never from the rate-limited Helius or public endpoint."""
    picked = picked_journeys(args)
    return bool(picked) and all(journey_fake_rpc(journey) for journey in picked)


def backend_trade_engine(args):
    """live when the run includes a journey with `funds` that will really move USDC, otherwise stub."""
    picked = picked_journeys(args)
    moves_money = any(journey.funds for journey in picked) and (
        not args.all or bool(os.environ.get("MONACO_QA_REFUND_ADDRESS")))
    return "live" if moves_money else "stub"


def installed_xcode_version():
    """The version `xcodebuild -version` reports (26.4.1), or None when xcodebuild is missing."""
    try:
        out = sh(["xcodebuild", "-version"], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout or ""
    except OSError:
        return None
    first = out.splitlines()[0] if out else ""
    return first.removeprefix("Xcode ").strip() or None


def xcode_version_warning(read_installed=installed_xcode_version):
    """The message when the installed Xcode differs from .xcode-version, else None."""
    try:
        want = (ROOT / ".xcode-version").read_text().strip()
    except OSError:
        return None
    have = read_installed()
    if not want or not have or have == want:
        return None
    return ("Xcode %s is installed; the repo pins %s (.xcode-version). "
            "Install it from Apple's developer downloads or with xcodes." % (have, want))


def once_builder(args):
    """Gives each derived folder its build once in this invocation, which builds only for the first (or --rebuild) and not at all when the stamp matches or --no-build."""
    done = set()
    rebuilt = []

    def builder(sim):
        if not args.no_build and DERIVED not in done:
            ensure_build(sim, OUT / "build.log", args.rebuild and not rebuilt)
            rebuilt.append(1)
        done.add(DERIVED)
    return builder


def requires_order(journeys):
    """Journey ids with each after the journeys it requires, ties by id."""
    by_id = {journey.id: journey for journey in journeys.values()}
    waiting = {key: {r for r in journey.requires if r in by_id} for key, journey in by_id.items()}
    ready = [key for key, needs in waiting.items() if not needs]
    heapq.heapify(ready)
    order = []
    while ready:
        current = heapq.heappop(ready)
        order.append(current)
        for key, needs in waiting.items():
            if current in needs:
                needs.discard(current)
                if not needs:
                    heapq.heappush(ready, key)
    return order


def run_all(args, api_base_url, builder, only=None):
    """Every journey, or the ones named in `only`, in requires order on one build and one backend.
    Returns the worst exit code."""
    journeys = load_journeys()
    if only:
        named = [pick(journeys, name) for name in only]
        journeys = {journey.id: journey for journey in named}
    worst = 0
    opted_in_to_money = bool(os.environ.get("MONACO_QA_REFUND_ADDRESS"))
    for journey_id in requires_order(journeys):
        if journeys[journey_id].funds and not only and not opted_in_to_money:
            print("%s SKIP funds" % journey_id)
            continue
        print("== %s" % journey_id, flush=True)
        try:
            # Each journey's simulators go down and their `sim` slots go back before the next journey
            # takes its logins, so no call holds a slot while it waits for logins another call holds.
            with simulator_shutdown(args.keep_sims):
                code = run_journey(args, api_base_url, journey_id, builder)
        except JourneyError as error:
            print("error: %s: %s" % (journey_id, error), file=sys.stderr)
            code = 2
        worst = max(worst, code)
    return worst


def run_journey(args, api_base_url, journey_id, builder):
    journeys = load_journeys()
    journey = pick(journeys, journey_id)
    scenarios = args.scenario or journey.scenarios
    unknown = [s for s in scenarios if s not in journey.scenarios]
    if unknown:
        raise JourneyError("%s has no scenario %s" % (journey.id, ", ".join(unknown)))
    with actor_logins(journey, load_accounts(), api_base_url) as accounts:
        return run_journey_as(args, api_base_url, journeys, journey, scenarios, accounts, builder)


@contextlib.contextmanager
def actor_logins(journey, accounts, api_base_url=""):
    """The accounts a run uses: each journey actor on a login it holds the lock of until the run ends."""
    mapping, handles = claim_logins(journey.actors, list(accounts), slot=slot_of(api_base_url))
    try:
        if any(actor != login for actor, login in mapping.items()):
            print("logins: %s" % ", ".join("%s on %s" % pair for pair in mapping.items()))
        yield logins_for(accounts, mapping)
    finally:
        for handle in handles:
            handle.close()


def run_journey_as(args, api_base_url, journeys, journey, scenarios, accounts, builder):
    OUT.mkdir(parents=True, exist_ok=True)
    funding, refund = funding_refund(journey, accounts)
    if funding:
        print(funding)
    problems = check_preconditions(journey, accounts, api_base_url, channel=args.channel)
    if problems:
        return setup_needed(journey, problems)
    logins = held_logins(journey, accounts)
    use_derived_data(logins)
    sim = resolve_simulator(args.sim, logins, journey.simslim)
    check_simulator_api_environment(sim, api_base_url)
    builder(sim)
    prepare_logins(journey, accounts, api_base_url)
    worst = 0
    for index in range(1, args.runs + 1):
        run_name = "%s-%s-%d" % (stamp(), journey.id.replace("/", "-"), index)
        print("run %d of %d" % (index, args.runs))
        reset_journey_simulator(sim, bool(args.sim), args.fresh)
        _, overall = run_once(journey, journeys, args, sim, accounts, build_label(), run_name, scenarios, api_base_url)
        worst = max(worst, EXIT_CODES[overall])
    if funding:
        print("this journey moved real USDC: cash out what is left and withdraw it to %s, the run's "
              "{QA.refund_address}" % refund)
    return worst


def cmd_mutants(args):
    with simulator_shutdown(args.keep_sims):
        return run_mutants(args)


MUTANTS_MIN_FREE = 20 * 10 ** 9


def mutants_folder():
    """The shared derived data every seeded-bug build goes into, beside the clean one."""
    return DERIVED.parent / (DERIVED.name + "-mutants")


def mutants_runs(mutants):
    """Where each patch's products are copied, outside the shared Build folder the next build rewrites."""
    return mutants.parent / (mutants.name + "-runs")


def scenarios_through(scenarios, expected_fail):
    """The scenarios in order up to the last one the patch names: later ones cannot change the verdict."""
    spots = [scenarios.index(name) for name in expected_fail if name in scenarios]
    return scenarios[:max(spots) + 1] if spots else scenarios


def folder_bytes(path):
    total = 0
    for folder, _, names in os.walk(str(path)):
        for name in names:
            with contextlib.suppress(OSError):
                total += os.lstat(os.path.join(folder, name)).st_size
    return total


def build_mutants(sim, patches, mutants):
    """Builds every patch in one Xcode slot hold. Returns per-patch build seconds and the folder's peak bytes."""
    descriptor, waited = tempfile.mkstemp(prefix="journey-lock-waited-")
    os.close(descriptor)
    report = Path(waited + ".json")
    try:
        code = sh(["scripts/qa/xcode-lock.sh", "xcode", sys.executable, str(Path(__file__).resolve()), "_build-mutants",
                   sim, str(mutants), str(mutants_runs(mutants)), str(report), str(OUT)] + [str(p) for p in patches],
                  env=dict(os.environ, MONACO_LOCK_WAITED=waited,
                           MONACO_LOCK_HOLD=os.environ.get("MONACO_LOCK_HOLD", str(1200 + 600 * len(patches))))).returncode
        add_phase("build_queue_s", float(read_lock_waited(waited)))
        data = json.loads(report.read_text()) if report.exists() else {"build_s": {}, "peak": 0}
    finally:
        for path in (waited, str(report)):
            with contextlib.suppress(OSError):
                os.unlink(path)
    if code != 0:
        raise JourneyError("the build of %s failed, see %s" % (data.get("failed", "a seeded bug"), OUT))
    return data


def cmd_build_mutants(argv):
    """Hidden: runs inside the Xcode slot that build_mutants holds. Applies each patch, builds into the shared
    mutants derived data, copies the products out and reverts the patch."""
    global DERIVED
    sim, mutants, runs, report, out, *patches = argv
    DERIVED = Path(mutants)
    data = {"build_s": {}, "peak": 0}
    code = 0
    for name in patches:
        patch = Path(name)
        applied = False
        try:
            sh(["git", "apply", str(patch)], check=True)
            applied = True
            started = time.time()
            with open(os.path.join(out, "build-%s.log" % patch.stem), "w") as log:
                code = sh(xcodebuild(sim, "build-for-testing"), stdout=log, stderr=subprocess.STDOUT).returncode
            data["build_s"][patch.stem] = time.time() - started
            if code != 0:
                data["failed"] = patch.stem
                break
            target = Path(runs) / patch.stem / "Build"
            shutil.rmtree(str(target.parent), ignore_errors=True)
            target.mkdir(parents=True)
            shutil.copytree(str(DERIVED / "Build" / "Products"), str(target / "Products"), symlinks=True)
            data["peak"] = max(data["peak"], folder_bytes(runs))
        finally:
            if applied:
                sh(["git", "apply", "-R", str(patch)], check=True)
    Path(report).write_text(json.dumps(data))
    return code


def run_mutants(args):
    """Builds every patched app first, holding no backend slot; each patch's pass then takes a slot of its own
    and releases it before the next, so a waiting single-pass run can take it in between."""
    global DERIVED
    journeys = load_journeys()
    journey = pick(journeys, args.journey)
    all_patches = journey.mutants()
    patches = [p for p in all_patches if not args.only or p.stem in args.only]
    locks = contextlib.ExitStack()
    old_handlers = {signum: signal.signal(signum, lambda signum, frame: (_ for _ in ()).throw(KeyboardInterrupt()))
                    for signum in (signal.SIGTERM, signal.SIGHUP)}
    try:
        for patch in all_patches:
            if sh(["git", "apply", "-R", "--check", str(patch)]).returncode == 0:
                sh(["git", "apply", "-R", str(patch)], check=True)
                print("reverted a seeded bug left applied by an earlier run: %s" % patch.stem)
        if not patches:
            raise JourneyError("%s has no seeded bugs under %s.mutants/" % (journey.id, journey.id))
        if sh(["git", "diff", "--quiet", "--", "apps/mobile/Monaco", "packages/mobile-core"]).returncode != 0:
            raise JourneyError("the app sources have uncommitted changes: commit or set them aside before seeding bugs")
        # The batch claims its logins before any pass takes a slot, so it holds them under no slot's name; the
        # per-checkout lock still keeps this checkout's other runs off them.
        accounts = locks.enter_context(actor_logins(journey, load_accounts()))
        funding_refund(journey, accounts)
        logins = held_logins(journey, accounts)
        use_derived_data(logins)
        sim = resolve_simulator(args.sim, logins, journey.simslim)
        caught = not_run_count = 0
        plan = []
        for patch in patches:
            expected_fail = mutant_expectation(patch)
            if not expected_fail:
                print("skipped %s: no expect-fail line" % patch.stem)
                continue
            plan.append((patch, expected_fail))
        mutants = mutants_folder()
        free = shutil.disk_usage(str(OUT)).free
        if free < MUTANTS_MIN_FREE:
            raise JourneyError("only %.1f GB is free at %s: the seeded-bug builds need %d GB" % (
                free / 1e9, OUT, MUTANTS_MIN_FREE // 10 ** 9))
        built = build_mutants(sim, [patch for patch, _ in plan], mutants) if plan else {"build_s": {}, "peak": 0}
        peak = built["peak"]
        for patch, expected_fail in plan:
            print("seeded bug %s: %s must fail" % (patch.stem, ", ".join(expected_fail)))
            kept = mutants_runs(mutants) / patch.stem
            clean_derived = DERIVED
            not_run = None
            rows = []
            try:
                with journey_backend(
                        args.slot, journey_fake_rpc(journey), journey_fake_trade(journey)) as api_base_url:
                    problems = check_preconditions(journey, accounts, api_base_url, channel=args.channel)
                    if problems:
                        for problem in problems:
                            print("SETUP %s: %s" % (journey.id, problem))
                        not_run = problems[0]
                    else:
                        check_simulator_api_environment(sim, api_base_url)
                        prepare_logins(journey, accounts, api_base_url)
                        reset_journey_simulator(sim, bool(args.sim), False)
                        DERIVED = kept
                        add_phase("build_s", built["build_s"].get(patch.stem, 0.0))
                        run_name = "%s-%s-%s" % (stamp(), journey.id.replace("/", "-"), patch.stem)
                        rows, _ = run_once(journey, journeys, args, sim, accounts, build_label(patch.stem), run_name,
                                           scenarios_through(journey.scenarios, expected_fail), api_base_url,
                                           expected=dict({s: "FAIL" for s in expected_fail}, **{"*": "FAIL"}))
            except JourneyError as error:
                not_run = str(error)
            finally:
                DERIVED = clean_derived
                shutil.rmtree(str(kept), ignore_errors=True)
            if not_run is not None:
                reason = (not_run.splitlines() or [""])[0]
                verdict = "not run: setup %s" % reason
                not_run_count += 1
                print("  %s" % verdict)
                record(journey, build_label(patch.stem), "%s-%s-%s-notrun" % (stamp(), journey.id.replace("/", "-"), patch.stem),
                       [{"scenario": expected_fail[0], "result": "SETUP", "failed_step": verdict}],
                       {"scenario": "*", "result": "SETUP", "failed_step": verdict},
                       expected=dict({s: "FAIL" for s in expected_fail}, **{"*": "FAIL"}))
            elif mutant_caught(rows):
                caught += 1
                print("  caught")
            elif setup_failed(rows):
                print("  setup_failed: the run ended before %s began, so this bug was not tested" % journey.scenarios[0])
            else:
                print("  MISSED: the test did not fail on a build with this bug in")
    finally:
        for patch in patches:
            if sh(["git", "apply", "-R", "--check", str(patch)]).returncode == 0:
                sh(["git", "apply", "-R", str(patch)], check=True)
        locks.close()
        for signum, handler in old_handlers.items():
            signal.signal(signum, handler)
    print("mutants folder peak %.1f GB (%s)" % (peak / 1e9, os.path.relpath(str(mutants_runs(mutants)), str(ROOT))))
    print_phase_summary()
    print("caught %d of %d seeded bugs (%d not run: setup)" % (caught, len(patches), not_run_count))
    return 0 if caught == len(patches) and not not_run_count else 1


def summarize(rows):
    """Per journey: speed on clean builds, flake rate, catch rate and false passes."""
    groups = {}
    for row in rows:
        if row["build"] == "dev":
            continue
        groups.setdefault((row["journey"], row["driver"]), []).append(row)
    table = []
    for (journey, driver), group in sorted(groups.items()):
        on_clean_build = [r for r in group if r["scenario"] == "*" and "+mutant:" not in r["build"]]
        # A run whose tests never started (the runner or the simulator fell over) says nothing
        # about the journey: it is counted on its own, not as a flake.
        needs_setup = [r for r in on_clean_build if r["result"] == "SETUP"]
        clean = [r for r in on_clean_build if r["result"] not in ("ERROR", "SETUP")]
        passed = [r for r in clean if r["result"] == "PASS"]
        seeded = {}
        for row in group:
            if row["scenario"] != "*" and "+mutant:" in row["build"]:
                seeded.setdefault(row["build"], []).append(row)
        caught = [rows for rows in seeded.values() if mutant_caught(rows)]
        truth_misses = [r for r in clean if r["result"] == "PASS" and r["truth"] == "fail"]

        def median(column, source=passed):
            values = [float(r[column]) for r in source if r.get(column) not in ("", None)]
            return statistics.median(values) if values else None

        table.append({
            "journey": journey, "driver": DRIVER, "runs": len(clean), "errors": len(on_clean_build) - len(clean) - len(needs_setup),
            "setup": len(needs_setup),
            "flake": (len(clean) - len(passed)) / float(len(clean)) if clean else None,
            "wall_s": median("wall_s"), "steps_s": (median("steps_ms") or 0) / 1000.0 or None,
            "seeded": len(seeded), "caught": len(caught),
            "phases": {name: median(name) for name in PHASE_COLUMNS},
            "false_passes": len(seeded) - len(caught) + len(truth_misses),
        })
    return table


def total_seconds(item):
    """Median wall seconds plus the median of every measured phase but switch_s, which sits inside wall time;
    None without a wall time."""
    if item["wall_s"] is None:
        return None
    return item["wall_s"] + sum(value for name, value in item["phases"].items()
                                if value is not None and name != "switch_s")


def build_lines(rows, limit=10):
    """One line per run call that built or reused a build, newest last."""
    lines = []
    for row in rows:
        if row["scenario"] != "*" or row["build"] == "dev" or row.get("build_s") in ("", None):
            continue
        if float(row["build_s"]) == 0 and float(row.get("build_queue_s") or 0) == 0:
            lines.append("%s: reused build" % row["run"])
        else:
            lines.append("%s: built in %s s after %s s in the queue" % (row["run"], row["build_s"], row.get("build_queue_s") or "0.0"))
    return lines[-limit:]


def latest_outcomes(rows, known):
    """Per journey, its last clean run: passing scenarios, known failures with tickets, fixed ones and new failures."""
    last = {}
    for row in rows:
        if row["scenario"] == "*" and "+mutant:" not in row["build"] and row["build"] != "dev":
            last[row["journey"]] = row["run"]
    table = []
    for journey_id, run in sorted(last.items()):
        item = {"journey": journey_id, "run": run, "passing": [], "known": [], "fixed": [], "new": []}
        tickets = known.get(journey_id, {})
        for row in rows:
            if row["journey"] != journey_id or row["run"] != run or row["scenario"] == "*" or row["result"] == "SKIP":
                continue
            if row["result"] == "PASS":
                item["passing"].append(row["scenario"])
            elif row["result"] == "KNOWN":
                item["known"].append("%s at %s (%s)" % (
                    row["scenario"], row["failed_step"], ", ".join(tickets.get(row["failed_step"], ())) or "no ticket"))
            elif row["result"] == "FIXED":
                item["fixed"].append(row["scenario"])
            else:
                item["new"].append("%s %s at %s" % (row["scenario"], row["result"], row["failed_step"] or "-"))
        table.append(item)
    return table


def cmd_report(args):
    if not RESULTS.exists():
        raise JourneyError("no results yet: run a journey first")
    lines = RESULTS.read_text().splitlines()
    rows = [dict(zip(lines[0].split("\t"), line.split("\t"))) for line in lines[1:]]
    if args.evidence:
        print(evidence_report(load_journeys(), rows, args.evidence))
        return 0

    def show(value, pattern="%.1f"):
        return "-" if value is None else pattern % value

    print("| Journey | Runs | Did not start | Needs setup | Flake rate | Median wall s | Median steps s | Caught | False passes |")
    print("| --- | --- | --- | --- | --- | --- | --- | --- | --- |")
    for item in summarize(rows):
        caught = "%d of %d" % (item["caught"], item["seeded"]) if item["seeded"] else "-"
        flake = "-" if item["flake"] is None else "%d%%" % round(item["flake"] * 100)
        print("| %s | %d | %d | %d | %s | %s | %s | %s | %d |" % (
            item["journey"], item["runs"], item["errors"], item["setup"], flake, show(item["wall_s"]), show(item["steps_s"]), caught,
            item["false_passes"]))
    print()
    print("| Journey | " + " | ".join("Median %s s" % name[:-2].replace("_", " ") for name in PHASE_COLUMNS) + " | Total s |")
    print("| --- |" + " --- |" * (len(PHASE_COLUMNS) + 1))
    for item in summarize(rows):
        print("| %s | %s | %s |" % (item["journey"], " | ".join(show(item["phases"][name]) for name in PHASE_COLUMNS),
                                    show(total_seconds(item))))
    for line in build_lines(rows):
        print(line)
    known = {journey_id: loaded.known for journey_id, loaded in load_journeys().items()}
    print()
    print("| Journey | Last run | Passing | Known failing | Fixed | New failures |")
    print("| --- | --- | --- | --- | --- | --- |")
    for item in latest_outcomes(rows, known):
        print("| %s | %s | %s |" % (item["journey"], item["run"], " | ".join(
            ", ".join(item[key]) or "-" for key in ("passing", "known", "fixed", "new"))))
    return 0


# ---------------------------------------------------------------- affected, evidence and the gate

def git_lines(*args):
    """Lines a git command prints, or None when it fails."""
    done = sh(["git"] + list(args), stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    return done.stdout.splitlines() if done.returncode == 0 else None


def changed_files(base, head="HEAD"):
    """Paths changed from the merge base of `base` and `head` to `head`; the two commits when there is no merge base."""
    names = git_lines("diff", "--name-only", "%s...%s" % (base, head))
    if names is None:
        names = git_lines("diff", "--name-only", base, head)
    if names is None:
        raise JourneyError("cannot diff %s against %s: is the ref fetched?" % (base, head))
    return names


def journeys_at(ref):
    """{id: Journey} as the docs are at a commit, not in the working tree."""
    journeys = {}
    for name in git_lines("ls-tree", "-r", "--name-only", ref, "--", os.path.relpath(str(DOCS), str(ROOT))) or []:
        if name.endswith(".md") and Path(name).name != "README.md":
            text = sh(["git", "show", "%s:%s" % (ref, name)], stdout=subprocess.PIPE).stdout
            journey = Journey(ROOT / name, text)
            journeys.setdefault(journey.id or name, journey)
    return journeys


def journey_files(journey):
    """The repo paths a journey is made of: doc, steps, seeded-bug folder, setup and truth scripts."""
    qa = os.path.relpath(str(QA), str(ROOT))
    steps = list(journey.xcuitest)
    with contextlib.suppress(JourneyError):
        steps.append(os.path.relpath(str(generated_path(journey)), str(ROOT)))
    return {"doc": os.path.relpath(str(journey.path), str(ROOT)), "steps": steps,
            "mutants": "%s/%s.mutants/" % (qa, journey.id),
            "scripts": ["%s/%s.%s.sh" % (qa, journey.id, kind) for kind in ("setup", "truth")]}


def touches(changed, files, parts=("doc", "steps", "mutants", "scripts")):
    paths = set(changed)
    for part in parts:
        for name in [files[part]] if isinstance(files[part], str) else files[part]:
            if name in paths or (name.endswith("/") and any(path.startswith(name) for path in paths)):
                return True
    return False


def read_working_tree(relative):
    path = ROOT / relative
    return path.read_text() if path.is_file() else None


def affected(changed, journeys, read=read_working_tree):
    """Sorted ids of the journeys a diff touches, as `journey.py affected` lists them."""
    direct = {key for key, journey in journeys.items() if touches(changed, journey_files(journey))}
    ids = AppIds()
    sources = [name for name in changed if name.endswith(".swift") and name.startswith(ID_SOURCES)]
    for name in sources:
        text = read(name)
        if text is not None:
            file_ids(ids, text)
    for pattern, file in composed_rows():
        if file in sources:
            ids.patterns.append((pattern, pattern_regex(pattern)))
    hit = set(direct)
    for key, journey in journeys.items():
        if any(ids.covers(target, is_prefix) for _, target, is_prefix, _ in doc_targets(journey)):
            hit.add(key)
    grew = True
    while grew:
        grew = False
        for key, journey in journeys.items():
            if key not in hit and any(need in direct for need in journey.requires):
                direct.add(key)
                hit.add(key)
                grew = True
    return sorted(hit)


def cmd_affected(args):
    names = affected(changed_files(args.base, args.head), load_journeys())
    print(json.dumps(names) if args.json else "\n".join(names))
    return 0


EVIDENCE_FENCE = re.compile(r"^```journey-evidence[ \t]*\n(.*?)^```", re.M | re.S)
EVIDENCE_LINE = re.compile(
    r"^(?P<id>\S+)@(?P<version>\d+) commit (?P<commit>[0-9a-f]{40}) runs (?P<passed>\d+) of (?P<total>\d+) PASS "
    r"seeded caught (?P<caught>\d+) of (?P<seeded>\d+)$")
EVIDENCE_RUNS = 1


def evidence_lines(body):
    """{(id, version): match} for each line of each journey-evidence block in a PR body; the last line of a key wins."""
    found = {}
    for block in EVIDENCE_FENCE.findall(body):
        for line in block.splitlines():
            match = EVIDENCE_LINE.match(line.strip())
            if match:
                found[(match.group("id"), int(match.group("version")))] = match
    return found


def seeded_count(ref, files):
    return sum(1 for name in git_lines("ls-tree", "-r", "--name-only", ref, "--", files["mutants"]) or []
               if name.endswith(".patch"))


def gate_failures(base, head, body, fetch=None):
    """['id@version: message'] for each journey changed between two commits that the PR body does not prove."""
    fetch = fetch or (lambda commit: sh(["git", "fetch", "--depth=1", "origin", commit],
                                        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0)
    changed = changed_files(base, head)
    before, after = journeys_at(base), journeys_at(head)
    found = evidence_lines(body)
    failures = []
    for key, journey in sorted(after.items()):
        files = journey_files(journey)
        old = before.get(key)
        if not (old is None or old.version != journey.version or touches(changed, files, ("steps", "mutants"))):
            continue
        label = "%s@%s" % (key, journey.version)
        redo = "run scripts/qa/journey.py run %s, then mutants, then report --evidence" % key
        line = found.get((key, journey.version))
        if line is None:
            failures.append("%s: no evidence block; %s" % (label, redo))
            continue
        seeded = seeded_count(head, files)
        passed, total = int(line.group("passed")), int(line.group("total"))
        if total < EVIDENCE_RUNS or passed != total:
            failures.append("%s: evidence shows %s of %s runs, not every run of at least %d passing; %s" % (
                label, passed, total, EVIDENCE_RUNS, redo))
        elif (int(line.group("caught")), int(line.group("seeded"))) != (seeded, seeded):
            failures.append("%s: evidence shows caught %s of %s seeded bugs, but the journey has %d; %s" % (
                label, line.group("caught"), line.group("seeded"), seeded, redo))
        elif not same_journey_files(line.group("commit"), head, files, fetch):
            failures.append("%s: evidence is from %s, whose journey files differ from the head; %s" % (
                label, line.group("commit")[:12], redo))
    return failures


def same_journey_files(commit, head, files, fetch):
    """The journey's own files are identical at `commit` and `head`; a commit that cannot be fetched is stale."""
    if commit == head:
        return True
    if sh(["git", "cat-file", "-e", commit + "^{commit}"], stderr=subprocess.DEVNULL).returncode != 0 and not fetch(commit):
        return False
    paths = [files["doc"]] + files["steps"] + [files["mutants"]] + files["scripts"]
    return sh(["git", "diff", "--quiet", commit, head, "--"] + paths).returncode == 0


def cmd_gate(args):
    failures = gate_failures(args.base, args.head, Path(args.body_file).read_text())
    for name in affected(changed_files(args.base, args.head), journeys_at(args.head),
                         lambda relative: sh(["git", "show", "%s:%s" % (args.head, relative)], stdout=subprocess.PIPE,
                                             stderr=subprocess.DEVNULL).stdout or None):
        print("::warning::journey %s is affected by this change" % name)
    for failure in failures:
        print(failure)
    return 1 if failures else 0


def evidence_report(journeys, rows, ids):
    """The journey-evidence block for the PR body, from the runs made on the committed HEAD."""
    head = sh(["git", "rev-parse", "HEAD"], stdout=subprocess.PIPE).stdout.strip()
    lines = []
    for key in ids:
        journey = pick(journeys, key)
        files = journey_files(journey)
        watched = [name for part in ("doc", "steps", "scripts") for name in ([files[part]] if part == "doc" else files[part])]
        dirty = sh(["git", "status", "--porcelain", "--untracked-files=all", "--"] + list(APP_SOURCES) + watched + [files["mutants"]],
                   stdout=subprocess.PIPE).stdout.strip()
        if dirty:
            raise JourneyError("%s has uncommitted changes in the app sources or the journey files: commit and rerun" % key)
        mine = [r for r in rows if r["journey"] == key and r["version"] == str(journey.version)
                and r["build"] != "dev" and len(r["build"].partition("+mutant:")[0]) >= 7
                and head.startswith(r["build"].partition("+mutant:")[0])]
        if not mine:
            raise JourneyError("no runs of %s@%s on commit %s: commit and rerun scripts/qa/journey.py run %s, "
                               "then mutants" % (key, journey.version, head[:12], key))
        clean = [r for r in mine if r["scenario"] == "*" and "+mutant:" not in r["build"]][-EVIDENCE_RUNS:]
        passed = sum(1 for r in clean if r["result"] == "PASS")
        patches = [patch.stem for patch in journey.mutants()]
        caught = 0
        for stem in patches:
            runs = {}
            for row in mine:
                if row["scenario"] != "*" and row["build"].endswith("+mutant:" + stem):
                    runs.setdefault(row["run"], []).append(row)
            caught += bool(runs) and mutant_caught(list(runs.values())[-1])
        lines.append("%s@%s commit %s runs %d of %d PASS seeded caught %d of %d" % (
            key, journey.version, head, passed, EVIDENCE_RUNS, caught, len(patches)))
    return "```journey-evidence\n%s\n```" % "\n".join(lines)


def main(argv=None):
    argv = sys.argv[1:] if argv is None else argv
    if argv[:1] == ["_build-mutants"]:
        return cmd_build_mutants(argv[1:])
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command")
    commands.required = True
    commands.add_parser("check").set_defaults(run=cmd_check)
    commands.add_parser("coverage").set_defaults(run=cmd_coverage)
    commands.add_parser("list").set_defaults(run=cmd_list)
    gen = commands.add_parser("gen", help="write the generated steps file of each journey from its doc")
    gen.set_defaults(run=cmd_gen)
    gen.add_argument("journey", nargs="*", help="journey id, such as governance/vote; default: every journey with a generated file")
    report = commands.add_parser("report")
    report.set_defaults(run=cmd_report)
    report.add_argument("--evidence", nargs="+", metavar="JOURNEY",
                        help="print the journey-evidence block for the PR body instead of the tables")
    affect = commands.add_parser("affected", help="the journeys a diff touches, one id per line")
    affect.set_defaults(run=cmd_affected)
    affect.add_argument("--base", required=True, metavar="REF")
    affect.add_argument("--head", default="HEAD", metavar="REF", help="default HEAD")
    affect.add_argument("--json", action="store_true")
    gate = commands.add_parser("gate", help="CI: fail when a changed journey has no evidence block in the PR body")
    gate.set_defaults(run=cmd_gate)
    gate.add_argument("--base", required=True, metavar="SHA")
    gate.add_argument("--head", required=True, metavar="SHA")
    gate.add_argument("--body-file", required=True, metavar="PATH")
    for name, handler in (("run", cmd_run), ("mutants", cmd_mutants)):
        sub = commands.add_parser(name)
        sub.set_defaults(run=handler)
        sub.add_argument("journey", nargs="*" if name == "run" else None,
                         help="journey id, such as auth/sign-in" + ("; several share one backend and build" if name == "run" else ""))
        sub.add_argument("--sim", default="", metavar="UDID",
                         help="the one simulator every actor uses; defaults to Monaco Journeys [<lane>]")
        sub.add_argument("--channel", choices=("sms", "email"), default="sms")
        sub.add_argument("--timeout", type=int, metavar="SECONDS",
                         help="budget for one journey run: setup, tests and truth check (default: the doc's "
                              "`timeout`, else %d)" % DEFAULT_RUN_TIMEOUT)
        sub.add_argument("--slot", type=int, metavar="N",
                         help="force backend slot N (0: :8080 and :8081, 1: :8180 and :8181); default: the first free one")
        sub.add_argument("--keep-sims", action="store_true",
                         help="leave the simulators this run booted running, for debugging")
        if name == "run":
            sub.add_argument("--scenario", action="append", metavar="S1",
                             help="default: every scenario; a session test runs every scenario up to the last named")
            sub.add_argument("--runs", type=int, default=1)
            sub.add_argument("--all", action="store_true", help="every journey, in requires order, on one build")
            sub.add_argument("--no-build", action="store_true", help="reuse the last build")
            sub.add_argument("--rebuild", action="store_true", help="build even when the stamp matches")
            sub.add_argument("--fresh", action="store_true", help="also reinstall the app on --sim simulators")
        else:
            sub.add_argument("--only", action="append", metavar="NAME", help="a seeded bug's file name, no .patch")
    dev = commands.add_parser("dev", help="iterate on one journey: keep the backend, simulator and app up, rerun on demand")
    dev.set_defaults(run=cmd_dev)
    dev.add_argument("journey", help="journey id, such as governance/vote")
    dev.add_argument("--scenario", metavar="S2", help="run through this scenario; default: the last one")
    dev.add_argument("--actor", metavar="A", help="the actor to watch; passed to the test as MONACO_QA_ACTOR")
    dev.add_argument("--watch", action="store_true",
                     help="rerun when the doc, the journey's Swift files or the app sources change, not on Enter")
    dev.add_argument("--sim", default="", metavar="UDID")
    dev.add_argument("--channel", choices=("sms", "email"), default="sms")
    dev.add_argument("--timeout", type=int, metavar="SECONDS")
    dev.add_argument("--slot", type=int, metavar="N")
    dev.add_argument("--keep-sims", action="store_true")
    args = parser.parse_args(argv)
    try:
        return args.run(args)
    except JourneyError as error:
        print("error: %s" % error, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
