#!/usr/bin/env python3
"""The checks before the four validators (docs/v1-validators.md): this
project's own verifier and pyHanko, over a folder of signed documents.

    python scripts/validators/check.py <folder>

Nothing leaves the machine and no name is printed: certificates carry a
person's name, and on a MUP card their JMBG. Exits 1 if any signature is not
whole, so nothing broken is carried to a validator by hand.
"""
import logging
import pathlib
import re
import ssl
import subprocess
import sys

# Python 3.11 cannot read one certificate some Windows stores hold, and stops
# on it while pyHanko loads. Nothing here uses the network.
if hasattr(ssl.SSLContext, "_load_windows_store_certs"):
    ssl.SSLContext._load_windows_store_certs = lambda self, *args: None

from pyhanko.pdf_utils.reader import PdfFileReader  # noqa: E402
from pyhanko.sign.validation import validate_pdf_signature  # noqa: E402

logging.disable(logging.CRITICAL)  # it logs certificates' subjects
ROOT = pathlib.Path(__file__).resolve().parents[2]
folder = pathlib.Path(sys.argv[1]).resolve()
files = sorted(folder.glob("*.pdf"))
if not files:
    sys.exit("no .pdf in " + str(folder))
good = True
for f in files:
    print(f.name)
    ours = subprocess.run(["go", "run", "./scripts/verifypdf", str(f)], cwd=ROOT, capture_output=True, text=True,
                          encoding="utf-8").stdout
    whole = len(re.findall(r"ByteRangeDigestOK +true.*?\n.*SignatureOK +true.*?\n.*SigningCertificateOK +true", ours))
    with f.open("rb") as h:
        signatures = PdfFileReader(h, strict=False).embedded_regular_signatures
        for s in signatures:
            try:
                v = validate_pdf_signature(s)
            except Exception as e:  # a file too broken to be judged is broken
                print("  %-22s NOT WHOLE (%s)" % (s.field_name, type(e).__name__))
                good = False
                continue
            ok = v.intact and v.valid and v.docmdp_ok
            good &= ok
            print("  %-22s %-9s %s, changed since: %s" % (s.field_name, "whole" if ok else "NOT WHOLE", v.coverage.name,
                                                         getattr(v.modification_level, "name", "not judged")))
    good &= whole == len(signatures) > 0
    print("  our verifier: %d of %d whole" % (whole, len(signatures)))
print("every signature is whole" if good else "SOMETHING IS NOT WHOLE: do not take these to the validators")
sys.exit(0 if good else 1)
