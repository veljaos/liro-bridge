Liro Bridge, potpisivanje PDF dokumenata kvalifikovanim elektronskim
sertifikatom sa kartice ili USB tokena.

**Šta ispravlja ovo izdanje**

Ministarstvo je 16. decembra 2026. promenilo sertifikate kojima
potpisuje listu poverenja, pa ranije verzije ne prihvataju novu listu.
Potpisivanje u njima radi, ali uz sertifikate novih izdavalaca, na
primer novih izdavalaca Privredne komore, ne piše da su kvalifikovani.
Ovo izdanje prihvata novu listu i već je sadrži.

Kada lista ne može da se obnovi, program to sada kaže jednom rečenicom
tamo gde prikazuje sertifikate. A kada Ministarstvo novi sertifikat
najavi u listi koju program već prihvata, prihvatiće ga bez novog
izdanja.

Pri ažuriranju sa verzije 0.9.4 stari program bi ostao da radi u
pozadini, bez ikonice. Ovo izdanje ga zatvara i zauzima njegovo mesto.

Ako je kod vas instalirana verzija za sve korisnike računara, starija
verzija će vam pri ažuriranju reći da novu instalira administrator.
Ništa se pri tome ne menja.

**Šta da preuzmete**

Fajlovi su niže na ovoj stranici, pod *Assets*. Ime svakog sadrži broj
verzije ovog izdanja.

| Fajl | Za koga |
|---|---|
| `.msi` — onaj **bez** `-per-machine` u imenu | **Većina korisnika.** Instalira se bez administratorskih prava. |
| `.msi` — onaj **sa** `-per-machine` u imenu | Za administratore koji instaliraju preko Group Policy. Traži administratorska prava. |
| `.exe` | Sam program, bez instalacije. |
| `release.json`, `release.json.sig` | Potpisani opis izdanja. Program ih koristi kada proverava ima li novije verzije; nije potrebno da ih preuzimate. |

**Pri prvom pokretanju Windows će prikazati upozorenje** ("Windows
protected your PC"). Program još nema Authenticode sertifikat. Kliknite
**More info**, pa **Run anyway**. Uputstvo objašnjava zašto, sa slikom:
prečica *Liro Bridge — uputstvo* u Start meniju posle instalacije, ili
`Uputstvo.html` u folderu u koji je program instaliran. Isto uputstvo na
engleskom je `Guide.html`, pored njega.

**Šta vam je potrebno**

- Windows 10 ili 11, 64-bitni.
- Microsoft Edge WebView2 Runtime. Windows 11 ga već ima; ako nedostaje,
  instalacija će to reći i dati adresu.
- Čitač kartica i middleware vašeg izdavača sertifikata (MUP, Pošta
  Srbije, Halcom).
