package guards

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // see identityOf
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The rule behind this file (D-525, D-530): **a value in this repository
// that names or numbers a person is made up, and is obviously so.**
//
// The guards that existed could not see it broken. subjects_test.go
// watches scripts/ for a subject being printed and skips _test.go;
// internal/logcheck reads what the program writes. Neither reads a
// fixture being *defined*, and that is where a real person's national
// identity number sat from the first commit.
//
// Three checks, because no one of them is enough:
//
//   - every identity-shaped number, in code and in committed
//     certificates, is one declared here;
//   - every value assigned to a certificate's name field is one declared
//     here;
//   - and, on a machine that holds the real documents, none of the
//     identities in those documents is anywhere in the tree. This is the
//     only one that can tell a real name from a made-up one. It skips
//     where the documents are not, CI included.
//
// **Nothing here prints what it found, only where.** A failure lands in a
// CI log, and the value may be somebody's.

// madeUpNumbers are the 13-digit values that may appear in code and
// fixtures. None is a possible national identity number: the date or the
// check digit is wrong in every one, which TestTheDeclaredNumbersAreNobodys
// holds them to.
var madeUpNumbers = map[string]string{
	"0000000000000": "every fixture's",
	"0101990710006": "logcheck's and its tests': a plausible date, a wrong check digit",
	"0101990710099": "verifypdf's test, the same",
}

// notIdentityNumbers are 13-digit values that are something else.
var notIdentityNumbers = map[string]string{
	"1099511628211": "the FNV-1a 64-bit prime",
}

// madeUpPeople are the names a fixture may give a person.
var madeUpPeople = map[string]bool{
	"Миљан Тестојевић": true, "Tedžvel Teštović": true, "Miran Testovanović": true,
	"Test Expired": true, "Test Testić": true, "Test Signer": true,
	"Петар Петровић": true, "Petar Petrović": true, "Petar Božić": true,
	"Ana Petrović": true, "Ana": true, "Bojan": true,
}

// notPeople are the name fields' other values: keys, authorities and
// labels that no reader would take for a person.
var notPeople = map[string]bool{
	"Test": true, "Test Key": true, "Test CA": true, "leaf": true, "Responder": true,
	"Chain Test Leaf": true, "Some Legacy CN": true, "Verify Test Signer": true,
	"Holder With A Large CRL": true, "Holder Without Evidence": true,
	"Liro Bridge Golden Test Key": true, "Liro Bridge Test Signer": true,
	"Liro Bridge Soft Token (TEST - never a real signature)": true,
	"MUP Gradjani CA 4": true, "Sertifikat za potpis": true,
	"cli.RunSignWithoutConsent test signer": true, "stand-in signer": true,
	"stand-in Pošta Srbije CA 1": true, "stand-in Pošta Srbije TSA 1": true, "stand-in Pošta signer": true,
	"pades.SignDocument test CA": true, "pades.SignDocument test TSA": true,
	"pades.SignDocument test signer": true, "pades.SignDocument unchained signer": true,
}

// thisFile is skipped by the text checks: it is the declaration.
const thisFile = "scripts/guards/identities_test.go"

type treeFile struct {
	path string // slash-separated, from the repository root
	body []byte
}

var skippedDirs = map[string]bool{".git": true, "node_modules": true, "dist": true, "local": true, ".claude": true, "liro-demo": true}

// tree reads every file a person writes or commits as a fixture. The
// directories named local, and liro-demo, are never committed (.gitignore) and are where
// the real documents live.
func tree(t *testing.T, exts ...string) []treeFile {
	t.Helper()
	want := map[string]bool{}
	for _, e := range exts {
		want[e] = true
	}
	root := filepath.Join("..", "..")
	var out []treeFile
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if skippedDirs[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == thisFile || !want[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, treeFile{rel, b})
		return nil
	})
	if err != nil {
		t.Fatalf("reading the tree: %v", err)
	}
	// A walk that found nothing would pass every check below.
	if len(out) == 0 {
		t.Fatalf("no file with any of %v under %s: this measured nothing", exts, root)
	}
	return out
}

var codeExts = []string{".go", ".py", ".mjs", ".js", ".ts", ".ps1", ".sh", ".json"}

var digitRun = regexp.MustCompile(`[0-9]+`)

