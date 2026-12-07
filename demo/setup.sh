#!/usr/bin/env bash
# Builds a two-node demo: node A (localhost:8443) and node B (localhost:9443).
set -euo pipefail

DEMO="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(dirname "$DEMO")"
cd "$ROOT"
[ -f .env ] || { echo ".env not found in $ROOT"; exit 1; }

get() { grep "^$1=" .env | head -1 | cut -d= -f2-; }
CONTAINER="$(get POSTGRES_CONTAINER)"
PGUSER_="$(get POSTGRES_USER)"
DBNAME="$(get TRUNA_DB_NAME)"

mkdir -p "$DEMO/tls" "$DEMO/bin"

if [ ! -f "$DEMO/tls/cert.pem" ]; then
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 365 \
    -keyout "$DEMO/tls/key.pem" -out "$DEMO/tls/cert.pem" -subj "/CN=localhost" \
    -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" 2>/dev/null
  echo "created dev certificate"
fi

echo "SELECT 'CREATE DATABASE ${DBNAME}_b' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='${DBNAME}_b')\\gexec" \
  | docker exec -i "$CONTAINER" psql -U "$PGUSER_" -d postgres -v ON_ERROR_STOP=1 >/dev/null
echo "database ${DBNAME}_b ready"

common=(
  -e "s|^TRUNA_TLS_CERT=.*|TRUNA_TLS_CERT=$DEMO/tls/cert.pem|"
  -e "s|^TRUNA_TLS_KEY=.*|TRUNA_TLS_KEY=$DEMO/tls/key.pem|"
  -e "s|^TRUNA_PEER_CA_FILE=.*|TRUNA_PEER_CA_FILE=$DEMO/tls/cert.pem|"
  -e "s|^TRUNA_COOKIE_SECURE=.*|TRUNA_COOKIE_SECURE=false|"
)
sed "${common[@]}" \
  -e "s|^TRUNA_NODE_HOSTNAME=.*|TRUNA_NODE_HOSTNAME=localhost:8443|" \
  -e "s|^TRUNA_PEER_ADDR=.*|TRUNA_PEER_ADDR=:8443|" \
  -e "s|^TRUNA_USER_ADDR=.*|TRUNA_USER_ADDR=127.0.0.1:8080|" \
  .env > "$DEMO/a.env"
sed "${common[@]}" \
  -e "s|^TRUNA_NODE_HOSTNAME=.*|TRUNA_NODE_HOSTNAME=localhost:9443|" \
  -e "s|^TRUNA_PEER_ADDR=.*|TRUNA_PEER_ADDR=:9443|" \
  -e "s|^TRUNA_USER_ADDR=.*|TRUNA_USER_ADDR=127.0.0.1:8081|" \
  -e "s|^\(TRUNA_DATABASE_URL=.*\)/${DBNAME}?|\1/${DBNAME}_b?|" \
  -e "s|^TRUNA_KEY_PASSPHRASE=.*|TRUNA_KEY_PASSPHRASE=node-b-passphrase|" \
  .env > "$DEMO/b.env"
echo "wrote demo/a.env and demo/b.env"

if [ ! -f internal/webui/dist/index.html ]; then
  (cd web && npm ci && npm run build)
  touch internal/webui/dist/.gitkeep
fi
go build -o "$DEMO/bin/trunadarmadr" ./cmd/trunadarmadr
echo "built demo/bin/trunadarmadr"

run() { TRUNA_ENV_FILE="$DEMO/$1.env" "$DEMO/bin/trunadarmadr" "${@:2}"; }
run a migrate
run b migrate
run a keys
run b keys
TRUNA_NEW_PASSWORD='alice-long-password' run a user create alice user || echo "(alice already exists)"
TRUNA_NEW_PASSWORD='bob-long-password'   run b user create bob user   || echo "(bob already exists)"

cat <<MSG

Ready. Next:
  source demo/dev.sh
  # terminal 1:  serve_a        terminal 2:  serve_b
  # terminal 3:  a peer request localhost:9443 <B fingerprint>
  #              b peer accept localhost:8443
  #              demo_send "Hi" "Hello Bob"
  #              demo_inbox_b
MSG
