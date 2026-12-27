#!/usr/bin/env python3
"""Uses the packaged macOS application the way a person would, on CI's Mac.

    build/macos/drive.py <liro-bridge-…-macos.zip> <pictures folder>

There is no Mac here, so this is how macOS is looked at before v1 (D-536).
Everything is done from outside, to the application as it is shipped: it is
unpacked into /Applications, started by LaunchServices and by launchd, and
its buttons are pressed through macOS's own accessibility interface, which is
what a screen reader uses. The application has no way past its approval
screen and was given none for this; the key is made up, in SoftHSM.

Every step stands alone: it says what happened, takes a picture, and the next
one is tried whatever came of it. The table at the end is the result, and the
exit code says whether every step marked "required" held. What only a person,
a reader or a card can show is not here; docs/phases/F13.md lists it.
"""
import json
import os
import pathlib
import plistlib
import re
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request

ZIP, PICTURES = pathlib.Path(sys.argv[1]).resolve(), pathlib.Path(sys.argv[2]).resolve()
APP = pathlib.Path("/Applications/Liro Bridge.app")
EXE = APP / "Contents/MacOS/liro-bridge"
HOME = pathlib.Path.home()
SUPPORT = HOME / "Library/Application Support/Liro"
AGENT = HOME / "Library/LaunchAgents/rs.liro.bridge.plist"
LABEL = "rs.liro.bridge"
WORK = pathlib.Path(os.environ.get("RUNNER_TEMP", "/tmp")) / "drive"
PIN = os.environ.get("LIRO_SOFTHSM_PIN", "")
MODULE = os.environ.get("LIRO_SOFTHSM_MODULE", "")
SIGNER = "Liro F13 Test Signer"
results = []
pictures = 0
past_the_screen = []


def run(*args, timeout=30, **kw):
    try:
        return subprocess.run([str(a) for a in args], capture_output=True, text=True, timeout=timeout, **kw)
    except subprocess.TimeoutExpired:
        return subprocess.CompletedProcess(args, 124, "", "no answer in %d s" % timeout)


def picture(name):
    global pictures
    pictures += 1
    path = PICTURES / ("%02d-%s.png" % (pictures, name))
    try:
        for w in json.loads(script(ROOM)):
            past_the_screen.append("%s: %s" % (path.name, w))
    except Exception as e:  # said, and the last step then does not hold
        past_the_screen.append("%s: not measured: %s" % (path.name, e))
    r = run("screencapture", "-x", path)
    if r.returncode or not path.exists():
        print("   no picture:", r.stderr.strip())
    return path.name


def step(name, required=True):
    """Runs a function as one step: what it returns is what was seen, and an
    exception is a step that did not hold."""
    def wrap(f):
        print("==", name, flush=True)
        try:
            seen, ok = f() or "", True
        except Exception as e:  # each step stands alone
            seen, ok = "%s: %s" % (type(e).__name__, e), False
            picture("failed-" + re.sub(r"[^a-z0-9]+", "-", name.lower())[:40])
        results.append((name, ok, required, str(seen)))
        print("  ", "held" if ok else "DID NOT HOLD", "-", seen, flush=True)
        return f
    return wrap


def script(source, *args, timeout=40):
    r = run("osascript", "-l", "JavaScript", "-e", source, *args, timeout=timeout)
    if r.returncode:
        raise RuntimeError(r.stderr.strip() or "osascript failed")
    return r.stdout.strip()


# The application's windows that run under the Dock, the menu bar or the
# screen's edge, where a person cannot reach their buttons.
ROOM = """
ObjC.import('AppKit');
function run() {
  const s = $.NSScreen.screens.objectAtIndex(0), f = s.frame, v = s.visibleFrame, out = [];
  const left = v.origin.x, right = left + v.size.width;
  const top = f.size.height - v.origin.y - v.size.height, bottom = f.size.height - v.origin.y;
  for (const p of Application('System Events').processes().filter(p => /liro.bridge/i.test(p.name()))) for (const w of p.windows()) {
    const [x, y] = w.position(), [cx, cy] = w.size();
    if (x < left - 1 || y < top - 1 || x + cx > right + 1 || y + cy > bottom + 1)
      out.push(w.name() + ' is at ' + [x, y, x + cx, y + cy] + ', and the room is ' + [left, top, right, bottom]);
  }
  return JSON.stringify(out);
}
"""


