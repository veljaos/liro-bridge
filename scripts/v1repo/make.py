"""Makes the clean copy of this repository that v1 is published from.

    python scripts/v1repo/make.py <a folder that is not there yet>

It takes what is committed here, leaves out the working record (the phase
documents, session notes, the decision record, this script), rewrites the
sentences that pointed at them, and makes one commit with no history. It
publishes nothing and sets no remote.
"""
import os
import re
import subprocess
import sys

DOCS = ("docs/SPEC.md", "docs/PROTOCOL.md",
        "docs/release-notes-template.md", "docs/guide/")
OUT = (".claude/", "scripts/v1repo/", "scripts/b22probe/", "scripts/localgate/", "scripts/dragreport.")
AUTHOR = ("Liro Bridge", "17175759+veljaos@users.noreply.github.com")
NOTE = """
## The numbers in comments

Comments cite `D-123`, `F7 §2.1`, `P31` and "session 6". They are entries in the
record this program was developed with, which is not published. `SPEC §6.6` is
[`docs/SPEC.md`](docs/SPEC.md).
"""
INTRO = """## 0. How to read this document

These are the rules the program is held to. Where a sentence says *measured*, it
was: against real cards, real certificates and real signed documents. `D-123` and
`F7` point into the record the program was developed with, which is not published.

---

"""


def git(*args, cwd=None, **kw):
    return subprocess.run(["git", *args], cwd=cwd, check=True, stdout=subprocess.PIPE, **kw).stdout


def between(text, start, end, new):
    i, j = text.index(start), text.index(end)
    assert i < j, (start, end)
    return text[:i] + new + text[j:]


def spec(s):
    s = between(s, "## 0. How to use this document", "## 1. What Liro Bridge is", INTRO)
    s = between(s, "## 17. `docs/decisions.md`", "## 18. Hard prohibitions",
                "## 17. The decision record\n\nNot published. The number is kept.\n\n---\n\n")
    s = s[:s.index("\n---\n\n## 19. Phase map")] + "\n"
    for old, new in (
        ("**Corrected in session 33 to describe what the program does (D-433's instruction, [[D-462]]); a draft for the owner, who has not yet read it.**",
         "**Corrected on 2026-10-11 to describe what the program does (D-462).**"),
        ("until session 33 (2026-10-11)", "until 2026-10-11"),
        ("The session 33 draft kept", "The first text of that correction kept"),
    ):
        assert s.count(old) == 1, old
        s = s.replace(old, new)
    s = re.sub(r"[│├─ ]*decisions\.md +#[^\n]*\n", "", s, count=1)
    s = s.replace("`decisions.md`", "the decision record")
    tree = "│   ├── PROTOCOL.md                # generated/maintained from phase F7\n│   └── phases/\n"
    assert tree in s
    s = s.replace(tree, "│   ├── PROTOCOL.md                # the protocol, for programs that call this one\n│   └── guide/                     # the user guide\n")
    s = s.replace("the owner's", "the maintainer's").replace("the owner", "the maintainer")
    return s


def words(s):
    s = re.sub(r"`?docs/decisions\.md`?,? ?(?=D-\d)", "", s)
    s = re.sub(r"`?docs/decisions(-corrections)?\.md`?", "the decision record", s)
    s = re.sub(r"`?docs/phases/(F\w+)\.md`?", r"\1", s)
    s = re.sub(r"`?docs/(v1-validators|f1\d-[\w-]+|s\d\d-predictions|handover[\w-]*|open-items|measure-before-release)\.md`?",
               "the development record", s)
    return s


def main():
    here = git("rev-parse", "--show-toplevel").decode().strip()
    to = os.path.abspath(sys.argv[1])
    if os.path.exists(to):
        sys.exit(f"{to} is already there")
    if git("status", "--porcelain", cwd=here).strip():
        sys.exit("there are uncommitted changes")
    taken = 0
    for line in git("ls-files", "-s", "-z", cwd=here).decode().split("\0"):
        if not line:
            continue
        mode, blob, rest = line.split(" ", 2)
        name = rest.split("\t", 1)[1]
        if name.startswith(OUT) or (name.startswith("docs/") and not name.startswith(DOCS)):
            continue
        data = git("cat-file", "blob", blob, cwd=here)
        try:
            text = None if b"\0" in data else data.decode("utf-8")
        except UnicodeDecodeError:  # a PDF or a certificate with no zero byte in it
            text = None
        if text is not None:
            if name == "docs/SPEC.md":
                text = spec(text)
            elif name == "README.md":
                text = text.replace("\n## Contact\n", NOTE + "\n## Contact\n")
                assert NOTE in text
            data = words(text).encode("utf-8")
        if name == "docs/release-notes-template.md":
            data = git("cat-file", "blob", "HEAD:docs/release-notes-v1.md", cwd=here)
        path = os.path.join(to, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as f:
            f.write(data)
        taken += 1
    git("init", "-q", "-b", "master", cwd=to)
    git("config", "user.name", AUTHOR[0], cwd=to)
    git("config", "user.email", AUTHOR[1], cwd=to)
    git("config", "core.autocrlf", "false", cwd=to)
    git("add", "-A", cwd=to)
    for line in git("ls-files", "-s", "-z", cwd=here).decode().split("\0"):
        if line.startswith("100755") and os.path.exists(os.path.join(to, line.split("\t", 1)[1])):
            git("update-index", "--chmod=+x", line.split("\t", 1)[1], cwd=to)
    git("commit", "-q", "-m", "Liro Bridge 1.0", cwd=to)
    print(f"{taken} files in {to}, one commit: {git('rev-parse', '--short', 'HEAD', cwd=to).decode().strip()}")


if __name__ == "__main__":
    main()
