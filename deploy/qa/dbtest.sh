#!/bin/sh
# The tests that keep data, over Postgres: in SHARDS parts at the same time, each
# in a database of its own. PG is the server, e.g. cm:ci@db:5432. The driver for
# other databases makes one more by itself, and an account. Without -race: that
# needs a C compiler, which this image does not have.
set -u
SHARDS=${SHARDS:-6}
O=$(mktemp -d)
# A branch with deploy/qa/PROOF is there to be measured: the proof of load, and
# nothing beside it. It makes a database of its own on the server.
if [ -f ../deploy/qa/PROOF ]; then
  go test -c -o "$O/app.test" ./internal/app || exit 1
  ( cd internal/app && CM_PROOF=1 CM_TEST_DATABASE_URL="postgres://$PG/t7?sslmode=disable" "$O/app.test" -test.count=1 -test.timeout=10m -test.v -test.run '^TestProofOfLoad$' ) >"$O/proof.out" 2>&1
  code=$?
  grep -E '^(PROOF|EXPLAIN) ' "$O/proof.out"
  echo "---- what else was said"
  grep -vE '^(PROOF|EXPLAIN) ' "$O/proof.out" | tail -100
  exit $code
fi
for p in internal/app internal/store internal/starters pkg/connect/pg; do
  go test -c -o "$O/${p##*/}.test" "./$p" || exit 1
done
run() { # name package pattern
  ( cd "$2" && CM_TEST_DATABASE_URL="postgres://$PG/$1?sslmode=disable" "$O/${2##*/}.test" -test.count=1 -test.timeout=20m -test.run "$3" ) >"$O/$1.out" 2>&1
  echo $? >"$O/$1.code"
}
( cd internal/app && "$O/app.test" -test.list . ) | grep '^Test' >"$O/names" || exit 1
i=0
while [ $i -lt "$SHARDS" ]; do
  run "t$i" internal/app "^($(awk -v n="$SHARDS" -v i=$i 'NR%n==i' "$O/names" | paste -sd '|' -))\$" &
  i=$((i+1))
done
run t$SHARDS internal/store . &
run t$((SHARDS+1)) internal/starters . &
run cm pkg/connect/pg . & # the first database of the server, used by nobody else
wait
bad=0
for c in "$O"/*.code; do
  n=${c%.code}
  if [ "$(cat "$c")" = 0 ]; then echo "part $(basename "$n"): ok"; else bad=1; echo "part $(basename "$n"): FAILED"; grep -v '^ok' "$n.out" | tail -150; fi
done
echo "$(wc -l <"$O/names") tests of the app over Postgres"
exit $bad
