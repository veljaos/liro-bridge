#!/bin/bash
# The Linux sitting: rows 4.1, 4.2 and 4.3 of docs/measure-before-release.md
# and the window protections of SPEC 6.5.2. It does everything but the clicks
# and says each click as one line. The readings go to readings-*.txt here and
# back to the computer that gave the kit. It takes away what it added, but for
# the program itself.
#
#   bash sitting.sh         everything
#   bash sitting.sh card    a real signature, with the card in the reader
set -u
here=$(cd "$(dirname "$0")" && pwd)
from=${LIRO_KIT:-http://10.0.2.2:8090}
log=${XDG_STATE_HOME:-$HOME/.local/state}/liro/logs/bridge.log
audit=${XDG_DATA_HOME:-$HOME/.local/share}/liro/audit
. /etc/os-release
session=${XDG_SESSION_TYPE:-unknown}
what=${1:-all}
out=$here/readings-$ID-$session-$what.txt
: >"$out"

note() { echo "$*" >>"$out"; }
tell() { echo; printf '\033[1m%s\033[0m\n' "$*"; }
verdict() { echo "  $1: $2"; note "$1: $2"; }
enter() { [ -n "${LIRO_UNATTENDED:-}" ] || read -r -p "    Then press Enter here. " _; }

# The program is the one named liro-bridge that another one did not start:
# from login it runs under another command line than from here.
agents() { ps -u "$(id -u)" -o pid=,ppid=,comm= | awk '$3=="liro-bridge"{p[$1]=$2} END{for(i in p)if(!(p[i] in p))print i}'; }
agent() { agents | head -1; }
below() { ps -eo pid=,ppid=,comm= | awk -v r="$1" '{p[$1]=$2;c[$1]=$3} END{for(i in p){j=i;while(j in p&&j!=r)j=p[j];if(j==r&&i!=r)print c[i]}}'; }
chains() { below "$(agent)" | grep -c '^xdg-dbus-proxy'; }
windows() { below "$(agent)" | grep -c '^WebKitWebProces'; }
loglines() { [ -f "$log" ] && wc -l <"$log" || echo 0; }
links() { curl -fsS http://127.0.0.1:8080/links; }
link() { links | tr ',[]{}' '\n' | grep -o 'liro-bridge://[^"]*' | sed 's/\\u0026/\&/g' | grep "$1" | head -1; }

audited() {
	local last
	last=$(cat "$audit"/*.jsonl 2>/dev/null | tail -1 | grep -o '"displayServer":"[^"]*"' | cut -d'"' -f4)
	[ "$last" = "$session" ] && verdict "protection, the display server in the audit entry" "held, $last" || verdict "protection, the display server in the audit entry" "FALSE, '$last' in a session of '$session'"
}

restart_agent() {
	pkill -u "$(id -u)" -x liro-bridge && sleep 2
	setsid /usr/bin/liro-bridge tray >/dev/null 2>&1 </dev/null &
	for _ in $(seq 40); do [ -n "$(agent)" ] && break; sleep 0.25; done
	sleep 2
}

# with_test_server makes the list of authorities the program is started with
# while this runs: the system's and the test server's own certificate. The
# system's list is not touched. Fedora would not take the certificate anyway:
# it is not an authority's.
with_test_server() {
	local system
	for system in /etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem; do [ -s "$system" ] && break; done
	cat "$system" "$here/server/liro-test-server.pem" >"$here/server/authorities.pem"
	export SSL_CERT_FILE=$here/server/authorities.pem
}

# answered waits until the request after line $1 of the log is over, for $2
# quarters of a second, so that a window a person has not answered yet is
# never counted as one left behind.
answered() {
	for _ in $(seq "$2"); do
		tail -n +"$(($1 + 1))" "$log" | grep -q '"cloud: \(no window was shown\|the person did not allow\|the answer was delivered\)' && return 0
		sleep 0.25
	done
	return 1
}

server=
finish() {
	[ -n "$server" ] && kill "$server" 2>/dev/null
	unset SSL_CERT_FILE
	restart_agent
	rm -rf "$here/server"
	note "the test certificate and its key are gone"
	grep -h '"ui: \|"cloud: \|"level":"\(WARN\|ERROR\)"' "$log" 2>/dev/null | tail -80 >"$here/log-tail.txt"
	{ echo; echo "== the program's log, the last lines about windows and links"; cat "$here/log-tail.txt"; } >>"$out"
	curl -fsS -T "$out" "$from/readings/$(basename "$out" | tr A-Z_ a-z-)" && echo "The readings were sent." || echo "The readings are in $out"
}

note "$PRETTY_NAME, session $session, ${XDG_CURRENT_DESKTOP:-no desktop}, $(date -Is)"
[ "$what" = card ] || tell "The card reader must not be connected to this virtual machine in this part."
tell "Your password is asked once, to install the program."
sudo -v || exit 1
if command -v apt-get >/dev/null; then sudo apt-get install -y --allow-downgrades "$here"/liro-bridge_*.deb >"$here/install.txt" 2>&1
else sudo dnf -y install "$here"/liro-bridge-*.rpm >"$here/install.txt" 2>&1 || sudo dnf -y reinstall "$here"/liro-bridge-*.rpm >>"$here/install.txt" 2>&1; fi
[ $? = 0 ] || { tail -5 "$here/install.txt"; note "the package did not install"; tail -20 "$here/install.txt" >>"$out"; curl -fsS -T "$out" "$from/readings/$(basename "$out")"; exit 1; }
verdict "installed" "$(/usr/bin/liro-bridge --version | head -1)"

mkdir -p "$here/server"
"$here/cloudserver" -dir "$here/server" -pdf "$here/test.pdf" -cert-only
openssl x509 -inform der -in "$here/server/liro-test-server.cer" -out "$here/server/liro-test-server.pem"
trap finish EXIT
with_test_server
"$here/cloudserver" -dir "$here/server" -pdf "$here/test.pdf" >"$here/server-said.txt" 2>&1 </dev/null &
server=$!
for _ in $(seq 40); do links >/dev/null 2>&1 && break; sleep 0.25; done
links >/dev/null 2>&1 || { verdict "the test server" "DID NOT START: $(tail -1 "$here/server-said.txt")"; exit 1; }
restart_agent
[ -n "$(agent)" ] || { verdict "the program" "DID NOT START"; exit 1; }

tell "4.2  The link"
handler=$(xdg-mime query default x-scheme-handler/liro-bridge)
[ "$handler" = liro-bridge-open-link.desktop ] && verdict "4.2 the desktop's answer" "held, $handler" || verdict "4.2 the desktop's answer" "FALSE, '$handler'"

if [ "$what" = card ]; then
	xdg-open http://127.0.0.1:8080 >/dev/null 2>&1
	tell "In the browser click Link 1. Allow the browser, then click Dozvoli."
	tell "Choose your certificate, then Odobri, then Potpiši, then type the PIN, then Završi."
	enter
	grep -h ANSWER "$here/server/server-log.txt" | sed 's/^/  /' | tee -a "$out"
	grep -q 'the signature holds' "$here/server/server-log.txt" && verdict "a signature with the card" "held" || verdict "a signature with the card" "FALSE"
	audited
	exit 0
fi

n=$(loglines)
before=$(chains)
if [ -n "${LIRO_UNATTENDED:-}" ]; then
	xdg-open "$(link one-1)" >/dev/null 2>&1
	answered "$n" 80
else
	xdg-open http://127.0.0.1:8080 >/dev/null 2>&1
	tell "In the browser click Link 1. If the browser asks, allow it to open Liro Bridge."
	tell "In the window \"Dozvoliti ovaj server?\" look: is anything cut off, or is there a grey strip?"
	tell "Click Dozvoli. A notification then says why the request was not signed: there is no card here."
	echo "    Waiting for your click..."
	answered "$n" 1200 || verdict "the first request" "nobody answered in five minutes"
	read -r -p "    Was anything cut off, or was there a grey strip? (y/n) " a
	verdict "4.3 the server question, something wrong with it" "the person says: $a"
fi
sleep 2
tail -n +"$((n + 1))" "$log" | grep -q '"cloud: a request was put in front of the person"' && verdict "4.2 a click reached the program" "held" || verdict "4.2 a click reached the program" "FALSE"
[ "$(agents | wc -l)" = 1 ] && verdict "4.2 one program running" "held" || verdict "4.2 one program running" "FALSE"

tell "Protections"
line=$(grep -h 'windows open on this display server' "$log" | tail -1)
got=$(echo "$line" | grep -o '"displayServer":"[^"]*"' | cut -d'"' -f4)
[ "$got" = "$session" ] && verdict "protection, the display server in the log" "held, $got" || verdict "protection, the display server in the log" "FALSE, '$got' in a session of '$session'"

tell "4.1  Ten windows open and close by themselves. Do not click. About a minute."
start=$(chains)
bad=
for i in $(seq 10); do
	n=$(loglines)
	xdg-open "$(link one-1)" >/dev/null 2>&1
	answered "$n" 60 || { bad=1; break; }
	sleep 1
	note "  after window $i: $(chains) chains, $(below "$(agent)" | wc -l) processes below the program"
done
sleep 10
end=$(chains)
if [ -n "$bad" ]; then verdict "4.1" "NOT MEASURED: request $i had no answer. Is the card reader connected to this machine?"
elif [ "$end" -le "$before" ]; then verdict "4.1 left after 11 windows" "held, $before before, $start after the first, $end now"
else verdict "4.1 left after 11 windows" "FALSE, $before before, $end now"; fi

if [ -z "${LIRO_UNATTENDED:-}" ]; then
	setsid /usr/bin/liro-bridge --shell-verb "$here/test.pdf" >/dev/null 2>&1 </dev/null &
	tell "The program opened with test.pdf. Click Dalje once."
	[ "$session" = x11 ] && tell "It must say that other programs can press the buttons in this window (Xorg)." || tell "It must NOT say anything about other programs and Xorg."
	read -r -p "    Did it do so? (y/n) " a
	verdict "protection, what the window says on $session" "the person says: $a"
	tell "Click Otkaži. Then close the window with the X in its corner."
	echo "    Waiting for it to close..."
	for _ in $(seq 600); do [ "$(windows)" = 0 ] && break; sleep 0.5; done
	sleep 10
	audited
	if [ "$(windows)" != 0 ]; then verdict "4.1 after a window a person closed" "NOT MEASURED: a window is still open"
	elif [ "$(chains)" -le "$before" ]; then verdict "4.1 after a window a person closed" "held, $(chains) now"
	else verdict "4.1 after a window a person closed" "FALSE, $before before, $(chains) now"; fi
fi

tell "4.3  The window tests. Windows come and go by themselves. Do not click. About two minutes."
export WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1
[ "$session" = wayland ] && export LIRO_TEST_WAYLAND_DISPLAY=$WAYLAND_DISPLAY
(cd "$here/src/internal/ui" && timeout 200 "$here/ui.test" -test.v) >"$here/ui.txt" 2>&1
(cd "$here/src/cmd/liro-bridge" && timeout 200 "$here/cmd.test" -test.v -test.run '^(TestTheName|TestTheAsk)') >"$here/cmd.txt" 2>&1
unset WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS
# With WebKit's sandbox on. Ubuntu gives it to installed programs only, so there it is not run.
(cd "$here/src/internal/ui" && timeout 60 "$here/ui.test" -test.v -test.run '^TestClosingAWindowLeavesNoDBusProxyBehind$') >"$here/sandbox.txt" 2>&1
for t in ui cmd sandbox; do
	f=$here/$t.txt
	bad=$(grep -c '^--- FAIL' "$f")
	end=$(tail -1 "$f")
	[ "$bad" = 0 ] && [ "$end" = PASS ] && r=held || r=FALSE
	verdict "4.3 $t" "$r, $(grep -c '^--- PASS' "$f") passed, $bad failed, $(grep -c '^--- SKIP' "$f") not run"
	{ grep -B12 '^--- FAIL' "$f"; grep -A3 '^--- SKIP' "$f"; [ "$end" = PASS ] || tail -15 "$f"; } | cut -c1-400 >>"$out"
done
tell "Done."
