#!/usr/bin/env python3
"""Makes the signed documents in this folder, with pyHanko (D-536).

    python testdata/pdfs/made-up/make.py

The project's most important test signs a document somebody else has already
signed and asks whether every signature still holds. It ran only against real
people's documents, which are never committed, so CI never ran it. These have
the shapes measured in those and nobody's data: the people are invented, their
certificates are made here, and the keys are never written down. The program
that signed them is not ours, which is the point of the test.

  tabela.pdf    a plain cross-reference table; one person, then a document
                timestamp. Three %%EOF.
  hibrid.pdf    a table that points to a cross-reference stream, with objects
                kept in an object stream; two people, then a document
                timestamp. Four %%EOF.
  tokovi.pdf    cross-reference streams only, objects in object streams; two
                people, then a document timestamp. Four %%EOF.

Every run makes other keys, so other bytes: it is run when a shape is added,
and not by CI.
"""
import datetime
import io
import pathlib
import zlib

from asn1crypto import keys, x509 as ax
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import rsa
from cryptography.x509.oid import ExtendedKeyUsageOID, NameOID
from pyhanko.pdf_utils.incremental_writer import IncrementalPdfFileWriter
from pyhanko.sign import PdfSignatureMetadata, PdfSigner, PdfTimeStamper, fields, signers
from pyhanko.sign.timestamps import DummyTimeStamper
from pyhanko_certvalidator.registry import SimpleCertificateStore

HERE = pathlib.Path(__file__).resolve().parent
FROM, TO = datetime.datetime(2026, 1, 1), datetime.datetime(2036, 1, 1)


def certificate(names, issuer=None, *, ca=False, stamping=False):
    key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    subject = x509.Name([x509.NameAttribute(o, v) for o, v in names])
    b = (x509.CertificateBuilder().subject_name(subject)
         .issuer_name(issuer[0].subject if issuer else subject)
         .public_key(key.public_key()).serial_number(x509.random_serial_number())
         .not_valid_before(FROM).not_valid_after(TO)
         .add_extension(x509.BasicConstraints(ca=ca, path_length=None), True)
         .add_extension(x509.KeyUsage(digital_signature=stamping, content_commitment=not ca and not stamping,
                                      key_encipherment=False, data_encipherment=False, key_agreement=False,
                                      key_cert_sign=ca, crl_sign=ca, encipher_only=False, decipher_only=False), True))
    if stamping:
        b = b.add_extension(x509.ExtendedKeyUsage([ExtendedKeyUsageOID.TIME_STAMPING]), True)
    return b.sign(issuer[1] if issuer else key, hashes.SHA256()), key


def for_pyhanko(pair):
    cert, key = pair
    return (ax.Certificate.load(cert.public_bytes(serialization.Encoding.DER)),
            keys.PrivateKeyInfo.load(key.private_bytes(serialization.Encoding.DER, serialization.PrivateFormat.PKCS8,
                                                       serialization.NoEncryption())))


ROOT = certificate([(NameOID.COUNTRY_NAME, "RS"), (NameOID.COMMON_NAME, "Izmisljeni izdavalac")], ca=True)
CERTS = SimpleCertificateStore()
CERTS.register(for_pyhanko(ROOT)[0])


def person(common, given, surname):
    cert, key = for_pyhanko(certificate([
        (NameOID.COUNTRY_NAME, "RS"), (NameOID.COMMON_NAME, common),
        (NameOID.GIVEN_NAME, given), (NameOID.SURNAME, surname)], ROOT))
    return signers.SimpleSigner(cert, key, CERTS)


PEOPLE = [person("МИЉАН ТЕСТОЈЕВИЋ 000000000 Sign", "МИЉАН", "ТЕСТОЈЕВИЋ"),
          person("Miljana Testojević", "Miljana", "Testojević")]
STAMPER = DummyTimeStamper(*for_pyhanko(certificate([(NameOID.COUNTRY_NAME, "RS"),
                                                     (NameOID.COMMON_NAME, "Izmisljeni vremenski zig")], ROOT, stamping=True)),
                           CERTS, fixed_dt=datetime.datetime(2026, 6, 1, tzinfo=datetime.timezone.utc))

PAGE = b"BT /F1 14 Tf 72 760 Td (Izmisljen ugovor. Niko ga nije potpisao.) Tj ET"
OBJECTS = {
    1: b"<< /Type /Catalog /Pages 2 0 R >>",
    2: b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
    3: b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 5 0 R /Resources << /Font << /F1 4 0 R >> >> >>",
    4: b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
    5: b"<< /Length %d >>\nstream\n%s\nendstream" % (len(PAGE), PAGE),
}


def stream(head, data):
    data = zlib.compress(data)
    return b"<< %s /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream" % (head, len(data), data)


def base(shape):
    """The document before anybody signed it, written out by hand because no
    library here writes a hybrid one."""
    packed = [] if shape == "tabela" else [4] if shape == "hibrid" else [1, 2, 3, 4]
    out, at = io.BytesIO(), {}
    out.write(b"%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")

    def put(n, body):
        at[n] = out.tell()
        out.write(b"%d 0 obj\n%s\nendobj\n" % (n, body))

    for n in OBJECTS:
        if n not in packed:
            put(n, OBJECTS[n])
    if packed:
        offsets, bodies = [], b""
        for n in packed:
            offsets.append(b"%d %d" % (n, len(bodies)))
            bodies += OBJECTS[n] + b"\n"
        first = b" ".join(offsets) + b"\n"
        put(6, stream(b"/Type /ObjStm /N %d /First %d" % (len(packed), len(first)), first + bodies))
        at[7] = out.tell()
        rows = b"\0\0\0\0\xff"
        for n in range(1, 8):
            if n in packed:
                rows += b"\2" + (6).to_bytes(3, "big") + bytes([packed.index(n)])
            else:
                rows += b"\1" + at[n].to_bytes(3, "big") + b"\0"
        put(7, stream(b"/Type /XRef /Size 8 /W [1 3 1] /Root 1 0 R", rows))
    if shape == "tokovi":
        out.write(b"startxref\n%d\n%%%%EOF\n" % at[7])
        return out.getvalue()
    size = 8 if packed else 6
    table = out.tell()
    out.write(b"xref\n0 %d\n0000000000 65535 f \n" % size)
    for n in range(1, size):
        out.write(b"%010d 00000 n \n" % at[n] if n in at else b"0000000000 65535 f \n")
    out.write(b"trailer\n<< /Size %d /Root 1 0 R%s >>\nstartxref\n%d\n%%%%EOF\n"
              % (size, b" /XRefStm %d" % at[7] if packed else b"", table))
    return out.getvalue()


def make(shape, people):
    data = base(shape)
    for i, who in enumerate(people, 1):
        w = IncrementalPdfFileWriter(io.BytesIO(data), strict=False)
        meta = PdfSignatureMetadata(field_name="Potpis%d" % i, md_algorithm="sha256",
                                    subfilter=fields.SigSeedSubFilter.PADES)
        data = PdfSigner(meta, who, timestamper=STAMPER).sign_pdf(w).getvalue()
    w = IncrementalPdfFileWriter(io.BytesIO(data), strict=False)
    data = PdfTimeStamper(STAMPER, field_name="Zig").timestamp_pdf(w, "sha256").getvalue()
    (HERE / (shape + ".pdf")).write_bytes(data)
    print("%s.pdf: %d bytes, %d %%%%EOF, %d signatures" % (shape, len(data), data.count(b"%%EOF"), data.count(b"/ByteRange")))


make("tabela", PEOPLE[:1])
make("hibrid", PEOPLE)
make("tokovi", PEOPLE)
