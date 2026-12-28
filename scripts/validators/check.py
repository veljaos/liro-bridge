#!/usr/bin/env python3
"""The validators that run on this computer (docs/v1-validators.md): the EU's
DSS, pyHanko and Poppler's pdfsig, and this project's own verifier beside them.

    python scripts/validators/check.py <folder>             every .pdf in it
    python scripts/validators/check.py <folder> --crl FILE  and an issuer's list
    python scripts/validators/check.py --try                documents made with the
                                                            test certificate, and
                                                            each of them broken

No document and no name leaves the machine, and no name is printed:
certificates carry a person's name, and on a MUP card their JMBG. DSS is given
no way to reach the network. Exits 1 if any validator finds any signature not
whole; with --try, if one accepts what was broken on purpose.

Needs, once: Java 17 or later and "mvn package" in scripts/validators/dss; pip
install pyhanko; pdfsig (poppler-utils) on the PATH or in WSL.
"""
import io
import json
import logging
import os
import pathlib
import re
import shutil
import ssl
import subprocess
import sys
import tempfile

# Python 3.11 cannot read one certificate some Windows stores hold, and stops
# on it while pyHanko loads. Nothing here uses the network.
if hasattr(ssl.SSLContext, "_load_windows_store_certs"):
    ssl.SSLContext._load_windows_store_certs = lambda self, *args: None

from asn1crypto import cms  # noqa: E402
from pyhanko.pdf_utils import generic  # noqa: E402
from pyhanko.pdf_utils.incremental_writer import IncrementalPdfFileWriter  # noqa: E402
from pyhanko.pdf_utils.reader import PdfFileReader  # noqa: E402
from pyhanko.sign.validation import validate_pdf_signature, validate_pdf_timestamp  # noqa: E402

logging.disable(logging.CRITICAL)  # it logs certificates' subjects
sys.stdout.reconfigure(encoding="utf-8")
ROOT = pathlib.Path(__file__).resolve().parents[2]
DSS = ROOT / "scripts/validators/dss/target"
TRUSTED_LIST = ROOT / "internal/trust/tsl/seed/TSL-RS.xml"


def run(*args, **kw):
    return subprocess.run([str(a) for a in args], cwd=ROOT, capture_output=True, text=True, encoding="utf-8",
                          errors="replace", **kw)


# Each validator answers {file name: [(whole?, its own words) for each signature]}.

def document_timestamp(data, part):
    """Whether the hole verifypdf names belongs to one."""
    hole = sum(int(x) for x in re.search(r"/ByteRange +\[(\d+) (\d+)", part).groups())
    return b"/ETSI.RFC3161" in data[data.rindex(b" obj", 0, hole):data.index(b"endobj", hole)]


def ours(files, _):
    answers = {}
    exe = pathlib.Path(tempfile.mkdtemp()) / "verifypdf.exe"
    built = run("go", "build", "-o", exe, "./scripts/verifypdf")
    if built.returncode:
        sys.exit("verifypdf: " + built.stderr)
    for f in files:
        parts = run(exe, f).stdout.split("\nsignature ")[1:]
        data = f.read_bytes()
        answers[f.name] = [(None, "a document timestamp, which it does not read") if document_timestamp(data, p) else
                           (None, "a timestamp with a digest it does not read") if "other than SHA-256" in p
                           and re.search(r"ByteRangeDigestOK +true(.|\n)*SignatureOK +true(.|\n)*SigningCertificateOK +true", p) else
                           (all(re.search(k + r" +true", p) for k in ("ByteRangeDigestOK", "SignatureOK", "SigningCertificateOK"))
                            and not re.search(r"TimestampOK +false", p),
                            "timestamp" if re.search(r"HasTimestamp +true", p) else "no timestamp") for p in parts]
    shutil.rmtree(exe.parent)
    return answers


def pyhanko(files, _):
    answers = {}
    for f in files:
        rows = answers[f.name] = []
        try:
            reader = PdfFileReader(io.BytesIO(f.read_bytes()), strict=False)
            signatures = reader.embedded_signatures
        except Exception as e:
            rows.append((False, type(e).__name__))
            continue
        for s in signatures:
            try:
                if s.sig_object.get("/SubFilter") == "/ETSI.RFC3161":
                    v = validate_pdf_timestamp(s)
                    rows.append((v.intact and v.valid, "document timestamp"))
                    continue
                v = validate_pdf_signature(s)
                stamp = v.timestamp_validity
                level = getattr(v.modification_level, "name", "not judged")
                rows.append((bool(v.intact and v.valid and v.docmdp_ok and (stamp is None or (stamp.intact and stamp.valid))),
                             "%s, changed since: %s, %s" % (v.coverage.name, level, "timestamp" if stamp else "no timestamp")))
            except Exception as e:  # too broken to be judged is broken
                if "must be /DocTimeStamp" in str(e):  # another program's label, not damage
                    rows.append((None, "a document timestamp labelled as a signature, which it does not judge"))
                    continue
                rows.append((False, type(e).__name__))
    return answers


