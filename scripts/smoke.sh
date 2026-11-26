#!/usr/bin/env bash
# Usage: scripts/smoke.sh <base-url> [--api] [--db] [--sessions] [--login EMAIL:PASS] [--oauth p1,p2] [--js] [--version V] [--log-file PATH] [--db-down]
# --db-down: only checks /healthz → 503 with "db":"error" (run it with the DB stopped).
set -u
BASE=${1:?usage: smoke.sh <base-url> [--api] [--db] [--sessions] [--login EMAIL:PASS] [--oauth p1,p2] [--js] [--version V] [--log-file PATH] [--db-down]}; shift
API= DB= SESS= LOGIN= OAUTH= JS= VER= LOGF= DOWN=
while [ $# -gt 0 ]; do
  case $1 in
    --api) API=1;; --db) DB=1;; --sessions) SESS=1;; --js) JS=1;;
    --login) LOGIN=${2:?}; shift;; --oauth) OAUTH=${2:?}; shift;;
    --version) VER=${2:?}; shift;; --log-file) LOGF=${2:?}; shift;; --db-down) DOWN=1;;
    *) echo "unknown flag $1" >&2; exit 2;;
  esac; shift
done
BASE=${BASE%/}
J=$(mktemp); B=$(mktemp); trap 'rm -f "$J" "$B"' EXIT
P=0 F=0 CODE= LOC=
pass() { echo "PASS $1"; P=$((P+1)); }
fail() { echo "FAIL $1 ($2)"; F=$((F+1)); }
newjar() { : >"$J"; }
# r METHOD PATH [curl args]: sets CODE, LOC; body in $B
r() { local m=$1 p=$2 o; shift 2
  o=$(curl -s --max-time 5 -o "$B" -w '%{http_code} %{redirect_url}' -b "$J" -c "$J" -X "$m" "$@" "$BASE$p") || o="000 "
  CODE=${o%% *}; LOC=${o#* }; }
# chk NAME WANT_CODE [NEEDLE_IN_BODY]
chk() { if [ "$CODE" != "$2" ]; then fail "$1" "code $CODE, want $2"
  elif [ -n "${3:-}" ] && ! grep -qF -- "$3" "$B"; then fail "$1" "body lacks: $3"
  else pass "$1"; fi; }
# chkloc NAME WANT_CODE LOC_GLOB
chkloc() { if [ "$CODE" != "$2" ]; then fail "$1" "code $CODE, want $2"
  elif [[ "$LOC" != $3 ]]; then fail "$1" "location '$LOC', want $3"
  else pass "$1"; fi; }

if [ -n "$DOWN" ]; then
  r GET /healthz; chk "healthz db down" 503 '"db":"error"'
  echo "smoke: $P passed, $F failed"; [ "$F" -eq 0 ]; exit
fi

if [ -z "$API" ]; then
  r GET /; chk "web GET /" 200 "Hello, world!"
  HOME_HTML=$(cat "$B")
  css=$(grep -o '/static/css/[A-Za-z0-9_.-]*\.css' <<<"$HOME_HTML" | head -1)
  r GET "${css:-/static/css/output.css}"
  if [ "$CODE" != 200 ] && [ -z "$css" ]; then r GET /static/css/app.css; fi
  chk "web css" 200
  if [ -n "$JS" ] || grep -qF /static/js/app.js <<<"$HOME_HTML"; then r GET /static/js/app.js; chk "web js" 200; fi
  r POST /clicked; chk "web POST /clicked" 200 "Hello, world!"
  r POST /clicked -H 'Sec-Fetch-Site: cross-site'; chk "web cross-site POST blocked" 403
else
  r GET /; chk "api GET /" 200 '"message":"Hello, world!"'
  r POST / -H 'Sec-Fetch-Site: cross-site'; chk "api cross-site POST blocked" 403
fi

r GET /healthz; chk "healthz" 200 '"status":"ok"'
if [ -n "$VER" ]; then
  grep -qF "\"version\":\"$VER\"" "$B" && pass "healthz version" || fail "healthz version" "want \"version\":\"$VER\""
else
  grep -qF '"version"' "$B" && pass "healthz version" || fail "healthz version" "no version"
fi
if [ -n "$DB" ]; then grep -qF '"db":"ok"' "$B" && pass "healthz db" || fail "healthz db" "no \"db\":\"ok\""; fi

if [ -n "$SESS" ]; then
  newjar
  r GET /; chk "sessions first visit" 200 "Visits in this session: 1"
  r GET /; chk "sessions second visit" 200 "Visits in this session: 2"
fi

if [ -n "$LOGIN" ]; then
  newjar; em=${LOGIN%%:*}; pw=${LOGIN#*:}
  r POST /login --data-urlencode "email=$em" --data-urlencode "password=${pw}_wrong"; chk "login wrong password" 422
  r POST /login --data-urlencode "email=$em" --data-urlencode "password=$pw"; chkloc "login ok" 303 '*/account'
  r GET /account; chk "account authed" 200
  r POST /logout; chk "logout" 303
  r GET /account; chkloc "account after logout" 303 '*/login'
fi

if [ -n "$OAUTH" ]; then
  newjar
  r GET /login; lg=$(cat "$B")
  for p in ${OAUTH//,/ }; do
    grep -qF "Sign in with $p" <<<"$lg" && pass "oauth $p button" || fail "oauth $p button" "no 'Sign in with $p'"
    r GET "/auth/$p"
    if [ "$CODE" != 302 ]; then fail "oauth $p redirect" "code $CODE, want 302"; else
      need="state= code_challenge_method=S256"
      case $p in google|microsoft|auth0|keycloak|oidc) need="$need nonce=";; esac
      miss=; for n in $need; do [[ "$LOC" == *"$n"* ]] || miss="$miss $n"; done
      [ -z "$miss" ] && pass "oauth $p redirect" || fail "oauth $p redirect" "missing:$miss"
    fi
    r GET "/auth/$p/callback?state=bad&code=x"; chk "oauth $p bad state" 400
  done
  r GET /auth/nope; chk "oauth unknown provider" 404
fi

if [ -n "$LOGF" ]; then
  grep -qF listening "$LOGF" 2>/dev/null && pass "log file" || fail "log file" "no 'listening' in $LOGF"
fi

echo "smoke: $P passed, $F failed"
[ "$F" -eq 0 ]