# Walks the application's accessibility tree. `press` presses the first thing
# whose name is the text, `press-starting` the first whose name begins with
# it; `read` gives every text there is.
WALK = """
function run(argv) {
  const want = argv[0], mode = argv[1];
  const se = Application('System Events');
  const procs = se.processes.whose({ name: { _contains: 'liro-bridge' } })();
  const more = procs.length ? procs : se.processes.whose({ name: { _contains: 'Liro Bridge' } })();
  const said = [];
  const get = (e, p) => { try { const v = e[p](); return v === null || v === undefined ? '' : String(v); } catch (_) { return ''; } };
  const deadline = Date.now() + 25000;
  function visit(e, depth) {
    if (depth > 40 || Date.now() > deadline) return false;
    const names = [get(e, 'name'), get(e, 'title'), get(e, 'description'), get(e, 'value')].filter(s => s);
    said.push(...names);
    if (mode !== 'read' && names.some(n => mode === 'press' ? n === want : n.startsWith(want))) {
      const role = get(e, 'role');
      if (role !== 'AXWindow' && role !== 'AXWebArea') {
        let t = e;
        for (let i = 0; i < 5; i++) {
          const acts = (() => { try { return t.actions.name(); } catch (_) { return []; } })();
          if (acts.indexOf('AXPress') >= 0) { t.actions.byName('AXPress').perform(); return true; }
          try { t = t.attributes.byName('AXParent').value(); } catch (_) { break; }
        }
      }
    }
    let kids = [];
    try { kids = e.uiElements(); } catch (_) {}
    for (const k of kids) if (visit(k, depth + 1)) return true;
    return false;
  }
  for (const p of more) {
    let ws = [];
    try { ws = p.windows(); } catch (_) {}
    for (const w of ws) if (visit(w, 0)) return 'pressed';
  }
  if (mode !== 'read') throw new Error('nothing named "' + want + '"; there is: ' + Array.from(new Set(said)).join(' | ').slice(0, 900));
  return Array.from(new Set(said)).join('\\n');
}
"""


def texts():
    return script(WALK, "", "read")


def press(name, wait=15, mode="press"):
    end, last = time.time() + wait, None
    while time.time() < end:
        try:
            return script(WALK, name, mode)
        except RuntimeError as e:
            last = e
            time.sleep(1)
    raise last


def see(text, wait=20):
    end, said = time.time() + wait, ""
    while time.time() < end:
        said = texts()
        if text in said:
            return said
        time.sleep(1)
    raise RuntimeError("never saw %r; there is: %s" % (text, said.replace("\n", " | ")[:900]))


def keys(source):
    script("function run(){const s=Application('System Events');%s}" % source)


def pids():
    r = run("pgrep", "-f", str(EXE))
    return [int(p) for p in r.stdout.split()]


def stop():
    for p in pids():
        run("kill", p)
    for _ in range(40):
        if not pids():
            return
        time.sleep(0.25)
    for p in pids():
        run("kill", "-9", p)


def discovery(wait=25):
    end = time.time() + wait
    while time.time() < end:
        try:
            found = json.loads((SUPPORT / "bridge.json").read_text())
            with urllib.request.urlopen("http://127.0.0.1:%d/v2/health" % found["port"], timeout=5) as r:
                r.read()
            return found
        except urllib.error.HTTPError:
            return found
        except Exception:
            time.sleep(0.5)
    raise RuntimeError("no agent answers")


MENU = """
function run(argv) {
  const se = Application('System Events');
  const ps = se.processes.whose({ name: { _contains: 'iro' } })().filter(p => /liro.bridge/i.test(p.name()));
  // The last menu bar is the one at the right, where the icon is.
  for (const p of ps) for (const b of p.menuBars().slice(-1)) for (const i of b.menuBarItems()) {
    if (argv[0] === '') return 'there';
    i.actions.byName('AXPress').perform();
    delay(1);
    const items = i.menus[0].menuItems();
    if (argv[0] === '?') return items.map(m => { try { return m.name(); } catch (_) { return ''; } }).filter(s => s).join(' | ');
    for (const m of items) if (m.name() === argv[0]) { m.actions.byName('AXPress').perform(); return 'chosen'; }
    throw new Error('no such item: ' + items.map(m => m.name()).join(' | '));
  }
  throw new Error('no menu bar item belongs to the application');
}
"""


def close_windows():
    for _ in range(3):
        try:
            keys("s.keyCode(53)")
        except RuntimeError:
            pass
        time.sleep(0.7)


PICTURES.mkdir(parents=True, exist_ok=True)
shutil.rmtree(WORK, ignore_errors=True)
WORK.mkdir(parents=True)


@step("can this machine take pictures and press buttons", required=False)
def _():
    picture("desktop")
    return "accessibility: " + script("function run(){return String(Application('System Events').uiElementsEnabled())}")


