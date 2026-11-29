#!/usr/bin/env bash
# Self-contained benchmark for GET /api/troubleshooting (TASK: per-row count subqueries).
#
# Spins up a disposable postgres:16 container, then runs the opt-in
# TestTroubleshootingListBench twice: once on the current checkout (this branch)
# and once on a temporary `main` worktree with the bench test file copied in.
# Prints median/p95 milliseconds per target and guide count for each.
#
# Usage:  backend/scripts/bench-troubleshooting-list.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && git rev-parse --show-toplevel)"
CONTAINER="mcf-ts-bench-pg"
PORT="55442"
export TEST_DATABASE_URL="postgresql://ptb:devpass@127.0.0.1:${PORT}/bench?sslmode=disable"
WT="/tmp/mcf-ts-bench-main"

cleanup() {
	sudo docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
	git -C "$ROOT" worktree remove "$WT" --force >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup

echo "== starting disposable postgres:16 on 127.0.0.1:${PORT} =="
sudo docker run -d --name "$CONTAINER" \
	-e POSTGRES_USER=ptb -e POSTGRES_PASSWORD=devpass -e POSTGRES_DB=bench \
	-p "127.0.0.1:${PORT}:5432" postgres:16 >/dev/null
for i in $(seq 1 30); do
	if sudo docker exec "$CONTAINER" pg_isready -U ptb -d bench >/dev/null 2>&1; then
		break
	fi
	sleep 1
done

run_bench() {
	local dir="$1" label="$2"
	echo
	echo "===== ${label} ====="
	(cd "$dir/backend" && LIST_PAGING_BENCH=1 \
		go test ./tests/api -run TestTroubleshootingListBench -v 2>&1 | grep -E "BENCH|FAIL|ok  ")
}

BRANCH="$(git -C "$ROOT" branch --show-current)"
run_bench "$ROOT" "branch: ${BRANCH:-$(git -C "$ROOT" rev-parse --short HEAD)}"

echo
echo "== preparing main worktree at ${WT} =="
git -C "$ROOT" worktree add "$WT" main >/dev/null
cp "$ROOT/backend/tests/api/list_paging_bench_test.go" "$WT/backend/tests/api/list_paging_bench_test.go"
run_bench "$WT" "baseline: main (test file from this branch)"

echo
echo "== done; container ${CONTAINER} and worktree ${WT} removed =="
