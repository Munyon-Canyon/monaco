# /// script
# requires-python = ">=3.9"
# dependencies = []
# ///
"""Validates every flow file and the README table. Exits 1 and lists every problem."""
import re
import sys
from pathlib import Path

ROOT = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).resolve().parent
BACKEND = ["id", "flow", "module", "trigger", "command", "events", "consumers", "outcomes", "status"]
APP = ["id", "screen", "status"]
MODULES = set(
    "admin analytics app cabal funding governance identity market notify ranking social trading treasury".split()
)
STATUSES = {"planned", "built", "verified"}

ID = re.compile(r"[0-9]{2,}[a-z]?")
IDENT = re.compile(r"[A-Z][A-Za-z0-9]*")
EVENT = re.compile(r"[a-z]+(\.[a-z][a-z_]*)+")
CONSUMER = re.compile(r"([a-z]+)(\.[a-z][a-z_]*)*")
ROUTE = re.compile(r"(GET|POST|PUT|PATCH|DELETE) /v1(/([a-z][a-z-]*|\{[a-z_]+\}))+")
POLLER = re.compile(r"poller:([a-z]+)\.[a-z_]+")
OUTCOME = re.compile(r"[A-Z][A-Za-z0-9]*|crash:[a-z]+(-[a-z]+)*")

problems = []


def bad(where, message):
    problems.append(f"{where}: {message}")


def read(side, header):
    rows = {}
    for path in sorted((ROOT / side).glob("*")):
        where = f"{side}/{path.name}"
        lines = path.read_text(encoding="utf-8").split("\n")
        if path.suffix != ".tsv":
            bad(where, "only .tsv files belong here")
        elif len(lines) != 3 or lines[2]:
            bad(where, "must be a header line and one row, each ending in a newline")
        elif lines[0].split("\t") != header:
            bad(where, f"header must be {' '.join(header)}, tab-separated")
        elif len(lines[1].split("\t")) != len(header):
            bad(where, f"has {len(lines[1].split(chr(9)))} columns, want {len(header)}")
        else:
            row = dict(zip(header, lines[1].split("\t")))
            if any(cell != cell.strip() for cell in row.values()):
                bad(where, "a cell starts or ends with a space")
            if not ID.fullmatch(row["id"]) or row["id"] != path.stem:
                bad(where, f"id {row['id']!r} must be digits plus at most one letter, and match the file name")
            rows[path.stem] = row
    if not rows:
        bad(side, "no flow files")
    return rows


def items(where, row, column):
    out = row[column].split(";") if row[column] else []
    if any(not item or item != item.strip() for item in out):
        bad(where, f"{column} has an empty item or a space around ';'")
    if len(set(out)) != len(out):
        bad(where, f"{column} repeats an item")
    return out


def check_trigger(where, trigger, command, emitted):
    kind, _, name = trigger.partition(":")
    poller = POLLER.fullmatch(trigger)
    if ROUTE.fullmatch(trigger):
        return
    if kind == "consumer":
        if name not in emitted:
            bad(where, f"trigger {trigger} waits for an event that no flow emits")
    elif kind == "ops":
        if name != command:
            bad(where, f"trigger {trigger} must name its command {command}")
    elif not poller or poller[1] not in MODULES:
        bad(where, f"trigger {trigger!r} is not a route, consumer:, poller: or ops:")


def check_backend(rows):
    emitted = {event for row in rows.values() for event in row["events"].split(";") if event}
    owner = {}
    for id_, row in rows.items():
        where = f"backend/{id_}.tsv"
        triggers, commands, events, consumers, outcomes = (
            items(where, row, c) for c in ("trigger", "command", "events", "consumers", "outcomes")
        )
        if not row["flow"]:
            bad(where, "flow is empty")
        if row["module"] not in MODULES:
            bad(where, f"module {row['module']!r} is unknown")
        if row["status"] not in STATUSES:
            bad(where, f"status {row['status']!r} is not planned, built or verified")
        if not triggers or len(triggers) != len(commands):
            bad(where, f"has {len(triggers)} triggers and {len(commands)} commands, want one command per trigger")
        for trigger, command in zip(triggers, commands):
            check_trigger(where, trigger, command, emitted)
        for command in commands:
            if not IDENT.fullmatch(command):
                bad(where, f"command {command!r} is not an exported Go name")
        for event in events:
            if not EVENT.fullmatch(event):
                bad(where, f"event {event!r} must look like cabal.created")
        if consumers and not events:
            bad(where, "lists consumers but emits no event")
        for consumer in consumers:
            match = CONSUMER.fullmatch(consumer)
            if not match or match[1] not in MODULES:
                bad(where, f"consumer {consumer!r} must be a module or module.name")
        if outcomes[:1] != ["ok"]:
            bad(where, "outcomes must start with ok")
        for outcome in outcomes[1:]:
            if not OUTCOME.fullmatch(outcome):
                bad(where, f"outcome {outcome!r} is not an error code or crash:<point>")
        for name in [t for t in triggers if not t.startswith("consumer:")] + commands:
            if owner.setdefault(name, id_) != id_:
                bad(where, f"{name} already belongs to flow {owner[name]}")


def check_app(rows, backend):
    for id_ in sorted(backend.keys() ^ rows.keys()):
        bad(f"flow {id_}", f"has no {'app' if id_ in backend else 'backend'}/{id_}.tsv")
    for id_, row in rows.items():
        where = f"app/{id_}.tsv"
        if row["status"] not in STATUSES | {"none"}:
            bad(where, f"status {row['status']!r} is not planned, built, verified or none")
        if row["status"] == "none":
            if row["screen"] != "-":
                bad(where, "screen must be - when status is none")
        elif not IDENT.fullmatch(row["screen"]):
            bad(where, f"screen {row['screen']!r} must be a name like SignIn")


def check_readme(backend):
    text = (ROOT / "README.md").read_text(encoding="utf-8")
    retired = re.search(r"^Retired ids: (.+)$", text, re.M)
    if not retired:
        bad("README.md", "the 'Retired ids:' line is missing")
    else:
        for id_ in sorted(set(retired[1].split()) & backend.keys()):
            bad("README.md", f"flow {id_} uses a retired id")
    table = re.findall(r"^\| ([0-9]+[a-z]?) \| (.*) \|$", text, re.M)
    listed = {id_: [cell.strip() for cell in rest.split("|")] for id_, rest in table}
    if [id_ for id_, _ in table] != sorted(backend, key=lambda i: (int(i.rstrip("abcdefghijklmnopqrstuvwxyz")), i)):
        bad("README.md", "the table must list every flow once, in id order")
    for id_, cells in listed.items():
        if len(cells) != 3 or not all(cells):
            bad("README.md", f"row {id_} needs an id, a name, one line and a journey")
        elif id_ in backend and cells[0] != backend[id_]["flow"]:
            bad("README.md", f"row {id_} says {cells[0]!r}, the flow file says {backend[id_]['flow']!r}")


backend = read("backend", BACKEND)
check_backend(backend)
check_app(read("app", APP), backend)
check_readme(backend)
if problems:
    print("\n".join(problems), file=sys.stderr)
    sys.exit(f"flows: {len(problems)} problems")
print(f"flows: {len(backend)} ok")
