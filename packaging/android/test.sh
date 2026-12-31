#!/usr/bin/env bash
# test.sh <debuggable.apk> <screenshot folder>   Tests the app on the connected emulator.
set -euo pipefail
apk=$1 shots=$2 app=io.github.julienmutton.chatconnector site=http://127.0.0.1:47321
jar=$(mktemp); mkdir -p "$shots"
report() {
  echo "--- processes"; adb shell ps -A -o PID,PPID,NAME,ARGS | grep -i chatconnector || true
  echo "--- files"; adb shell run-as $app ls -la files files/.config/ChatConnector || true
  echo "--- program log"; adb shell run-as $app cat files/.config/ChatConnector/chatconnector.log | grep -vi auth_url | tail -30 || true
  echo "--- services"; adb shell dumpsys activity services $app | head -40 || true
  echo "--- crashes"; adb logcat -b crash -d | tail -40 || true; adb logcat -d | grep -E "Killing|died|Force stopping" | grep -iE "chatconnector|webview|chrome" | tail -15 || true
  echo "--- system log"; adb logcat -d | grep -iE 'chatconnector|AndroidRuntime|SIGSYS|E Go  ' | tail -25 || true
}
trap '[ $? = 0 ] || report' EXIT
shot() { adb exec-out screencap -p >"$shots/$1.png"; }
api() { curl -sf -m 20 -b "$jar" "$site/api/$1" ${2:+-d "$2"}; }
state() { api state | python3 -c "import json,sys; s=json.load(sys.stdin); print($1)"; }
wait_for() { for _ in $(seq "$1"); do if eval "$2" 2>/dev/null; then echo "ok: $3"; return; fi; sleep 2; done; echo "FAILED: $3"; shot failed; exit 1; }
answers='curl -sf -m 5 -o /dev/null $site/forgot'
enter() {
  key=$(adb shell run-as $app cat files/.config/ChatConnector/window.key)
  curl -sf -L -c "$jar" -b "$jar" -o /dev/null "$site/open?ticket=$(curl -sf -X POST -H "X-Whatsmcp-Key: $key" $site/ticket)"
}

adb install -r "$apk" >/dev/null
# A new phone's Chrome shows its welcome screen first, in a window of its own.
adb shell "echo '_ --disable-fre --no-first-run --no-default-browser-check' >/data/local/tmp/chrome-command-line"
adb shell am set-debug-app --persistent com.android.chrome
adb shell pm grant $app android.permission.POST_NOTIFICATIONS
adb shell dumpsys deviceidle whitelist +$app >/dev/null
adb forward tcp:47321 tcp:47321
adb shell am start -W -n $app/.MainActivity >/dev/null
wait_for 45 "$answers" "the server starts"
enter; sleep 5; shot 1-start
adb shell cmd uimode night yes >/dev/null; sleep 6; shot 1-start-dark; adb shell cmd uimode night no >/dev/null; sleep 6