def dss(files, crls):
    if not (DSS / "lib").is_dir():
        sys.exit("DSS is not built: run mvn package in scripts/validators/dss")
    args = ["-trust", TRUSTED_LIST]
    for c in crls:
        args += ["-crl", c]
    p = run("java", "-Xmx2g", "-cp", os.pathsep.join([str(DSS / "classes"), str(DSS / "lib" / "*")]), "Check", *args, *files)
    answers = {f.name: [] for f in files}
    for line in p.stdout.splitlines():
        name, n, whole, level, word, why, stamps = line.split("\t")
        answers[name].append((whole == "whole", "%s, %s %s, timestamps %s" % (level, word, "" if why == "null" else why, stamps)))
    if p.returncode or not all(answers.values()):
        sys.exit("DSS did not finish: " + p.stderr[-600:])
    return answers


def pdfsig(files, _):
    here = shutil.which("pdfsig")
    answers = {}
    for f in files:
        if here:
            out = run(here, "-nocert", f).stdout
        else:
            path = "/mnt/%s%s" % (f.drive[0].lower(), f.as_posix()[2:])
            out = run("wsl.exe", "-d", "Ubuntu", "--cd", "/", "--", "env", "HOME=/nonexistent", "pdfsig", "-nocert", path).stdout
        rows = answers[f.name] = []
        for part in re.split(r"Signature #\d+:", out)[1:]:
            said = re.search(r"Signature Validation: (.*)", part)
            # It does not read a document timestamp, and says so by leaving
            # everything about it unknown.
            if re.search(r"Signature Type: (unknown|ETSI\.RFC3161)", part) and not (said and "Mismatch" in said[1]):
                rows.append((None, "a document timestamp, which it does not read"))
                continue
            rows.append((bool(said and said[1].strip() == "Signature is Valid."), said[1].strip() if said else "says nothing"))
        if not rows:
            rows.append((False, "no signature found"))
    return answers


VALIDATORS = {"DSS": dss, "pyHanko": pyhanko, "pdfsig": pdfsig, "ours": ours}


def show(files, crls=(), quiet=False):
    """Every validator's word on every file: {validator: {file: whole?}}."""
    words = {}
    for name, ask in VALIDATORS.items():
        answers = ask(files, crls)
        words[name] = {f: bool(rows) and all(w is not False for w, _ in rows) for f, rows in answers.items()}
        for f, rows in answers.items():
            for i, (w, said) in enumerate(rows, 1):
                if not quiet:
                    print("%-14s %-8s %d  %-10s %s" % (f, name, i, {True: "whole", False: "NOT WHOLE", None: "-"}[w], said))
    return words


# ---- --try: documents of our own, and each of them broken ----

PLAN = {  # as docs/v1-validators.md asks the owner for them
    "A.pdf": ("testdata/pdfs/blank.pdf", True, True),
    "B.pdf": ("testdata/pdfs/blank.pdf", False, False),
    "C.pdf": ("testdata/pdfs/made-up/tokovi.pdf", True, True),
    "D.pdf": ("testdata/pdfs/made-up/tokovi.pdf", False, True),
}
POSTA_TEST = {"tsaUser": "Test.Korisnik", "tsaPassword": "123456"}  # published by Pošta (SPEC 12.7)


def sign(work):
    """The four documents, signed by this program with a key made here."""
    exe = work / "liro-soft.exe"
    for args in (("go", "build", "-tags", "softtoken", "-o", exe, "./cmd/liro-bridge"),
                 ("go", "run", "./scripts/gentestkeys", work / "key")):
        p = run(*args)
        if p.returncode:
            sys.exit(p.stderr)
    home = work / "home" / "Liro"  # never this person's own settings
    home.mkdir(parents=True)
    (home / "config.json").write_text(json.dumps(POSTA_TEST))
    env = dict(os.environ, LOCALAPPDATA=str(home.parent), LIRO_SOFTTOKEN_P12=str(work / "key" / "test.p12"),
               LIRO_SOFTTOKEN_PASSWORD="liro-softtoken-test")
    listed = json.loads(run(exe, "certs", "--json", env=env).stdout)
    key = next(c["thumbprint"] for c in listed["certificates"] if c.get("isTestKey"))
    out = work / "signed"
    out.mkdir()
    for name, (source, stamped, visible) in PLAN.items():
        args = [exe, "sign-no-consent", "--in", ROOT / source, "--out", out / name, "--thumbprint", key]
        args += ["--level", "b-t", "--tsa", "https://test-tsa.ca.posta.rs/timestamp1"] if stamped else ["--on-tsa-failure", "b-b"]
        p = run(*args, *(["--stamp"] if visible else []), env=env)
        if p.returncode:
            sys.exit("%s was not signed: %s" % (name, p.stderr))
    return sorted(out.glob("*.pdf"))


