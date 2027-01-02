#!/usr/bin/env bash
# Makes sure the throwaway test Postgres answers on localhost:54323, testkit's default. Usage: test-postgres.sh [start|stop]
# Worktrees share it, so it stays up after a run. `stop` removes it and its in-memory data.
set -euo pipefail

name=mvp-test-postgres
port=54323

published() { docker ps --filter "publish=$port" --format '{{.Names}}'; }

answers() {
  [[ -n "$1" && "$1" != monaco-postgres ]] &&
    docker exec "$1" psql -h 127.0.0.1 -U postgres -tAc 'SELECT 1' >/dev/null 2>&1
}

case "${1:-start}" in
  start) ;;
  stop)
    docker rm -f "$name" >/dev/null
    exit 0
    ;;
  *)
    echo "usage: test-postgres.sh [start|stop]" >&2
    exit 2
    ;;
esac

if ! docker info >/dev/null 2>&1; then
  echo "error: tests need Postgres. Start Docker, or set MONACO_TEST_DATABASE_URL to a Postgres 16 superuser" >&2
  exit 1
fi

refused=""
if [[ -z "$(published)" ]]; then
  refused="$(docker run --rm -d --name "$name" -p "127.0.0.1:$port:5432" \
    --tmpfs /var/lib/postgresql/data -e POSTGRES_PASSWORD=postgres \
    postgres:16-alpine -c fsync=off -c max_connections=500 2>&1 >/dev/null)" || true
fi

for _ in $(seq 60); do
  answers "$(published)" && exit 0
  sleep 0.25
done
echo "error: no test Postgres on port $port (container there: $(published)). ${refused}" >&2
echo "Free the port, or set MONACO_TEST_DATABASE_URL to a Postgres 16 superuser" >&2
exit 1