api password '{"new":"only for this test"}' >/dev/null
wait_for 45 '[ "$(state "s[\"tunnel\"][\"login_url\"][:27]")" = "https://login.tailscale.com" ]' "Tailscale is reached and offers a sign-in"
on_top() { adb shell dumpsys activity activities | grep -m1 topResumedActivity | grep -q "$1"; }
run_js() { # runs JavaScript in the app's window
  adb forward tcp:9222 "localabstract:webview_devtools_remote_$(adb shell pidof $app:window)" >/dev/null
  node --experimental-websocket -e '
    fetch("http://127.0.0.1:9222/json").then(r => r.json()).then(pages => {
      const ws = new WebSocket(pages[0].webSocketDebuggerUrl)
      ws.onopen = () => ws.send(JSON.stringify({ id: 1, method: "Runtime.evaluate", params: { expression: process.argv[1] } }))
      ws.onmessage = m => { const failed = JSON.parse(m.data).result?.exceptionDetails; if (failed) console.error(failed); process.exit(failed ? 1 : 0) }
    })' "$1"
}
# Google Play services restarts now and then on a new phone, and Android closes the window with it.
closed() {
  ! adb shell pidof $app:window >/dev/null &&
    adb logcat -d | grep -E "Killing [0-9]+:$app:window|Process $app:window .*has died" | tail -1 | grep -q FontsProvider
}
in_page() { run_js "$1" || { closed && echo "note: Google Play services closed the window" && adb shell am start -W -n $app/.MainActivity >/dev/null && sleep 6 && run_js "$1"; }; }
server=$(adb shell pgrep libchatconn | tr '\n' ' ')
adb shell "run-as $app sh -c 'kill -9 \$(pidof $app:window)'"; sleep 2
[ -n "$server" ] && [ "$(adb shell pgrep libchatconn | tr '\n' ' ')" = "$server" ] && echo "ok: the server keeps running when Android ends the window" || { echo "FAILED: the server ended with the window"; exit 1; }
adb shell am start -W -n $app/.MainActivity >/dev/null
press_sign_in='document.querySelector("#step form .primary").click(); document.querySelector("#step a.primary").click()'
wait_for 15 "run_js \"\$press_sign_in\" || { adb shell am start -W -n $app/.MainActivity >/dev/null; false; }" "Tailscale can be chosen and its sign-in pressed"
wait_for 10 'on_top chrome' "the Tailscale sign-in opens in the browser"
sleep 5; shot 2-sign-in
# Nobody can sign in here, so the window is told that it happened.
signed_in() {
  on_top chrome && run_js 'window.fetch = (real => async (url, o) => { const r = await real(url, o); return url === "/api/state" ? Response.json({ ...await r.json(), tunnel: { state: "enable", enable_url: "https://login.tailscale.com/f/funnel" } }) : r })(window.fetch)' || return 1
  for _ in $(seq 10); do on_top MainActivity && return; sleep 2; done; return 1
}
sign_in_again() { adb shell am start -W -n $app/.MainActivity >/dev/null; sleep 6; run_js "$press_sign_in"; sleep 5; }
wait_for 3 'signed_in || { closed && sign_in_again; false; }' "the app comes back by itself after the sign-in"
sleep 1; shot 2-signed-in
in_page 'location.reload()'
wait_for 30 'api qr >/dev/null' "WhatsApp is reached and offers a QR code"
sleep 3; shot 2-address
in_page 'androidApp.whatsApps()'
in_page 'if (androidApp.mayRun() !== true) throw "mayRun"'; echo "ok: the page can ask Android about WhatsApp and the battery"

# Reopened each time, because Google Play services can close the window here as well.
wait_for 5 "adb shell am start -W -a android.intent.action.VIEW -d chatconnector://password >/dev/null; sleep 6; on_top MainActivity && in_page 'if (!document.querySelector(\"dialog[open] input[type=password]\")) throw 0'" "the link for a forgotten password opens the app there"
shot 3-password

adb shell am start -W -n $app/.MainActivity >/dev/null; sleep 2
for page in connect settings settings/about; do in_page "document.querySelector('dialog')?.close(); location.hash = '$page'"; sleep 2; shot "tab-${page#*/}"; done
curl -s -m 30 -b "$jar" "$site/api/use-ngrok" -d '{"token":"2wrong"}' | grep -q 'does not accept this authtoken' && echo "ok: ngrok is reached and refuses a wrong key" || { echo "FAILED: ngrok"; exit 1; }
api test-notification '{}' >/dev/null
wait_for 5 'adb shell dumpsys notification --noredact | grep -q "This is a test"' "a notification appears"

api restart '{}' >/dev/null; sleep 3
wait_for 30 'state "s[\"version\"]" >/dev/null' "after a restart the window still has access"

adb shell "run-as $app sh -c 'kill -9 \$(pgrep libchatconn | tail -1)'"; sleep 1
wait_for 30 "$answers" "it comes back after a crash"

adb shell input keyevent KEYCODE_SLEEP; adb shell dumpsys battery unplug >/dev/null; adb shell dumpsys deviceidle force-idle >/dev/null; sleep 45
wait_for 3 "$answers" "it still answers with the screen off, in deep sleep mode"
adb shell dumpsys deviceidle unforce >/dev/null; adb shell dumpsys battery reset

speech=$(adb shell pm path $app | head -1 | sed 's/package://; s/base.apk.*//')
adb shell "run-as $app sh -c '$speech/lib/*/libwhisper.so --help'" 2>&1 | grep -q 'usage:' && echo "ok: the speech program runs" || { echo "FAILED: the speech program"; exit 1; }

api autostart '{"on":"true"}' >/dev/null
adb reboot; adb wait-for-device; sleep 10; adb wait-for-device; adb forward tcp:47321 tcp:47321
wait_for 90 "$answers" "it starts with the phone, without opening the app"

enter; api quit '{}' >/dev/null; sleep 4
wait_for 10 '! adb shell pgrep libchatconn && ! adb shell dumpsys activity services $app | grep -q isForeground=true' "quit ends the server and its notification"
