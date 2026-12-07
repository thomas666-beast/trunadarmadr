# Usage: source demo/dev.sh   (works in bash and zsh)
DEMO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"

a() { TRUNA_ENV_FILE="$DEMO_DIR/a.env" "$DEMO_DIR/bin/trunadarmadr" "$@"; }
b() { TRUNA_ENV_FILE="$DEMO_DIR/b.env" "$DEMO_DIR/bin/trunadarmadr" "$@"; }
serve_a() { a serve; }
serve_b() { b serve; }

_demo_login() {  # port user password -> prints "jarfile csrf"
  local jar csrf
  jar="$(mktemp)"
  csrf="$(curl -s -c "$jar" -X POST "localhost:$1/api/v1/login" \
    -d "{\"username\":\"$2\",\"password\":\"$3\"}" | sed -n 's/.*"csrf":"\([^"]*\)".*/\1/p')"
  echo "$jar $csrf"
}

# alice (node A) -> bob (node B)
demo_send() {
  local jar csrf
  read -r jar csrf <<< "$(_demo_login 8080 alice alice-long-password)"
  curl -s -b "$jar" -H "X-CSRF-Token: $csrf" -X POST localhost:8080/api/v1/messages \
    -d "{\"to\":\"bob@localhost:9443\",\"subject\":\"${1:-Hi}\",\"body\":\"${2:-Hello Bob}\"}"
  echo
  rm -f "$jar"
}

demo_inbox_b() {
  local jar csrf
  read -r jar csrf <<< "$(_demo_login 8081 bob bob-long-password)"
  curl -s -b "$jar" "localhost:8081/api/v1/messages?folder=inbox"
  echo
  rm -f "$jar"
}
