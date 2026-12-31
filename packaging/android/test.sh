#!/usr/bin/env bash
# test.sh <debuggable.apk> <screenshot folder>   Tests the app on the connected emulator.
set -euo pipefail
apk=$1 shots=$2 app=com.whatsmcp.app site=http://127.0.0.1:47321
jar=$(mktemp); mkdir -p "$shots"
report() {
  echo "--- processes"; adb shell ps -A -o PID,PPID,NAME,ARGS | grep -i whatsmcp || true
  echo "--- files"; adb shell run-as $app ls -la files files/.config/whatsMCP || true
  echo "--- program log"; adb shell run-as $app cat files/.config/whatsMCP/whatsmcp.log | grep -vi auth_url | tail -30 || true
  echo "--- system log"; adb logcat -d | grep -iE 'whatsmcp|AndroidRuntime|SIGSYS|libc  *:|avc: *denied' | tail -50 || true
}
trap '[ $? = 0 ] || report' EXIT
shot() { adb exec-out screencap -p >"$shots/$1.png"; }
api() { curl -sf -m 20 -b "$jar" "$site/api/$1" ${2:+-d "$2"}; }
state() { api state | python3 -c "import json,sys; s=json.load(sys.stdin); print($1)"; }
wait_for() { for _ in $(seq "$1"); do if eval "$2" 2>/dev/null; then echo "ok: $3"; return; fi; sleep 2; done; echo "FAILED: $3"; shot failed; exit 1; }
answers='curl -sf -m 5 -o /dev/null $site/forgot'
enter() {
  key=$(adb shell run-as $app cat files/.config/whatsMCP/window.key)
  curl -sf -L -c "$jar" -b "$jar" -o /dev/null "$site/open?ticket=$(curl -sf -X POST -H "X-Whatsmcp-Key: $key" $site/ticket)"
}

adb install -r "$apk" >/dev/null
adb shell pm grant $app android.permission.POST_NOTIFICATIONS
adb shell dumpsys deviceidle whitelist +$app >/dev/null
adb forward tcp:47321 tcp:47321
adb shell am start -W -n $app/.MainActivity >/dev/null
wait_for 45 "$answers" "the server starts"
enter; sleep 5; shot 1-start

api password '{"new":"only for this test"}' >/dev/null
wait_for 45 '[ "$(state "s[\"tunnel\"][\"login_url\"][:27]")" = "https://login.tailscale.com" ]' "Tailscale is reached and offers a sign-in"
wait_for 30 'api qr >/dev/null' "WhatsApp is reached and offers a QR code"
sleep 3; shot 2-address

adb shell am start -W -a android.intent.action.VIEW -d whatsmcp://password >/dev/null
sleep 6; shot 3-password

for page in Connect Settings; do
  adb shell am start -W -n $app/.MainActivity >/dev/null; sleep 1
  size=$(adb shell wm size | grep -oE '[0-9]+x[0-9]+' | tail -1); w=${size%x*} h=${size#*x}
  [ $page = Connect ] && x=$((w * 3 / 8)) || x=$((w * 5 / 8))
  adb shell input keyevent KEYCODE_BACK; adb shell am start -W -n $app/.MainActivity >/dev/null; sleep 3
  adb shell input tap $x $((h * 93 / 100)); sleep 2; shot "tab-$page"
done
api test-notification '{}' >/dev/null
wait_for 5 'adb shell dumpsys notification --noredact | grep -q "This is a test"' "a notification appears"

api restart '{}' >/dev/null; sleep 3
wait_for 30 'state "s[\"version\"]" >/dev/null' "after a restart the window still has access"

adb shell "run-as $app sh -c 'kill -9 \$(pgrep -f libwhatsmcp.so | tail -1)'"; sleep 1
wait_for 30 "$answers" "it comes back after a crash"

adb shell input keyevent KEYCODE_SLEEP; adb shell dumpsys battery unplug >/dev/null; adb shell dumpsys deviceidle force-idle >/dev/null; sleep 45
wait_for 3 "$answers" "it still answers with the screen off, in deep sleep mode"
adb shell dumpsys deviceidle unforce >/dev/null; adb shell dumpsys battery reset

api autostart '{"on":"true"}' >/dev/null
adb reboot; adb wait-for-device; sleep 10; adb wait-for-device; adb forward tcp:47321 tcp:47321
wait_for 90 "$answers" "it starts with the phone, without opening the app"

enter; api quit '{}' >/dev/null; sleep 4
wait_for 10 '! adb shell dumpsys activity services $app | grep -q ServiceRecord' "quit ends the service and its notification"
