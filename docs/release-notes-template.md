Liro Bridge, potpisivanje PDF dokumenata kvalifikovanim elektronskim
sertifikatom sa kartice ili USB tokena.

*In English: to install on Windows, download the `.msi` without `-per-machine` in
its name. The guide comes with it, in English too.*

**Šta da preuzmete**

Fajlovi su niže na ovoj stranici, pod *Assets*. Ime svakog sadrži broj
verzije ovog izdanja.

| Fajl | Za koga |
|---|---|
| `.msi` — onaj **bez** `-per-machine` u imenu | **Većina korisnika.** Instalira se bez administratorskih prava. |
| `.msi` — onaj **sa** `-per-machine` u imenu | Za administratore koji instaliraju preko Group Policy. Traži administratorska prava. |
| `.exe` | **Ne preuzimajte.** To je program bez instalacije, za one koji znaju zašto im treba. Kada se otvori dvoklikom, ne prikaže ništa. |
| `.deb` | Linux: Ubuntu 24.04 i Debian. |
| `.rpm` | Linux: Fedora. |
| `.zip` sa `macos-probna-verzija` u imenu | macOS 11 ili noviji. **Probna verzija**: niko je još nije koristio na svom Mac računaru sa pravom karticom. Dodaje se nekad i kasnije od ostalih fajlova. |
| `SHA256SUMS`, `SHA256SUMS.asc`, `liro-bridge-packages.asc` | Potpisan spisak otisaka Linux paketa i javni ključ kojim se potpis proverava. Ni `apt` ni `dnf` taj potpis ne proveravaju pri instalaciji: štiti samo onoga ko ga pre instalacije sam proveri, postupkom iz README-a, u odeljku *Installing on Linux*. |
| `release.json`, `release.json.sig` | Potpisani opis izdanja. Program ih koristi kada proverava ima li novije verzije; nije potrebno da ih preuzimate. |

**Pri prvom pokretanju Windows će prikazati upozorenje** ("Windows
protected your PC"). Program još nema Authenticode sertifikat. Kliknite
**More info**, pa **Run anyway**. Uputstvo objašnjava zašto, sa slikom:
prečica *Liro Bridge — uputstvo* u Start meniju posle instalacije, ili
`Uputstvo.html` u fascikli u koju je program instaliran. Isto uputstvo na
engleskom je `Guide.html`, pored njega.

**macOS odbija prvo otvaranje**, jer program nema Apple sertifikat.
Raspakujte ga i prevucite *Liro Bridge* u *Applications*, pokušajte da ga
otvorite, pa u *System Settings* > *Privacy & Security* pri dnu izaberite
**Open Anyway**. Na macOS-u rade samo kartice čiji izdavač daje program za
taj sistem; od srpskih je to, koliko znamo, samo Pošta.

**Šta vam je potrebno**

- Windows 10 ili 11, 64-bitni.
- Microsoft Edge WebView2 Runtime. Windows 11 ga već ima; ako nedostaje,
  instalacija će to reći i dati adresu.
- Čitač kartica i middleware vašeg izdavaoca sertifikata (MUP, Pošta
  Srbije, Halcom).