// thirteenDigitRuns returns the offset and value of every run of exactly
// 13 digits that is not part of a longer word, a hex string or a decimal
// fraction. A PNORS- prefix counts as a boundary.
func thirteenDigitRuns(b []byte) map[int]string {
	out := map[int]string{}
	for _, loc := range digitRun.FindAllIndex(b, -1) {
		if loc[1]-loc[0] != 13 {
			continue
		}
		if loc[0] > 0 && (isWord(b[loc[0]-1]) || b[loc[0]-1] == '.') {
			continue
		}
		if loc[1] < len(b) && isWord(b[loc[1]]) {
			continue
		}
		out[loc[0]] = string(b[loc[0]:loc[1]])
	}
	return out
}

func isWord(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

// couldBeSomebodys says whether n has a possible birth date and the right
// check digit: whether it could be a real national identity number.
func couldBeSomebodys(n string) bool {
	d := make([]int, 13)
	for i := range d {
		d[i] = int(n[i] - '0')
	}
	day, month := d[0]*10+d[1], d[2]*10+d[3]
	if day < 1 || day > 31 || month < 1 || month > 12 {
		return false
	}
	sum := 0
	for i := 0; i < 6; i++ {
		sum += (7 - i) * (d[i] + d[i+6])
	}
	check := 11 - sum%11
	if check > 9 {
		check = 0
	}
	return check == d[12]
}

func lineOf(b []byte, off int) string { return itoa(bytes.Count(b[:off], []byte("\n")) + 1) }

func report(t *testing.T, what string, bad []string) {
	t.Helper()
	if len(bad) == 0 {
		return
	}
	sort.Strings(bad)
	t.Errorf("%s, in %d place(s). The value is not printed here on purpose:\n  %s", what, len(bad), strings.Join(bad, "\n  "))
}

func TestEveryIdentityNumberInCodeIsDeclaredMadeUp(t *testing.T) {
	var bad []string
	for _, f := range tree(t, codeExts...) {
		for off, n := range thirteenDigitRuns(f.body) {
			if _, ok := madeUpNumbers[n]; ok {
				continue
			}
			if _, ok := notIdentityNumbers[n]; ok {
				continue
			}
			bad = append(bad, f.path+":"+lineOf(f.body, off))
		}
	}
	report(t, "a 13-digit number that madeUpNumbers does not declare", bad)
}

// TestNoDocumentCarriesAPossibleIdentityNumber is the looser rule for
// prose, which quotes numbers this repository does not define: none may
// be one that could belong to somebody.
func TestNoDocumentCarriesAPossibleIdentityNumber(t *testing.T) {
	var bad []string
	for _, f := range tree(t, ".md", ".html", ".txt", ".yml", ".yaml", ".csv") {
		for off, n := range thirteenDigitRuns(f.body) {
			if couldBeSomebodys(n) {
				bad = append(bad, f.path+":"+lineOf(f.body, off))
			}
		}
	}
	report(t, "a number with a possible birth date and a correct check digit", bad)
}

func TestTheDeclaredNumbersAreNobodys(t *testing.T) {
	for n, why := range madeUpNumbers {
		if couldBeSomebodys(n) {
			t.Errorf("the number declared for %q has a possible date and a correct check digit: it could be somebody's", why)
		}
	}
	// The control: the arithmetic can say yes. Built here rather than
	// written out, from the made-up one and the digit that would fix it.
	yes := 0
	for d := byte('0'); d <= '9'; d++ {
		if couldBeSomebodys("010199071000" + string(d)) {
			yes++
		}
	}
	if yes != 1 {
		t.Fatalf("%d of the ten check digits were accepted, want exactly 1: the check digit is not being checked", yes)
	}
}

// nameField matches a certificate's or a key's name being given a value,
// in any of the shapes the code uses.
var nameField = regexp.MustCompile(`(?i)\b(?:commonName|givenName|surname|displayName|signerName|tokenLabel|certificateLabel|cyrillicSignerName|mupShapedGivenName|mupShapedSurname)\b["']?\s*(?::=|[:=])\s*["'` + "`" + `]([^"'` + "`" + `]{3,})["'` + "`" + `]`)

// nameAttribute matches the same thing written as an X.509 attribute:
// the given name (2.5.4.42) and the surname (2.5.4.4).
var nameAttribute = regexp.MustCompile(`(?:\{2, 5, 4, (?:4|42)\}|oid(?:GivenName|Surname)\w*),\s*Value:\s*"([^"]{3,})"`)

// aName says whether v is made of declared values: a declared name in
// any case, or a part of one, with an issuer's number and " Sign" after
// it if there is one, and only zeros or 123456 as that number.
func aName(v string) bool {
	if notPeople[v] || strings.HasSuffix(v, ".pdf") || strings.HasPrefix(v, "{") || strings.Contains(v, "%") {
		return true
	}
	if regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f-]{27}$`).MatchString(v) {
		return true // a GUID subject
	}
	v = strings.TrimSuffix(v, " Sign")
	v = regexp.MustCompile(` (0+|123456)$`).ReplaceAllString(v, "")
	for p := range madeUpPeople {
		if strings.EqualFold(p, v) {
			return true
		}
		for _, part := range strings.Fields(p) {
			if strings.EqualFold(part, v) {
				return true
			}
		}
	}
	return false
}

func TestEveryNameAFixtureGivesAPersonIsDeclaredMadeUp(t *testing.T) {
	var bad []string
	seen := 0
	for _, f := range tree(t, ".go", ".py", ".mjs", ".ts") {
		for _, re := range []*regexp.Regexp{nameField, nameAttribute} {
			for _, m := range re.FindAllSubmatchIndex(f.body, -1) {
				seen++
				if !aName(string(f.body[m[2]:m[3]])) {
					bad = append(bad, f.path+":"+lineOf(f.body, m[2]))
				}
			}
		}
	}
	if seen < 20 {
		t.Fatalf("only %d name fields were found in the whole tree: the patterns have gone blind", seen)
	}
	report(t, "a name that madeUpPeople does not declare. If it is made up, declare it; if it is a machine's, notPeople", bad)
}

func TestEveryCommittedCertificateNamesNobody(t *testing.T) {
	var bad []string
	read := 0
	for _, f := range tree(t, ".der") {
		c, err := x509.ParseCertificate(f.body)
		if err != nil {
			t.Errorf("%s does not parse: %v", f.path, err)
			continue
		}
		read++
		id := identityOf(c)
		if full := strings.TrimSpace(id.given + " " + id.surname); full != "" && !aName(full) {
			bad = append(bad, f.path+" (name)")
		}
		for _, n := range id.numbers {
			if strings.Trim(n, "0") != "" {
				bad = append(bad, f.path+" (number)")
			}
		}
	}
	if read == 0 {
		t.Fatal("no committed certificate was read")
	}
	report(t, "a committed certificate whose person is not declared made up", bad)
}

type identity struct {
	given, surname string
	numbers        []string // the serialNumber values with their prefix taken off
	national       []string // those of them that were PNORS-, IDCRS- or a passport's
	emails         []string
	certs          []string // the certificate's own numbers: serial, thumbprints, and the eight characters the windows show
}

func identityOf(c *x509.Certificate) identity {
	var id identity
	for _, a := range c.Subject.Names {
		v, _ := a.Value.(string)
		switch {
		case a.Type.Equal(asn1.ObjectIdentifier{2, 5, 4, 42}):
			id.given = v
		case a.Type.Equal(asn1.ObjectIdentifier{2, 5, 4, 4}):
			id.surname = v
		case a.Type.Equal(asn1.ObjectIdentifier{2, 5, 4, 5}):
			prefix := ""
			if i := strings.LastIndexByte(v, '-'); i >= 0 {
				prefix, v = v[:i], v[i+1:]
			}
			id.numbers = append(id.numbers, v)
			if !strings.HasPrefix(prefix, "CA:") {
				id.national = append(id.national, v)
			}
		case a.Type.Equal(asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 1}):
			id.emails = append(id.emails, v)
		}
	}
	id.emails = append(id.emails, c.EmailAddresses...)

	serial := fmt.Sprintf("%x", c.SerialNumber)
	one, two := fmt.Sprintf("%x", sha1.Sum(c.Raw)), fmt.Sprintf("%x", sha256.Sum256(c.Raw)) //nolint:gosec // a name for a certificate (SPEC §12.4), not a signature
	id.certs = append(id.certs, serial, inFours(serial), c.SerialNumber.String(),
		one, one[:8], one[len(one)-8:], two, two[:8])
	return id
}

// inFours is how the stamp prints a serial.
func inFours(s string) string {
	var out []string
	for ; len(s) > 4; s = s[4:] {
		out = append(out, s[:4])
	}
	return strings.Join(append(out, s), " ")
}

// theMaintainersByline is where a real name belongs.
var theMaintainersByline = map[string]bool{"README.md": true, "LICENSE": true, "build/linux/nfpm.yaml": true}

func TestNoIdentityFromTheRealDocumentsIsInTheTree(t *testing.T) {
	people := realPeople(t)
	if len(people) == 0 {
		t.Skip("no real certificate under testdata/*/local: this machine cannot make this check, and CI never can")
	}

	type needle struct{ kind, text string }
	var needles []needle
	for _, id := range people {
		for _, n := range id.numbers {
			if len(n) >= 5 {
				needles = append(needles, needle{"issuer's number", n})
			}
		}
		for _, n := range id.national {
			needles = append(needles, needle{"identity number", n})
		}
		for _, n := range id.certs {
			if len(n) >= 8 {
				needles = append(needles, needle{"certificate's number", n})
			}
		}
		for _, e := range id.emails {
			needles = append(needles, needle{"address", strings.ToLower(e)})
		}
		if s := strings.ToLower(id.surname); len([]rune(s)) >= 5 {
			latin := toLatin(s)
			needles = append(needles, needle{"name", s}, needle{"name", latin}, needle{"name", withoutMarks(latin)})
		}
	}

	files := tree(t, append([]string{".md", ".html", ".txt", ".yml", ".yaml", ".csv", ".der", ".pem", ".pdf"}, codeExts...)...)
	var bad []string
	for _, f := range files {
		low := bytes.ToLower(f.body)
		where := map[string]bool{}
		for _, n := range needles {
			for from := 0; ; {
				i := bytes.Index(low[from:], []byte(n.text))
				if i < 0 {
					break
				}
				i += from
				from = i + len(n.text)
				if n.kind == "name" && theMaintainersByline[f.path] {
					continue
				}
				where[f.path+":"+lineOf(f.body, i)+" ("+n.kind+")"] = true
			}
		}
		for w := range where {
			bad = append(bad, w)
		}
	}
	t.Logf("%d real identities, %d needles, %d files", len(people), len(needles), len(files))
	report(t, "something from a real person's certificate", bad)
}

// realPeople reads the certificates of the real documents on this
// machine, from the files themselves and from inside the signed PDFs.
func realPeople(t *testing.T) []identity {
	t.Helper()
	var out []identity
	seen := map[string]bool{}
	add := func(der []byte) {
		c, err := x509.ParseCertificate(der)
		if err != nil || c.IsCA {
			return
		}
		id := identityOf(c)
		key := id.given + "|" + id.surname + "|" + strings.Join(id.numbers, ",")
		if id.surname == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, id)
	}
	local := filepath.Join("..", "..", "testdata")
	ders, _ := filepath.Glob(filepath.Join(local, "certs", "local", "*.der"))
	for _, p := range ders {
		if b, err := os.ReadFile(p); err == nil {
			add(b)
		}
	}
	pdfs, _ := filepath.Glob(filepath.Join(local, "pdfs", "local", "*.pdf"))
	for _, p := range pdfs {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, m := range regexp.MustCompile(`<([0-9A-Fa-f]{1000}[0-9A-Fa-f]*)>`).FindAllSubmatch(b, -1) {
			h := m[1][:len(m[1])/2*2]
			cms := make([]byte, len(h)/2)
			if _, err := hex.Decode(cms, h); err != nil {
				continue
			}
			for i := 0; i+4 < len(cms); i++ {
				if cms[i] == 0x30 && cms[i+1] == 0x82 {
					if n := 4 + int(cms[i+2])<<8 + int(cms[i+3]); i+n <= len(cms) && n > 500 {
						add(cms[i : i+n])
					}
				}
			}
		}
	}
	return out
}

var cyrillicToLatin = strings.NewReplacer(
	"а", "a", "б", "b", "в", "v", "г", "g", "д", "d", "ђ", "đ", "е", "e", "ж", "ž", "з", "z", "и", "i",
	"ј", "j", "к", "k", "л", "l", "љ", "lj", "м", "m", "н", "n", "њ", "nj", "о", "o", "п", "p", "р", "r",
	"с", "s", "т", "t", "ћ", "ć", "у", "u", "ф", "f", "х", "h", "ц", "c", "ч", "č", "џ", "dž", "ш", "š")

func toLatin(s string) string { return cyrillicToLatin.Replace(s) }

func withoutMarks(s string) string {
	return strings.NewReplacer("č", "c", "ć", "c", "š", "s", "ž", "z", "đ", "dj").Replace(s)
}
