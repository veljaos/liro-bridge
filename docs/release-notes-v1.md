Liro Bridge, potpisivanje PDF dokumenata kvalifikovanim elektronskim
sertifikatom sa kartice ili USB tokena.

*In English: to install on Windows, download the `.msi` without `-per-machine` in
its name. The guide comes with it, in English too.*

**Šta je novo u verziji 1.0**

- **Dokument možete da pročitate pre nego što ga odobrite.** Kada potpis
  traži sajt ili drugi program, kliknite na ime dokumenta i on se otvori.
  Dok ga čitate, vreme za odgovor stoji.
- **Sajt može da vam pošalje dokumente na potpis** i kada nije na vašem
  računaru. Prvi put vas program pita da li taj sajt dozvoljavate.
  Dozvolu ukidate u *Podešavanjima*.
- **Sami birate vremenski žig.** U *Podešavanjima* su četiri mogućnosti, i
  ispod svake piše šta će primalac videti. Ako servis ne odgovori,
  dokument možete da potpišete i bez žiga.
- **Izveštaj navodi svaki dokument koji nije potpisan.** Jedna grupa može da
  se potpisuje najviše 30 minuta. Ako vreme istekne, izveštaj kaže šta
  je ostalo, a potpisano je sačuvano.
- **Program radi i na Linuxu:** Ubuntu 24.04, Debian i Fedora, sa
  karticom Pošte Srbije. Lična karta na Linuxu ne radi.
- **Za Mac postoji probna verzija.** Pročitajte šta u njoj nije provereno,
  niže na ovoj stranici.

**Ako već imate Liro Bridge**

Program će vam sam ponuditi novu verziju, najkasnije dan pošto izađe, dok
je uključen i ima internet. Kliknite na dugme za instalaciju u toj ponudi.
Podešavanja i dnevnik revizije ostaju. Ako ste program isključili, možete i
sami da preuzmete `.msi` i pokrenete ga preko postojeće verzije. Ako Windows
tada pita koje programe treba zatvoriti, kliknite *OK*.

Ako je program kod vas instaliran za sve korisnike računara, novu verziju
postavlja administrator.

**Šta da preuzmete**

Fajlovi su niže na ovoj stranici, pod *Assets*. Ime svakog sadrži broj
verzije.

| Fajl | Za koga |
|---|---|
| `.msi` — onaj **bez** `-per-machine` u imenu | **Većina korisnika.** Instalira se bez administratorskih prava. |
| `.msi` — onaj **sa** `-per-machine` u imenu | Za administratore koji instaliraju preko Group Policy. Traži administratorska prava. |
| `.exe` | **Ne preuzimajte.** To je program bez instalacije, za one koji znaju zašto im treba. Kada se otvori dvoklikom, ne prikaže ništa. |
| `.deb` | Linux: Ubuntu 24.04 i Debian. |
| `.rpm` | Linux: Fedora. |
| `.zip` sa `macos-probna-verzija` u imenu | macOS 11 ili noviji. **Probna verzija.** Dodaje se nekad i kasnije od ostalih fajlova. |
| `SHA256SUMS`, `SHA256SUMS.asc`, `liro-bridge-packages.asc` | Za proveru Linux paketa pre instalacije. Kako se to radi piše u README-u, u odeljku *Installing on Linux*. `apt` i `dnf` to ne proveravaju sami. |
| `release.json`, `release.json.sig` | Program ih čita kada proverava ima li novije verzije. Nije potrebno da ih preuzimate. |

**Pri prvom pokretanju Windows će prikazati upozorenje** („Windows
protected your PC“), jer izdavač još nema sertifikat kojim se programi
potpisuju. Kliknite **More info**, pa **Run anyway**. Uputstvo to pokazuje
na slici. Posle instalacije je u Start meniju, pod *Liro Bridge — uputstvo*.

**Šta vam je potrebno na Windows-u**

- Windows 10 ili 11, 64-bitni.
- Čitač kartica i program koji ste dobili uz sertifikat (za MUP i Poštu
  Srbije to je TrustEdgeID, za Halcom Nexus Personal).
- Microsoft Edge WebView2 Runtime. Windows 11 ga već ima. Ako nedostaje,
  instalacija će to reći i dati adresu.

**Mac: šta nije provereno**

Program se na Mac računaru proverava samo automatski, sa izmišljenim
sertifikatom. **Nijedan čovek, koliko znamo, nije njime potpisao dokument na
Mac-u.** Zato ne znamo:

- da li radi sa pravom karticom i čitačem;
- da li se PIN unosi i proverava kako treba;
- da li čovek može da prođe ceo put, od izbora dokumenta do potpisa;
- kako izgleda prvo otvaranje. macOS će ga odbiti, jer program nema Apple
  sertifikat. Tada u *System Settings* > *Privacy & Security* pri dnu
  izaberite **Open Anyway**;
- da li se otvara kada ga pozove sajt.

Mogu da rade samo kartice čiji izdavalac ima program za Mac. Od srpskih je to,
koliko znamo, samo Pošta Srbije. **Lična karta i Halcom na Mac-u ne rade.** Ne
koristite probnu verziju za posao koji ima rok. Ako je isprobate, javite nam
kako je prošlo.

**Šta još treba da znate**

- Adobe Reader za potpis sa ličnom kartom kaže da identitet potpisnika nije
  poznat. MUP nije na Adobe-ovoj listi. Potpis je ispravan.
- Dokumente sa lozinkom program ne potpisuje.
