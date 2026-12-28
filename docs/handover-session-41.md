# Handover after session 41 (2026-12-28)

Entries **D-546 to D-550**; predictions `docs/s41-predictions.md`, P36 to P38.
**A v1 test build waits for the owner. Nothing was published.**

## 1. What was done

- **The weekly check of the Trusted List** ran by itself for the first time (run
  52342357762, 16:58 UTC, about ten and a half hours after its time) and is green:
  the list in the program is the published one, 38, good until 2027-06-21.
- **The two full stops** are gone from the update window (D-546).
- **Two faults found and fixed:** a link clicked with the program's window open
  did nothing (D-547), and Settings opened taller than a low screen (D-548).
- **The build:** `dist/v1-test/liro-bridge-1.0.0-rc1-x64.msi`, SHA-256
  `790fe337083f2a579fcee1c0da524e1cb48a43a9e319da37ed475c45b328736b`, from
  `b8e7775`. What came after it is not in it.

## 2. The first step next time

1. Read what the owner saw in the steps below, and close rows 2.1 to 3.3 with it.
2. Then one new test build, with the box of D-550 and whatever the owner's test
   finds. The owner asked for one build at the end, not one for each change. See
   the box in the sandbox before it goes to the owner.
3. The Mac's CI: for `0299539` (runs 52378377109 and 52378364253) GitHub found no
   Mac and cancelled the job. Everything else was green.

## 3. The owner's steps

The card is in the reader the whole time: without it this build may show nothing
(item 70).

**Install**
1. Double-click `liro-bridge-1.0.0-rc1-x64.msi` in `dist/v1-test`.
2. If it asks to close applications, click *OK*.

**The test server**
3. Double-click `START-TEST-SERVER.cmd` in the same folder. Leave its window open.
4. Double-click `server/liro-test-server.cer`.
5. *Install Certificate...*
6. *Next*.
7. *Place all certificates in the following store*.
8. *Browse...*
9. *Trusted Root Certification Authorities*.
10. *OK*.
11. *Next*.
12. *Finish*.
13. *Yes*.
14. *OK*, and *OK* again.
15. Open `http://127.0.0.1:8080` in Firefox.

**2.1, 3.1, 3.2: a signature**
16. Click *Link 1*. If Firefox asks, let it open Liro Bridge.
17. Look: the whole address `https://localhost:8443` and both buttons.
18. *Dozvoli*.
19. Look: the same address in the next window.
20. Choose the certificate.
21. *Odobri*.
22. *Potpiši*.
23. Type the PIN.
24. *Završi*.
25. Look at the log on the page: "the signature holds".

**3.2: a refusal**
26. Click *Link 2*. It must not ask about the server again.
27. *Otkaži*.
28. Look at the log: `CONSENT_DENIED`.
29. Click *Wrong address*. A box must say that the request could not be shown.
30. *OK*.

**3.3: a queue**
31. Click *Request 1*, *Request 2* and *Request 3*, one after another.
32. *Otkaži* in each window. There must be one at a time, in order.

**3.1: with the program not running**
33. Right-click the Liro Bridge icon by the clock.
34. *Izađi*.
35. Click *Request 4*. The program must start and show the request.
36. *Otkaži*.

**2.3: a server that is not there**
37. Close the test server's window.
38. Click *Request 5*. A box must say that the server is not available.
39. *OK*.

**2.2: the list in Settings**
40. Right-click the icon by the clock.
41. *Podešavanja*.
42. Find *Serveri koji mogu da šalju zahteve*. `https://localhost:8443` is there.
43. *Ukloni*. It must disappear.
44. *Zatvori*.
45. Click *Request 6*. It must ask about the server again.
46. *Ne dozvoli*.

**Clean up**
47. Press Windows+R.
48. Type `certmgr.msc` and press Enter.
49. Double-click *Trusted Root Certification Authorities*.
50. Double-click *Certificates*.
51. Click *Liro Bridge test server (this computer only)*.
52. Press Delete.
53. *Yes*.
54. *Yes*.

## 4. What is not measured

- The real card and PIN, and Firefox: the steps above. Rows 3.1 to 3.3 on Linux.
- That pairings and saved secrets survive the install.
- A window dragged to a second monitor with a higher scale.

## 5. The machine, as it was left

- Nothing was installed on it. The program on it is the one from before.
- One command of mine ran more tests than intended and may have opened windows of
  the program for a moment, unannounced. Checked afterwards: nothing had changed.
- Microsoft Defender's history has entries for `Trojan:Win32/Ceprolad.A` at 21:18.
  They are a command of mine that it stopped, not a file (D-549).
- The Windows Sandbox opened for this session was closed.
