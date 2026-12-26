Liro Bridge, potpisivanje PDF dokumenata kvalifikovanim elektronskim
sertifikatom sa kartice ili USB tokena.

**Šta ispravlja ovo izdanje**

Dugme *Instaliraj sada*, koje program ponudi kada izađe nova verzija,
sada uzima paket koji odgovara vašoj instalaciji. U ranijim verzijama
moglo je da uzme pogrešan, pa ažuriranje nije uspevalo ili je tražilo
administratorska prava. Preuzimanje se više ne prekida na sporijoj
vezi. Ako ažuriranje ipak ne uspe, prozor ostaje otvoren i kaže
gde je nova verzija.

Sadrži i ispravku iz 0.9.3: program u sistemskoj traci više ne prestaje
da radi posle otprilike pola sata dok je glavni prozor otvoren.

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
