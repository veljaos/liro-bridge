# Handover after session 42 (2026-12-30)

Entries **D-553 to D-558**; predictions `docs/s42-predictions.md`, P42 to P44.
**rc3 waits for the owner, and a clean v1 repository is ready in its own folder.
Nothing was pushed and nothing was changed on GitHub.**

## 1. What was done

- **The card box** says "Zahtev sa servera ... nije potpisan." (D-553).
- **A document that arrived can be read before it is approved** (D-554). Tested on
  Windows by tests, and on Ubuntu by clicking through it on a virtual screen.
- **Faults:** the eighteen of D-555 and D-556, and the one the update test found:
  *OK* in Windows' question did not close 0.9.2 (D-558).
- **A large batch** (P42): 520 documents. Nothing is lost at 30 minutes, and the
  report now says that time ran out and names what was not signed.
- **rc3:** `dist/v1-test-3/liro-bridge-1.0.0-rc3-x64.msi`, SHA-256
  `f80892930b9b97e3a2ab630ca17c2df90cbc4c857e84b63a14606656b77b5d83`, from `4061921`.
  Updating from 0.9.2, 0.9.3, 0.9.4 and 0.9.5 was measured twice each (P43); Linux in P44.
- **The Linux kit** in `dist/linux-sitting/` holds rc3 and was rehearsed on both systems.
- **The guides** were read by somebody who had not seen the program: 27 places fixed.
- **CI** (item 7): eleven red runs were read. Nine had no Mac to run on, two were a
  fault that the next commit fixed. The Mac job now runs once per commit.
- **v1:** `docs/v1-repository-plan.md`, `docs/release-notes-v1.md`, and the folder
  `C:\Users\Veljko\Desktop\liro-bridge-v1`, built and tested on Windows and Linux.
- **What is left** is sorted in D-557.

## 2. The first step next time

1. Read CI after the owner's push.
2. If the owner signed the four documents, run the validators (`docs/v1-validators.md`).
3. Read `dist/linux-sitting/readings/`.
4. Remake the v1 folder: `python scripts/v1repo/make.py <a new folder>`. The one on
   the disk is of the last commit of this session.

## 3. The Linux sitting

**On Windows**

1. Double-click `dist/linux-sitting/START-LINUX-FILES.cmd`. Leave its window open.

**Ubuntu, Wayland**

2. In VirtualBox start `Ubuntu-Liro`. Do not connect the card reader to it.
3. At the login screen click your name.
4. Click the gear in the bottom right corner.
5. Choose *Ubuntu*.
6. Type the password and press Enter.
7. Press Ctrl+Alt+T.
8. Paste this with Ctrl+Shift+V and press Enter:
   `curl -s http://10.0.2.2:8090/start.sh | bash`
9. Type the password when it asks.
10. Do what it says in bold, one line at a time, until it says *Done.*

**Ubuntu, Xorg**

11. Log out.
12. Click your name, then the gear, then *Ubuntu on Xorg*.
13. Log in, and do steps 7 to 10 again.
14. Shut the machine down.

**Fedora**

15. Start `Fedora-Liro` and log in.
16. Open *Terminal*.
17. Do steps 8 to 10.
18. Shut the machine down.
19. Close the window from step 1.

## 4. What to know

- **In a WSL Linux, turn `interop` off before opening a link**: it goes to Windows
  otherwise (P44).
- Installing in Windows Sandbox takes two minutes while its Smart App Control is on.
- The installer's question must be answered with the mouse in a test.
