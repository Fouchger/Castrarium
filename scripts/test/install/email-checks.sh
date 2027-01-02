#!/usr/bin/env bash
# Castrarium e-mail checks, host half (M- checks): reads the test mailbox (Mailpit) after email-sweep.js has run in the browser
# and finishes the flows that need the mails: password reset link, generated password, test message. Disposable install only.
#   APP=http://127.0.0.1:6990 MAILPIT=http://127.0.0.1:6986 bash email-checks.sh
# Mailpit: axllent/mailpit, SMTP 1025 (no encryption), UI/API 8025. Every password here is a made-up test value.
# Needs curl, grep, sed. It sends no e-mail itself; it completes one reset and signs in as the two sweep users.
# Afterwards run `await window.__emailCleanup()` in the browser tab to delete the users and switch e-mail off.
set -u
APP=${APP:-http://127.0.0.1:6990}
MAILPIT=${MAILPIT:-http://127.0.0.1:6986}
pass=0; fail=0
ok()  { pass=$((pass+1)); echo "PASS $1"; }
bad() { fail=$((fail+1)); echo "FAIL $1 ${2:-}"; }
chk() { if [ "$2" = 1 ]; then ok "$1"; else bad "$1" "${3:-}"; fi; }
J='Content-Type: application/json'
msgs=$(curl -s "$MAILPIT/api/v1/messages?limit=200") && [ -n "$msgs" ] || { echo "cannot reach Mailpit at $MAILPIT"; exit 2; }
body() { curl -s "$MAILPIT/api/v1/message/$1" | sed 's/\\r\\n/\n/g; s/\\n/\n/g'; }
# id of the newest message to an address (Mailpit lists newest first)
idfor() { curl -s "$MAILPIT/api/v1/search?query=to:$1" | grep -o "\"ID\":\"[^\"]*\"" | head -1 | cut -d"\"" -f4; }

# M-01 the test message
t=$(idfor owner@castrarium.test); [ -n "${OWNER_MAIL:-}" ] && t=$(idfor "$OWNER_MAIL")
if [ -n "$t" ]; then n=$(body "$t" | grep -c "test message from Castrarium"); chk "M-01 test message arrived (from the set sender)" $([ "$n" -ge 1 ] && echo 1 || echo 0); else echo "SKIP M-01 (set OWNER_MAIL=<owner address> to check the test message)"; fi
# M-02 generated password mail
g=$(idfor sweep-gen@castrarium.test)
[ -n "$g" ] && ok "M-02 the new-account mail to sweep-gen@ arrived" || bad "M-02 no mail to sweep-gen@"
gb=$(body "$g")
echo "$gb" | grep -q "Address:  $APP" && ok "M-03 it names the application address" || bad "M-03 application address missing"
echo "$gb" | grep -q "Email:    sweep-gen@castrarium.test" && ok "M-04 it names the login email" || bad "M-04 login email missing"
pw=$(echo "$gb" | sed -n 's/^Password: *//p' | tr -d '\r ' | head -1)
[ "${#pw}" -ge 12 ] && ok "M-05 it carries a generated password (${#pw} characters)" || bad "M-05 no generated password"
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$APP/api/v1/auth/local" -H "$J" -d "{\"email\":\"sweep-gen@castrarium.test\",\"password\":\"$pw\"}")
[ "$code" = 200 ] && ok "M-06 the generated password signs in" || bad "M-06 generated password refused ($code)"
# M-07.. reset mail
r=$(idfor sweep-reset@castrarium.test)
[ -n "$r" ] && ok "M-07 the reset mail to sweep-reset@ arrived" || bad "M-07 no reset mail"
rb=$(body "$r")
link=$(echo "$rb" | grep -o "$APP/resetpassword/[A-Za-z0-9_-]*" | head -1)
[ -n "$link" ] && ok "M-08 the reset mail carries a link under the Application URL" || bad "M-08 no reset link"
echo "$rb" | grep -q "one hour" && ok "M-09 it says the link works once, for one hour" || bad "M-09 validity text missing"
[ "$(curl -s -o /dev/null -w '%{http_code}' "$link")" = 200 ] && ok "M-10 the link opens the Choose a new password page" || bad "M-10 link did not open"
tok=${link##*/}
post() { curl -s -o /dev/null -w '%{http_code}' -X POST "$APP/api/v1/auth/reset-password/$tok" -H "$J" -d "{\"password\":\"$1\"}"; }
[ "$(post abc)" = 400 ] && ok "M-11 a too short new password is refused (400)" || bad "M-11 short password accepted"
[ "$(post Sweep-New-Pw-3)" = 200 ] && ok "M-12 the link sets the new password (200)" || bad "M-12 reset failed"
[ "$(post Sweep-Other-Pw-4)" = 404 ] && ok "M-13 the link works only once (404 on reuse)" || bad "M-13 link reusable"
sign() { curl -s -o /dev/null -w '%{http_code}' -X POST "$APP/api/v1/auth/local" -H "$J" -d "{\"email\":\"sweep-reset@castrarium.test\",\"password\":\"$1\"}"; }
[ "$(sign Sweep-New-Pw-3)" = 200 ] && ok "M-14 the new password signs in" || bad "M-14 new password refused"
[ "$(sign Sweep-Only-Pw-2)" = 403 ] && ok "M-15 the old password is refused" || bad "M-15 old password still works"
n=$(echo "$msgs" | grep -o '"To":\[{"Name":"[^"]*","Address":"nobody@castrarium.test"' | wc -l)
[ "$n" = 0 ] && ok "M-16 no mail was sent for the unknown address" || bad "M-16 mail sent to an unknown address"
echo; echo "e-mail host checks: $pass passed, $fail failed"; [ "$fail" = 0 ]