@step("install: the download is unpacked into /Applications")
def _():
    shutil.rmtree(APP, ignore_errors=True)
    r = run("ditto", "-x", "-k", ZIP, "/Applications", timeout=120)
    if r.returncode or not EXE.exists():
        raise RuntimeError(r.stderr)
    r = run("codesign", "--verify", "--deep", "--strict", "--verbose=2", APP)
    if r.returncode:
        raise RuntimeError("its signature does not hold together: " + r.stderr.strip())
    return run("codesign", "-dv", APP).stderr.strip().splitlines()[-4:]


@step("Gatekeeper's word on it, as a download", required=False)
def _():
    return run("spctl", "--assess", "--type", "execute", "--verbose=4", APP).stderr.strip()


SUPPORT.mkdir(parents=True, exist_ok=True)
(SUPPORT / "config.json").write_text(json.dumps({
    "locale": "en", "updateCheckEnabled": False, "timestampChoice": "none",
    "signatureLevel": "b-b", "signatureLevelChosen": True, "startWithWindows": True,
    "documentSigningEnabled": True, "pkcs11ModulePath": MODULE}))
for key in ("SOFTHSM2_CONF",):
    if os.environ.get(key):
        run("launchctl", "setenv", key, os.environ[key])


@step("launch: opened as Finder opens it, it runs and answers")
def _():
    r = run("open", APP)
    if r.returncode:
        raise RuntimeError(r.stderr)
    found = discovery()
    if len(pids()) != 1:
        raise RuntimeError("%d processes" % len(pids()))
    return "version %s, port %d" % (found.get("version"), found["port"])


@step("tray: its icon is in the menu bar")
def _():
    script(MENU, "")
    return picture("menu-bar")


@step("tray: its menu")
def _():
    said = script(MENU, "?")
    name = picture("tray-menu")
    keys("s.keyCode(53)")
    for want in ("Open Liro Bridge", "Settings", "Certificates", "View audit log", "Quit"):
        if want not in said:
            raise RuntimeError("the menu says: " + said)
    return name + ": " + said


def menu_window(item, expect, name):
    @step("window: " + item)
    def _():
        script(MENU, item)
        see(expect)
        time.sleep(1)
        shot = picture(name)
        close_windows()
        return shot


menu_window("Settings", "Timestamp", "settings")
menu_window("Certificates", SIGNER, "certificates")
menu_window("View audit log", "Audit log", "audit-log")



PASTE = """
function run() {
  const se = Application('System Events');
  function field(e, depth) {
    if (depth > 40) return null;
    try { if (e.role() === 'AXTextField') return e; } catch (_) {}
    let kids = [];
    try { kids = e.uiElements(); } catch (_) {}
    for (const k of kids) { const f = field(k, depth + 1); if (f) return f; }
    return null;
  }
  for (const p of se.processes().filter(p => /liro.bridge/i.test(p.name()))) for (const w of p.windows()) {
    const f = field(w, 0);
    if (!f) continue;
    f.attributes.byName('AXFocused').value = true;
    delay(0.5);
    se.keystroke('v', { using: 'command down' });
    delay(1);
    return String(f.value());
  }
  throw new Error('no text field in the window');
}
"""


# On macOS it is the Edit menu that makes Cmd+V work. The application had
# none, and this is where it was seen (P29e).
@step("Cmd+V pastes into a field in Settings")
def _():
    subprocess.run(["pbcopy"], input="LIROPASTE", text=True, check=True)
    script(MENU, "Settings")
    see("Timestamp")
    said = script(PASTE)
    close_windows()
    if "LIROPASTE" not in said:
        raise RuntimeError("nothing was pasted; the field says %r" % said)
    return said


pdf = WORK / "ugovor.pdf"