def other_digit(data, at):
    assert data[at:at + 1].isdigit()
    return data[:at] + (b"1" if data[at:at + 1] != b"1" else b"2") + data[at + 1:]


def one_byte_of_the_text(data):
    """The page a point wider or narrower, or, where the page is packed away,
    a second of the time the first signature states. The document stays
    readable, so whoever rejects it does so for the signature."""
    m = re.search(rb"/MediaBox\s*\[\s*\d+\s+\d+\s+\d+", data) or re.search(rb"/M\s*\(D:\d{14}", data)
    return other_digit(data, m.end() - 1)


def one_byte_of_the_signature(data):
    a, b, c, _ = [int(x) for x in re.findall(rb"/ByteRange\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s+(\d+)", data)[-1]]
    hole = data[a + b:c].strip(b"<>")
    value = cms.ContentInfo.load(bytes.fromhex(hole.decode()))["content"]["signer_infos"][0]["signature"].native
    at = data.lower().index(value.hex().encode(), a + b) + 100
    return data[:at] + (b"0" if data[at:at + 1] != b"0" else b"1") + data[at + 1:]


def text_added_later(data):
    name, d = generic.pdf_name, generic.DictionaryObject
    w = IncrementalPdfFileWriter(io.BytesIO(data), strict=False)
    font = d({name("/Type"): name("/Font"), name("/Subtype"): name("/Type1"), name("/BaseFont"): name("/Helvetica")})
    page = w.find_page_for_modification(0)[0].get_object()
    page["/Resources"] = d({name("/Font"): d({name("/F1"): font})})
    page["/Contents"] = w.add_object(generic.StreamObject(stream_data=b"BT /F1 20 Tf 72 400 Td (Dodato posle potpisa) Tj ET"))
    w.update_container(page)
    out = io.BytesIO()
    w.write(out)
    return out.getvalue()


BREAKS = {"text": one_byte_of_the_text, "signature": one_byte_of_the_signature, "added": text_added_later}
# pdfsig says only that a signature does not cover the whole file, which is
# true of every honest earlier signature too.
CANNOT = {("pdfsig", "added"), ("ours", "added")}


def try_them():
    work = pathlib.Path(tempfile.mkdtemp(prefix="liro-validators-"))
    good = True
    try:
        files = sign(work)
        for name, words in show(files).items():
            for f, whole in words.items():
                if not whole:
                    good = False
                    print("FALSE: %s does not accept %s" % (name, f))
        broken = work / "broken"
        broken.mkdir()
        for f in files:
            for how, change in BREAKS.items():
                (broken / ("%s-%s.pdf" % (f.stem, how))).write_bytes(change(f.read_bytes()))
        print()
        for name, words in show(sorted(broken.glob("*.pdf")), quiet="-v" not in sys.argv).items():
            for how in BREAKS:
                accepted = [f for f, whole in words.items() if whole and f.endswith(how + ".pdf")]
                known = (name, how) in CANNOT
                good &= known or not accepted
                print("broken, %-10s %-8s %s" % (how, name, "rejects all %d" % len(files) if not accepted else
                                                 ("cannot tell: " if known else "FALSE, accepts: ") + ", ".join(accepted)))
    finally:
        if "--keep" in sys.argv:
            print("kept in", work)
        else:
            shutil.rmtree(work, ignore_errors=True)
    print("\nthe validators can be used" if good else "\nSOMETHING IS WRONG WITH THE CHECK ITSELF")
    return good


def main():
    args = sys.argv[1:]
    if "--try" in args:
        sys.exit(0 if try_them() else 1)
    crls = [pathlib.Path(args[i + 1]).resolve() for i, a in enumerate(args) if a == "--crl"]
    files = sorted(pathlib.Path(args[0]).resolve().glob("*.pdf")) if args else []
    if not files:
        sys.exit("no .pdf there")
    good = all(all(w.values()) for w in show(files, crls).values())
    print("\nevery signature is whole" if good else "\nSOMETHING IS NOT WHOLE: ours to look at before anything else")
    sys.exit(0 if good else 1)


main()
