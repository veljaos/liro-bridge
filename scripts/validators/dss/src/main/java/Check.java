import eu.europa.esig.dss.diagnostic.DiagnosticData;
import eu.europa.esig.dss.diagnostic.SignatureWrapper;
import eu.europa.esig.dss.diagnostic.TimestampWrapper;
import eu.europa.esig.dss.model.FileDocument;
import eu.europa.esig.dss.model.x509.CertificateToken;
import eu.europa.esig.dss.simplereport.SimpleReport;
import eu.europa.esig.dss.spi.DSSUtils;
import eu.europa.esig.dss.spi.validation.CommonCertificateVerifier;
import eu.europa.esig.dss.spi.x509.CommonTrustedCertificateSource;
import eu.europa.esig.dss.spi.x509.revocation.crl.ExternalResourcesCRLSource;
import eu.europa.esig.dss.validation.SignedDocumentValidator;
import eu.europa.esig.dss.validation.reports.Reports;
import java.io.File;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Arrays;
import java.util.Base64;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * DSS, the EU's own validator, over named PDF files:
 *
 *     java -cp "target/classes;target/lib/*" Check -trust list.xml -crl a.crl a.pdf b.pdf
 *
 * It is given nothing to reach the network with: no address of an issuer, no
 * revocation service, no trusted list but the file named. It prints no name.
 * One line a signature, tab separated: file, signature, whole or NOT WHOLE,
 * level, DSS's own word, its reason, how many timestamps hold.
 */
public class Check {
    public static void main(String[] args) throws Exception {
        PrintStream out = new PrintStream(System.out, true, StandardCharsets.UTF_8);
        CommonCertificateVerifier verifier = new CommonCertificateVerifier();
        verifier.setAIASource(null);
        verifier.setOcspSource(null);
        verifier.setCrlSource(null);
        CommonTrustedCertificateSource trusted = new CommonTrustedCertificateSource();
        for (int i = 0; i < args.length; i++) {
            if (args[i].equals("-trust")) {
                String list = Files.readString(new File(args[++i]).toPath());
                Matcher m = Pattern.compile("<(?:\\w+:)?X509Certificate>([^<]+)<").matcher(list);
                while (m.find()) {
                    try {
                        CertificateToken c = DSSUtils.loadCertificate(Base64.getMimeDecoder().decode(m.group(1)));
                        trusted.addCertificate(c);
                    } catch (RuntimeException e) {
                        // one entry DSS cannot read is one it does not trust
                    }
                }
                verifier.setTrustedCertSources(trusted);
                continue;
            }
            if (args[i].equals("-crl")) {
                verifier.setCrlSource(new ExternalResourcesCRLSource(new FileDocument(args[++i])));
                continue;
            }
            File f = new File(args[i]);
            try {
                one(out, f, verifier);
            } catch (Exception e) {
                out.println(String.join("\t", f.getName(), "-", "NOT WHOLE", "-", "unreadable", e.getClass().getSimpleName(), "-"));
            }
        }
    }

    static void one(PrintStream out, File f, CommonCertificateVerifier verifier) {
        SignedDocumentValidator v = SignedDocumentValidator.fromDocument(new FileDocument(f));
        v.setCertificateVerifier(verifier);
        Reports reports = v.validateDocument();
        SimpleReport simple = reports.getSimpleReport();
        DiagnosticData data = reports.getDiagnosticData();
        if (data.getSignatures().isEmpty()) {
            out.println(String.join("\t", f.getName(), "-", "NOT WHOLE", "-", "no signature", "-", "-"));
        }
        int n = 0;
        for (SignatureWrapper s : data.getSignatures()) {
            boolean whole = s.isSignatureIntact() && s.isSignatureValid() && s.isBLevelTechnicallyValid();
            long stamps = s.getTimestampList().size();
            long held = s.getTimestampList().stream().filter(t -> t.isMessageImprintDataFound() && t.isMessageImprintDataIntact()
                    && t.isSignatureIntact() && t.isSignatureValid()).count();
            // What DSS found changed in the pages after this signature, if anything.
            boolean changed = !s.getPdfUndefinedChanges().isEmpty() || !s.getPdfVisualDifferenceConcernedPages().isEmpty()
                    || !s.getPdfPageDifferenceConcernedPages().isEmpty();
            out.println(String.join("\t", f.getName(), String.valueOf(++n), whole && !changed && held == stamps ? "whole" : "NOT WHOLE",
                    String.valueOf(s.getSignatureFormat()), String.valueOf(simple.getIndication(s.getId())),
                    String.valueOf(simple.getSubIndication(s.getId())), held + "/" + stamps));
            if (System.getProperty("why") != null) {
                // DSS's identifiers are made of names, so whatever could be one is left out.
                java.util.stream.Stream.of(simple.getAdESValidationErrors(s.getId()), simple.getAdESValidationWarnings(s.getId()))
                        .flatMap(java.util.List::stream).map(m -> m.getValue().replaceAll("'[^']*'|\\b[A-Z]+-\\S+", "..."))
                        .distinct().forEach(m -> System.err.println("    " + f.getName() + " " + m));
            }
        }
    }
}