def make_pdf(path):
    objs = [b"<< /Type /Catalog /Pages 2 0 R >>", b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
            b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>"]
    out, at = b"%PDF-1.7\n", []
    for i, o in enumerate(objs, 1):
        at.append(len(out))
        out += b"%d 0 obj\n%s\nendobj\n" % (i, o)
    xref = len(out)
    out += b"xref\n0 4\n0000000000 65535 f \n" + b"".join(b"%010d 00000 n \n" % a for a in at)
    out += b"trailer\n<< /Size 4 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % xref
    path.write_bytes(out)


make_pdf(pdf)


@step("file picker: opened by Browse, a PDF chosen in it")
def _():
    script(MENU, "Open Liro Bridge")
    said = see("Browse...")
    if "trial version" not in said:
        raise RuntimeError("the window does not say this is a trial version: " + said.split("\n")[0])
    picture("main-window")
    press("Browse...")
    time.sleep(3)
    shot = picture("file-picker")
    keys("s.keystroke('g', {using: ['command down', 'shift down']}); delay(1.5); s.keystroke(%s); delay(1.5); s.keyCode(36); delay(1.5); s.keyCode(36)" % json.dumps(str(pdf)))
    see("ugovor.pdf")
    picture("main-window-with-a-document")
    return shot


@step("signing: the approval screen, with the made-up signer")
def _():
    press("Next")
    see(SIGNER)
    shot = picture("approval")
    # The row is one button, named for everything written on it: the signer,
    # what the certificate is for, its issuer and its number.
    press(SIGNER, mode="press-starting")
    time.sleep(1)
    picture("approval-chosen")
    press("Next") if "Next" in texts() else press("Approve")
    return shot


@step("signing: how it will look on the page")
def _():
    said = see("Sign with nothing shown on the page")
    shot = picture("method")
    press("Sign with nothing shown on the page")
    buttons = [b for b in ("Sign", "Approve", "Next") if b in said.split("\n")]
    press(buttons[0])
    return shot


@step("PIN dialog: shown, and typed into")
def _():
    see("Liro Bridge is asking for your card's PIN", 40)
    shot = picture("pin-dialog")
    keys("s.keystroke(%s); delay(0.5); s.keyCode(36)" % json.dumps(PIN))
    return shot


@step("signing: finished, and the document is signed")
def _():
    see("Finished", 60)
    shot = picture("report")
    signed = sorted(WORK.glob("*signed*.pdf"))
    if not signed:
        raise RuntimeError("no signed document beside the original: %s" % [p.name for p in WORK.iterdir()])
    shutil.copy(signed[0], PICTURES / "signed-on-the-mac.pdf")
    close_windows()
    return "%s, %s" % (shot, signed[0].name)


@step("link: a liro-bridge:// link reaches the running agent, which asks about its server")
def _():
    before = pids()
    run("open", "liro-bridge://sign?job=https://primer.invalid/1")
    see("https://primer.invalid")
    shot = picture("server-question")
    press("Do not allow")
    if pids() != before:
        raise RuntimeError("the link started another process: %s, then %s" % (before, pids()))
    return shot


@step("pairing: an application asks, and the window shows its name and a code")
def _():
    port = discovery()["port"]
    body = json.dumps({"applicationName": "Primer ERP", "origin": "https://erp.example.com"}).encode()
    urllib.request.urlopen(urllib.request.Request("http://127.0.0.1:%d/v2/pair/request" % port, body, {"Content-Type": "application/json"}), timeout=15).read()
    said = see("Primer ERP")
    if not re.search(r"\b\d{6}\b", said):
        raise RuntimeError("no six-digit code on the screen")
    shot = picture("pairing")
    press("Deny")
    return shot


@step("login: the entry is written, and launchd starts the agent from it")
def _():
    if not AGENT.exists():
        raise RuntimeError("no " + str(AGENT))
    job = plistlib.loads(AGENT.read_bytes())
    if job["ProgramArguments"][0] != str(EXE):
        raise RuntimeError("it starts %s" % job["ProgramArguments"])
    stop()
    domain = "gui/%d" % os.getuid()
    run("launchctl", "bootout", domain + "/" + LABEL)
    r = run("launchctl", "bootstrap", domain, AGENT)
    if r.returncode:
        raise RuntimeError(r.stderr.strip())
    found = discovery()
    return "port %d, %s" % (found["port"], job["ProgramArguments"][1:])


@step("windows: none of them ran under the Dock or off the screen, in any picture")
def _():
    if past_the_screen:
        raise RuntimeError("; ".join(past_the_screen))
    return "%d pictures" % pictures


@step("tray: Quit ends it, and it stays ended")
def _():
    script(MENU, "Quit")
    for _ in range(40):
        if not pids():
            break
        time.sleep(0.25)
    time.sleep(3)
    if pids():
        raise RuntimeError("still running")
    return "gone"


@step("Gatekeeper: what a person who downloaded it sees at the first opening", required=False)
def _():
    run("xattr", "-r", "-w", "com.apple.quarantine", "0081;00000000;Safari;", APP)
    r = run("open", APP, timeout=15)
    time.sleep(4)
    shot = picture("gatekeeper")
    return shot + ": " + (r.stderr.strip() or "opened; running: %s" % bool(pids()))


stop()
for log in (SUPPORT / "logs").glob("*.log"):
    shutil.copy(log, PICTURES / log.name)

lines = ["| step | | seen |", "|---|---|---|"]
for name, ok, required, seen in results:
    word = "held" if ok else ("DID NOT HOLD" if required else "not shown")
    lines.append("| %s | %s | %s |" % (name, word, seen.replace("|", "/").replace("\n", " ")[:400]))
table = "\n".join(lines)
(PICTURES / "what-was-seen.md").write_text(table + "\n")
print(table)
if os.environ.get("GITHUB_STEP_SUMMARY"):
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as f:
        f.write("## The packaged application, used on a Mac\n\n" + table + "\n")
sys.exit(0 if all(ok for _, ok, required, _ in results if required) else 1)
