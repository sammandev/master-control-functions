#!/usr/bin/env bash
# Self-contained benchmark for GET /api/troubleshooting (TASK: per-row count subqueries).
#
# Spins up a disposable postgres:16 container, then runs the opt-in
# TestTroubleshootingListBench twice: once on the current checkout (this branch)
# and once on a temporary detached-HEAD `main` worktree with the bench test file
# copied in. Prints median/p95 milliseconds per target and guide count for each.
#
# Usage:  backend/scripts/bench-troubleshooting-list.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && git rev-parse --show-toplevel)"
SUFFIX="$(date +%s)-$$"
CONTAINER="mcf-ts-bench-pg-${SUFFIX}"
WT="/tmp/mcf-ts-bench-main-${SUFFIX}"

cleanup() {
	sudo docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
	git -C "$ROOT" worktree remove "$WT" --force >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "== starting disposable postgres:16 =="
sudo docker run -d --name "$CONTAINER" \
	-e POSTGRES_USER=ptb -e POSTGRES_PASSWORD=devpass -e POSTGRES_DB=bench \
	-p "127.0.0.1::5432" postgres:16 >/dev/null
PORT="$(sudo docker port "$CONTAINER" 5432 | awk -F: 'NR==1{print $NF}')"
export TEST_DATABASE_URL="postgresql://ptb:devpass@127.0.0.1:${PORT}/bench?sslmode=disable"
ready=0
for i in $(seq 1 30); do
	# Probe TCP, not the container's Unix socket, and fail if it never comes up.
	if sudo docker exec "$CONTAINER" pg_isready -h 127.0.0.1 -p 5432 -U ptb -d bench >/dev/null 2>&1; then
		ready=1
		break
	fi
	sleep 1
done
if [ "$ready" -ne 1 ]; then
	echo "postgres did not accept TCP connections" >&2
	exit 1
fi
echo "== postgres ready on 127.0.0.1:${PORT} =="

run_bench() {
	local dir="$1" label="$2"
	echo
	echo "===== ${label} ====="
	(cd "$dir/backend" && LIST_PAGING_BENCH=1 \
		go test -count=1 ./tests/api -run TestTroubleshootingListBench -v 2>&1 | grep -Ei "BENCH|fail|ok  |panic|error")
}

BRANCH="$(git -C "$ROOT" branch --show-current)"
run_bench "$ROOT" "branch: ${BRANCH:-$(git -C "$ROOT" rev-parse --short HEAD)}"

echo
echo "== preparing detached main worktree at ${WT} =="
# --detach so the run still works when `main` is checked out in another worktree.
git -C "$ROOT" worktree add --detach "$WT" main >/dev/null
cp "$ROOT/backend/tests/api/list_paging_bench_test.go" "$WT/backend/tests/api/list_paging_bench_test.go"
run_bench "$WT" "baseline: main (test file from this branch)"

echo
echo "== done; container ${CONTAINER} and worktree ${WT} removed =="
