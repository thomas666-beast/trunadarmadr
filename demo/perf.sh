#!/usr/bin/env bash
# Usage: demo/perf.sh setup | migrate | explain | drop
set -euo pipefail
DEMO="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(dirname "$DEMO")"
cd "$ROOT"

get() { grep "^$1=" .env | head -1 | cut -d= -f2-; }
CONTAINER="$(get POSTGRES_CONTAINER)"
PGU="$(get POSTGRES_USER)"
DB0="$(get TRUNA_DB_NAME)"
DB="${DB0}_perf"
BIN="$DEMO/bin/trunadarmadr"
ENVF="$DEMO/perf.env"

q() { docker exec -i "$CONTAINER" psql -U "$PGU" -d "$1" -X -q -v ON_ERROR_STOP=1 "${@:2}"; }
app() { TRUNA_ENV_FILE="$ENVF" "$BIN" "$@"; }

case "${1:-}" in
setup)
  echo "SELECT 'CREATE DATABASE $DB' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='$DB')\\gexec" | q postgres
  sed -e "s|^\(TRUNA_DATABASE_URL=.*\)/${DB0}?|\1/${DB}?|" "$DEMO/a.env" > "$ENVF"
  app migrate
  TRUNA_NEW_PASSWORD='perf-long-password' app user create perf user || true
  UID_="$(q "$DB" -At -c "SELECT id FROM users WHERE username='perf'")"
  HAVE="$(q "$DB" -At -c "SELECT count(*) FROM messages WHERE user_id=$UID_")"
  if [ "$HAVE" = "0" ]; then
    q "$DB" <<SQL
INSERT INTO messages (id, user_id, folder, from_addr, to_addr, subject, body, is_read, created_at)
SELECT gen_random_uuid(), $UID_, (ARRAY['inbox','sent','inbox','inbox'])[1 + (g % 4)],
       'u' || (g % 50) || '@peer.test', 'perf@localhost:8443', 'Subject ' || g,
       repeat('lorem ipsum ', 50), (g % 5 <> 0), now() - (g || ' seconds')::interval
FROM generate_series(1, 500000) g;
INSERT INTO audit_log (at, actor, action, peer, detail)
SELECT now() - (g || ' seconds')::interval, 'admin:root',
       (ARRAY['user_created','peering_active','peer_quota_set','user_disabled'])[1 + (g % 4)],
       'peer' || (g % 20) || '.test:9443', 'detail ' || g
FROM generate_series(1, 500000) g;
ANALYZE;
SQL
  fi
  echo "perf database ready: $DB"
  ;;
migrate)
  app migrate
  q "$DB" -c "ANALYZE"
  ;;
explain)
  UID_="$(q "$DB" -At -c "SELECT id FROM users WHERE username='perf'")"
  run() {
    echo "=== $1"
    q "$DB" -c "EXPLAIN (ANALYZE, BUFFERS) $2" | grep -E 'Scan|Sort|Execution Time' || true
  }
  LIST="SELECT id, from_addr, to_addr, subject, left(body,140), is_read, created_at FROM messages WHERE user_id=$UID_ AND folder='inbox' ORDER BY created_at DESC, id DESC"
  run "mailbox page 1"        "$LIST LIMIT 31 OFFSET 0"
  run "mailbox deep page"     "$LIST LIMIT 31 OFFSET 100000"
  run "unread count"          "SELECT count(*) FROM messages WHERE user_id=$UID_ AND folder='inbox' AND NOT is_read"
  run "audit page 1"          "SELECT id, at, actor, action, peer, detail FROM audit_log ORDER BY at DESC, id DESC LIMIT 51 OFFSET 0"
  run "audit filtered by peer" "SELECT id, at, actor, action, peer, detail FROM audit_log WHERE peer='peer3.test:9443' ORDER BY at DESC, id DESC LIMIT 51 OFFSET 0"
  run "audit purge (retention)" "SELECT count(*) FROM audit_log WHERE at < now() - interval '30 days'"
  ;;
drop)
  echo "DROP DATABASE IF EXISTS $DB" | q postgres
  ;;
*) echo "usage: $0 setup|migrate|explain|drop"; exit 1 ;;
esac
