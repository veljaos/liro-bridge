# Liro Bridge — Master Specification

**Version:** 1.0
**Status:** Authoritative. This document governs every phase.
**Language of this document:** English. All code, comments, identifiers, commit messages and documentation are English. The *user interface* is trilingual (see §9).

---

## 0. How to use this document

You are building **Liro Bridge**, a desktop signing agent, from nothing. There is no previous version. There is no legacy code to be compatible with.

You will receive work in **phases**. For each phase you get exactly two files:

1. **This document** (`docs/SPEC.md`) — the rules that never change.
2. **One phase document** (`docs/phases/FN.md`) — what to build now.

Read this document completely before every phase. It is not background reading; it contains hard constraints that will make your code wrong if you skip them.

### Rules of engagement

- **Do not build beyond your phase.** If a phase says "certificate enumeration", do not also write the PDF engine because it seems convenient. Later phases depend on earlier ones being small and correct.
- **Do not invent requirements.** If something is unspecified and you must choose, choose the simplest option, implement it, and record the choice in `docs/decisions.md` with your reasoning.
- **Do not silently soften a constraint.** If a rule in this document makes your implementation hard, that is usually intentional. Raise it in `decisions.md` rather than working around it.
- **Every phase ends by updating `docs/decisions.md`.** The phase document tells you which decisions must be recorded. A phase with an untouched `decisions.md` is not finished.

### Facts in this document are measured, not assumed

Section 11 and 12 contain specific OIDs, byte-level behaviours and quirks of Serbian certification authorities. These were extracted from **real certificates and real signed PDFs**, not from vendor documentation — vendor documentation was found to be wrong in at least one case (§11.3). Treat them as ground truth. Do not "correct" them against something you read elsewhere.

---

## 1. What Liro Bridge is

Liro Bridge is a small desktop program that lets a person sign PDF documents with a **qualified electronic certificate stored on physical hardware** — a smart card or a USB token.

It does two things:

1. **It signs documents locally.** The user drags PDFs into its window (or right-clicks a file), picks a certificate, enters the card PIN once, and gets signed PDFs back.
2. **It lets other programs ask it to sign.** A web application, an ERP, a script — anything running on the same machine — can call a local HTTP API. The agent asks the human for approval, signs, and returns the result.

It is a **single binary**, written in Go. On Windows it links against nothing beyond the operating system and needs one thing installed, the Microsoft Edge WebView2 Runtime, which the installer checks for; on Linux it links against the system's GTK and WebKitGTK, which the package declares and the distribution installs alongside it — see §1.1. It runs as a tray application on the user's own machine. It is open source and free.

### Design centre

Everything in this specification follows from one idea:

> **The private key never leaves the card, the document never leaves the machine except back to the program or server that asked for it to be signed, and no signature is ever created without a human clicking a button.**

If a design choice conflicts with any of those three, the design choice is wrong.

### 1.1 What "no runtime dependencies" means on each platform

**Measured, and this subsection exists because the property §1 once claimed, "no runtime dependencies at all", cannot be kept on Linux — and was never quite true on Windows either, which needs the WebView2 Runtime (below).**

A `CGO_ENABLED=0` Go binary for `linux/amd64` is statically linked: it names no dynamic loader, carries no `.dynamic` section, and imports no symbol. Measured on this project's own binary, which runs on a real Linux today. That is the property "no runtime dependencies" has always rested on, and it is the same property that forecloses the Linux port: **a process with no dynamic loader mapped into it cannot load a shared library by any means.** Go's `syscall` package offers `LoadLibrary` and `GetProcAddress` on Windows and nothing equivalent anywhere on Linux, because `dlopen` is not a system call.

Two things the Linux agent must reach are shared libraries and can be nothing else: the system's **WebKitGTK** and its GTK stack, which is the only way to show the HTML windows §10 requires, and the **vendor PKCS#11 module** a person's own middleware installed, which §11.11 makes the only route to a card on a platform with no CNG. These are not two problems. They are one property of the platform with two consequences.

Every clause below is a requirement.

- **On Linux the binary is dynamically linked** against the system's WebKitGTK, its GTK stack and libc, and the package declares every one of them. It is still **one binary**: what changes is its linkage, not the count. There is no second artefact, no helper executable, and no bundled copy of anybody else's library.

- **What a person does is install the package, and nothing else.** `sudo apt install ./liro-bridge_<version>_amd64.deb` on Debian and Ubuntu, `sudo dnf install ./liro-bridge-<version>.x86_64.rpm` on Fedora: both resolve the declared dependencies and fetch whatever is missing as part of that one command. On a desktop that already runs a GTK environment much of the stack is present before the agent arrives and nothing is fetched at all; on a minimal system the package manager fetches it. **In neither case does a person visit a website, run a second installer, or choose a version.** That is the distinction §1's original sentence was written to protect, and it is the distinction that survives: a declared dependency the operating system satisfies is not a runtime the user has to go and get.

  Set against what this platform already asks of a Windows user, the Linux arrangement is the *smaller* imposition, not the larger one. The Windows agent depends on the WebView2 Evergreen Runtime, which it does not ship; the MSI refuses to install without it and names Microsoft's download address, and a person who lacks it must fetch and install it themselves. Windows has no package manager in this path and the person is the one who closes the gap. On Linux the package manager closes it. **"No runtime dependencies" was always a statement about the binary rather than about the afternoon, and on Linux it stops being true even of the binary — which is why it is being said here rather than left to be discovered.**

- **On Windows nothing changes.** `CGO_ENABLED=0`, one statically linked binary, no C toolchain, and no declared dependency beyond the WebView2 Evergreen Runtime the installer already checks for (§15). This subsection is conditioned on the platform the way §6.5.1 is conditioned on the module: it permits something for Linux and permits nothing for Windows. A change made for Linux that alters what a Windows build links against is a defect against this clause, not a consequence of it.

- **The test is what the binary links against, never which flag built it.** `CGO_ENABLED` says whether a C *toolchain* ran. It does not say what the binary needs at runtime, and the two genuinely come apart. Measured: `github.com/ebitengine/purego` builds at `CGO_ENABLED=0` and produces a `linux/amd64` binary that names `/lib64/ld-linux-x86-64.so.2` and requires `libc.so.6`, `libdl.so.2` and `libpthread.so.0` — and that binary will not start on a Linux without glibc, at the same moment this project's own `CGO_ENABLED=0` binary runs there. An implementation may reach WebKitGTK through cgo or through any other mechanism; what this subsection permits is the dynamic linkage. **What it requires is that the claim be checked against the binary's own `PT_INTERP` and `DT_NEEDED`, and that the packaging declare every library found there.** A build command is not evidence about a dependency.

- **Only what needs it gets it.** Dynamic linkage is permitted for the webview and the PKCS#11 module loader, and for nothing else. Most of what a Linux port sounds like it needs, it does not: Secret Service (§6.4) is D-Bus over a unix socket, and a pure-Go D-Bus client compiled at `CGO_ENABLED=0` was measured to stay fully static — no `PT_INTERP`, no `DT_NEEDED`, no imported symbol. The XDG paths (§14), autostart, the audit chain's `flock` guard (§6.7) and the packaging itself are all pure Go already. **A dependency that can be satisfied in Go is not a reason to declare one**, and a library added to the package that the binary does not actually name is a defect against the clause above.

- **macOS is not settled here.** §19's F13 is a separate phase and this subsection says nothing about it.

---

## 2. Non-goals

These are permanently out of scope. Do not build them, do not leave hooks for them, do not mention them in comments.

| Not this | Why |
|---|---|
| Signing in the cloud: a key held anywhere but the person's own card or token, or a signature made with nobody present | This product is for physical hardware only. The cloud channel (`docs/phases/F14.md`, D-461) is not this and never becomes it: it is a way for a server's request to *reach the person*, who approves it in the consent window and signs with their own card — the key never leaves the card, and nothing is signed without them. A server that wants to sign by itself is out of scope permanently. |
| Document archiving or storage | The agent writes signed files where the user says and forgets them. |
| Multi-step signing workflows | No routing, no "waiting for second signer", no state machine. |
| Document sharing or transfer | Nothing leaves the machine but a request's own answer, to whoever sent the request: the program on this machine that asked over loopback, or the server a cloud request was fetched from (F14 §3.2) — never anywhere else. |
| Verification-as-a-service | The agent verifies its own output as a self-check. It is not a validation service for third parties. |
| Unattended / server-side signing | A human approves every batch. There is no daemon mode, no service account, no API key that bypasses consent. |
| Certificate-based authentication (portal login) | Different call surface, different risk. Out of scope. |
| Telemetry of any kind | See §6.6. |

---

## 3. Glossary

Serbian PKI vocabulary in English, so that names in code are unambiguous.

| Term | Meaning |
|---|---|
| **QSCD** | Qualified Signature Creation Device. The smart card or token holding the private key. |
| **Qualified certificate** | A certificate issued by a CA listed in the national Trusted List, meeting eIDAS/Serbian law requirements. |
| **TSP** | Trust Service Provider. The company or body issuing certificates or timestamps. |
| **TSL** | Trusted List. Government-published XML listing every recognised TSP and its service certificates. |
| **TSA / TSU** | Time-Stamping Authority / Time-Stamping Unit. The service that issues RFC 3161 timestamps. |
| **PAdES** | PDF Advanced Electronic Signature — the ETSI profile for signatures embedded in PDF. |
| **CMS / SignedData** | The cryptographic envelope (RFC 5652) that actually holds the signature. |
| **CNG / KSP** | Windows Cryptography API: Next Generation / Key Storage Provider. The modern Windows crypto interface. |
| **PKCS#11** | Cross-platform C API for cryptographic tokens. The only route to a card on macOS and Linux. On Windows CNG is the route, and a PKCS#11 module is used where the configuration prefers it (D-507). |
| **Batch** | One user approval covering N documents, signed with a single PIN entry. |
| **JMBG** | Serbian national identification number. 13 digits. Personal data — see §6.5. |
| **PIB / MB** | Company tax number / company registration number. |

---

## 4. Architecture

### 4.1 Layers

```
                    ┌─────────────────────────┐
                    │   cmd/liro-bridge       │  entry point, wiring
                    └───────────┬─────────────┘
                                │
        ┌───────────────────────┼───────────────────────┐
        │                       │                       │
   ┌────▼─────┐          ┌──────▼──────┐         ┌──────▼──────┐
   │ internal │          │  internal   │         │  internal   │
   │   /ui    │          │    /api     │         │    /cli     │
   └────┬─────┘          └──────┬──────┘         └──────┬──────┘
        │                       │                       │
        └───────────────────────┼───────────────────────┘
                                │
                    ┌───────────▼─────────────┐
                    │  internal/signing       │  orchestration:
                    │  (session, consent,     │  who wants what,
                    │   batch, audit)         │  did the human agree
                    └───────────┬─────────────┘
                                │
              ┌─────────────────┼─────────────────┐
              │                 │                 │
      ┌───────▼──────┐  ┌───────▼──────┐  ┌───────▼──────┐
      │   internal   │  │   internal   │  │   internal   │
      │   /keysource │  │    /pades    │  │   /trust     │
      │  (CNG, soft) │  │ (PDF + CMS)  │  │ (TSL, OCSP)  │
      └──────────────┘  └──────────────┘  └──────────────┘
```

### 4.2 Dependency rules — enforced by lint, not by agreement

These are checked in CI. A violation fails the build.

1. **`internal/pades` MUST NOT import `internal/api`.**
   The PDF engine must be usable without the HTTP server existing. This is the boundary that keeps a compromised web application from reaching documents.

2. **`internal/keysource` MUST NOT import `internal/pades`.**
   Key sources sign hashes. They do not know what a PDF is.

3. **`internal/trust` MUST NOT import anything from `internal/` except `internal/errs`.**
   Trust evaluation (TSL, OCSP, chain building) is pure and independently testable. `internal/errs` is a dependency-free leaf carrying only the error-code vocabulary; importing it does not compromise that property. No other `internal/` package may be imported.

4. **`internal/api`, `internal/ui`, `internal/cli` MUST NOT import each other.**
   Three independent front doors onto the same core. `internal/cloud`, the cloud channel (F14), is the API door's other half — it reads its jobs by `internal/api`'s own rules — so it may import `internal/api` and is held to the same rule about `internal/ui` and `internal/cli`.

5. **Nothing in `internal/` may import `cmd/`.**

Implement rule enforcement in CI as a small Go program or a `go list`-based script in `scripts/check-deps.go`. Do not use a third-party linter for this; the rule set is tiny and must not silently stop working when a dependency updates.

### 4.3 The five entry points

All five go through the **same** consent screen, the same session, the same audit log. They differ only in what they carry.

| Entry point | Caller | Sees documents | Notes |
|---|---|---|---|
| `POST /v2/sign` | Liro web applications | **No** — hashes only | The application builds the PDF and CMS itself. |
| `POST /v2/sign/pdf` | Third-party ERPs | Yes | Optional module. Can be disabled at install time. |
| Agent window / OS integration | The user directly | Yes | Drag and drop, right-click menu. `liro-bridge open` is the same window, with nothing in it. |
| CLI | The user, from a shell | Yes | `liro-bridge sign --in x.pdf` — the same window, entered at the certificate step. There is no unattended mode. |
| Cloud channel (`liro-bridge://` link) | A server the person allowed | As the job says — hashes, or documents where the whole-document path is on | `docs/phases/F14.md`. The agent fetches the job over HTTPS and returns the answer to the same origin; the request is the loopback protocol's own (`POST /v2/sign` or `/v2/sign/pdf`), read by the same rules. The consent window names the origin the agent connected to, never a name the server chose. |

The hash-only path exists because it is the most secure arrangement available: the agent never possesses the document. It is preserved even though the agent is now capable of handling documents, because a compromised web application must not be able to extract documents through the agent.

---

## 5. Repository layout

```
liro-bridge/
├── cmd/
│   └── liro-bridge/
│       ├── main.go
│       └── rsrc_windows_amd64.syso # icon + version resource (generated, never committed)
├── internal/
│   ├── api/                       # HTTP server, pairing, HMAC, jobs
│   ├── audit/                     # append-only log with hash chain
│   ├── childproc/                 # starting a child of this program with no console window
│   ├── chooser/                   # the Linux file-chooser helper process
│   ├── cli/                       # command-line interface
│   ├── cloud/                     # the cloud channel: links, allowed servers, its two requests (F14)
│   ├── config/                    # configuration + logging setup
│   ├── consent/                   # approval requests and their lifetime
│   ├── errs/                      # the error model of §7
│   ├── i18n/                      # message catalogue, three locales
│   ├── jobs/                      # batches: running them, their progress and their report
│   ├── keysource/
│   │   ├── keysource.go           # the interface (see §5.1)
│   │   ├── windowscng/            # Windows CNG implementation
│   │   ├── pkcs11/                # PKCS#11 modules, and the worker process they run in
│   │   └── softtoken/             # test-only, build-tagged out of release
│   ├── logcheck/                  # finds personal data in text written to a log
│   ├── pades/
│   │   ├── pdf/                   # parser, incremental update, objects
│   │   ├── cms/                   # SignedData construction
│   │   ├── tsa/                   # RFC 3161 client
│   │   ├── appearance/            # visual stamp
│   │   ├── dss/                   # OCSP + CRL, and embedding them (B-LT)
│   │   ├── render/                # page previews
│   │   └── verify/                # the self-check of what was signed
│   ├── pinname/                   # which identifiers name a PIN, for the guards
│   ├── pinscreen/                 # the PIN entry
│   ├── placement/                 # the arithmetic behind the stamp's position
│   ├── platform/                  # OS-specific: secrets, readers, autostart
│   ├── signing/                   # orchestration: sessions, batches
│   ├── trust/
│   │   ├── tsl/                   # Trusted List fetch, verify, cache
│   │   └── classify/              # qualified / not qualified
│   ├── ui/
│   │   ├── assets/                # HTML, CSS, JS, fonts, logo
│   │   └── ...                    # WebView2, WebKitGTK and WKWebView hosts, tray
│   └── update/                    # the release check and its signature (§15.2)
├── sdk/
│   ├── typescript/                # the only first-class SDK
│   └── examples/                  # one client per language, protocol only
├── docs/
│   ├── SPEC.md                    # this file
│   ├── PROTOCOL.md                # generated/maintained from phase F7
│   ├── decisions.md               # append-only decision log
│   └── phases/
├── scripts/
├── testdata/
│   ├── certs/                     # real DER certificates, no private keys
│   ├── pdfs/                      # fixtures, including pre-signed documents
│   └── golden/                    # byte-exact expected outputs
├── go.mod                         # module github.com/veljaos/liro-bridge
└── README.md
```

### 5.1 The key source interface

Every signing backend implements this. Nothing above this layer knows whether the key is on a smart card, a USB token, or a test file.

```go
// Package keysource abstracts over sources of signing keys.
//
// A KeySource enumerates the signing certificates available on this machine
// and produces raw signatures over pre-computed digests. It never sees a
// document.
package keysource

// Source enumerates certificates and opens signing sessions.
type Source interface {
    // Name identifies the backend, e.g. "windows-cng".
    Name() string

    // List returns every certificate this source can sign with, including
    // ones that are currently unusable (expired, hardware absent). The
    // caller decides what to show and what to disable.
    List(ctx context.Context) ([]Certificate, error)

    // Open begins a signing session for one certificate. Opening may
    // prompt the user for a PIN. The session must be closed.
    Open(ctx context.Context, thumbprint Thumbprint) (Session, error)
}

// Session signs digests with one certificate. Not safe for concurrent use.
type Session interface {
    // SignDigest signs a pre-computed digest. The digest must already be
    // the correct length for alg.
    SignDigest(ctx context.Context, alg DigestAlgorithm, digest []byte) ([]byte, error)

    // Certificate returns the signer certificate.
    Certificate() Certificate

    // Chain returns the issuing chain if the source can supply it. May be
    // empty; the caller is responsible for completing the chain (see §11.6).
    Chain() [][]byte

    Close() error
}
```

**Why `SignDigest` and not `Sign`:** the card computes RSA over a digest. Passing whole documents down here would put the document in a layer that must not have it, and would make batching impossible.

---

## 6. Security model

Layered. Each layer is independently useful; none of them is the only thing standing between an attacker and a signature.

### 6.1 Transport binding

The HTTP API listens on **loopback only** (`127.0.0.1`), never on `0.0.0.0`. Binding to a non-loopback interface must be impossible, not merely off by default.

### 6.2 Pairing

An application must be paired before it can request anything. Pairing:

1. The application calls `POST /v2/pair` with its display name and origin.
2. The agent shows a window: *"«My ERP» wants to connect to Liro Bridge."* with the origin shown verbatim.
3. If the user approves, the agent issues a **device secret** — 32 random bytes, returned exactly once.
4. The secret is stored by the agent, bound to the origin, encrypted at rest (§6.4).

The origin is bound at pairing time and checked on every subsequent request. A secret issued to `https://app.example.com` is useless from `https://evil.example.com`.

### 6.3 Request authentication

Every authenticated request carries `X-Liro-Signature`, an HMAC-SHA256 over a **canonical string**:

```
METHOD \n
PATH \n
TIMESTAMP \n
NONCE \n
HEX(SHA256(BODY))
```

- `TIMESTAMP` is Unix seconds. Requests outside **±60 seconds** are rejected.
- `NONCE` is a client-generated random string. The agent keeps seen nonces for **5 minutes** and rejects repeats.
- The body hash is over raw bytes, before any parsing.
- The MAC is computed with the device secret and compared in constant time.

Rejections return `401` with an error code, never with a description of which check failed.

### 6.4 Secret storage

The device secret is encrypted at rest using OS facilities, with **additional entropy** stored alongside — so that copying the encrypted blob to another machine or another user account is not enough.

| OS | Mechanism |
|---|---|
| Windows | DPAPI, `CryptProtectData` with `pOptionalEntropy` |
| macOS | Keychain, item bound to the application |
| Linux | Secret Service (D-Bus, `org.freedesktop.secrets`) where available, otherwise an encrypted file with a key derived from machine-id + user, with a clear warning in the log |

This is behind an interface in `internal/platform`. The rest of the code calls `SecretStore.Get`/`Set` and knows nothing about DPAPI.

### 6.5 The consent screen is the only real gate

**This is the most important paragraph in this document, and it is counter-intuitive. Do not optimise it away.**

Measured with a MUP card through Windows' CNG: after the user enters the PIN once, **every later signature made by the agent's own process needs no PIN**, across closed sessions, closed windows and separate batches, until the card is taken out or the agent ends (D-491, D-493, D-495). Every program that asks this agent to sign is served by that one process.

This means the PIN is **not** an access control boundary between the applications that call the agent. The only thing that reliably prevents an unauthorised signature is **the human clicking Approve in the agent's own window**.

What the PIN does stop, on the one route measured, is a program going around the agent: a second process using CNG directly was refused without a PIN while the agent held one (D-492, D-493). Whether that is also true of a program that talks to the card through a PKCS#11 module or with raw commands is **not measured**, so nothing here rests on it.

*Amended 2026-12-26 (D-529).* The earlier text said that measurement had established the opposite: that the card caches the PIN in its own state regardless of process, so that a second process can sign without one. No such measurement is on record, and D-493 refuted it for CNG. The conclusion is unchanged and stands on what was measured.

Consequences that must be implemented:

- Every batch requires an explicit approval, from every entry point, with no exception and no "remember this application" checkbox.
- The consent window is owned by the agent process. It is never rendered by, styled by, or influenced by the calling application.
- **The consent window is put in front of the person by every means the platform offers, and it must never be suppressible by the caller.** On Windows the agent raises it and the call is reliable. Where the platform does not let a program raise its own window, §6.5.2 says what the agent does instead — and nothing in the security model depends on the window having been seen.
- Session lifetime is bounded. A session is closed when the batch completes, when the window closes, or after a short idle timeout.

#### 6.5.1 When the module has no protected authentication path

**Measured on a MUP e-ID card through NetSeT's module:** the token does not advertise `CKF_PROTECTED_AUTHENTICATION_PATH`, and `C_Login` with a NULL PIN returns `CKR_PIN_INCORRECT` and consumes one of the card's three attempts. The module raises no dialog of its own. On such a token the PIN is an argument to `C_Login`, and therefore exists in this program's memory.

That is permitted, narrowly. The gate is the consent screen (§6.5). A PIN held for the length of one `C_Login`, by a program a human has already approved, does not change who can sign what.

The alternatives are worse. Refusing modules with no protected path leaves the MUP card unusable on macOS and Linux, where there is no CNG to pick it up; relying on CNG makes the same cards Windows-only. Either would make F12 and F13 pointless for most Serbian users.

*Amended 2026-12-26 (D-529).* The earlier text gave a further ground, that the card itself caches the PIN for every process. It was refuted for CNG and never measured for PKCS#11 (§6.5), so it is removed. The owner decided on the same day that the two grounds that remain are enough: the consent screen is the gate, and without the permission the MUP card cannot be used on macOS or Linux (D-536).

Every clause below is a requirement.

- **The protected authentication path is used whenever the module advertises it.** `pPin` is `NULL_PTR` and the module or the reader collects the PIN. Asking for the PIN is the fallback for modules that do not offer one — never a choice between two supported arrangements.
- **The PIN exists only for the duration of `C_Login`,** and is overwritten immediately afterwards. It is not left for the garbage collector, not held in a struct field, not captured by a closure that outlives the call, and not merely dropped.

  **It crosses exactly one process boundary, and that boundary is the second place in its path that this program does not own.** A vendor PKCS#11 module runs in a worker process of this program's own, because a module that kills its host must not take the agent, its windows and a batch in flight with it — measured, on a real module, and not survivable in-process. `C_Sign` requires a logged-in session and a session belongs to the process that opened it, so `C_Login` happens in the worker while the screen that collects the PIN belongs to the agent. The PIN is therefore written once, by the agent, into a pipe the agent created and the worker inherited.

  **What that costs, named exactly rather than minimised.** Between the two ends is a kernel pipe buffer. **It is not this program's memory, this program cannot wipe it, and its lifetime is the kernel's rather than ours.** It is freed when it has been read and the pipe is closed, and nothing this program does can make that happen sooner or prove that it happened. That is a real exposure and this clause does not pretend otherwise. It is permitted because it is a different object from the one §10 refuses for the PIN screen — there, the PIN would live in a DOM node, a script engine's heap and an inter-process message inside a browser process this program neither owns nor can reach, collected on a schedule that is not ours. Here both ends are ours, both are wiped, and the middle is the kernel's and is freed on read. The reasoning that refuses the first does not automatically refuse the second, and this clause says which is which rather than leaving it to be re-argued.

  **What bounds it, and every one of these is a requirement.** One write of the PIN's bytes and no more. Read immediately and in full by the worker. **Never buffered by this program on either side** — not through a buffered writer, not through a buffered reader, not through a queue, not through anything that would hold a copy after the call that put it there has returned. **Never an environment variable, never a command-line argument, never a file, and never a socket anything else on the machine can connect to.** Each of those is readable by another process running as the same user by ordinary means; an inherited pipe is not, and that difference is the whole reason this is the only boundary permitted.

  **What is unchanged, which is everything else.** Both ends are this program's own memory, are pinned, and are overwritten **through the pinned address** rather than through a slice header, because a loop that was elided and a loop that ran look identical through the header. No struct field, no closure outliving the call. Nothing retries a PIN, ever, for any reason. `ulMinPinLen` and `ulMaxPinLen` are read from the token and enforced by this layer *before* the write, so an invalid length never reaches the pipe and never reaches the card. The screen that collects it says it is Liro Bridge asking. And the AST guard that makes all of this a property of the code rather than of anybody's care **extends to the worker's own package**, which is new and must carry one from its first commit rather than acquire one afterwards.

  **This is the second exception to a clause written absolutely, and it is said here rather than left to be counted.** The first is the native dialog's own edit control, whose copy of the PIN is the operating system's memory: it cannot be wiped, only overwritten through the control's own interface, and it is, before the window is destroyed rather than by destroying it. **A third should be suspected of being a pattern rather than a case** — at which point this clause has stopped describing what the program does, and the honest move is to rewrite it rather than to add to it again.
- **It is never written anywhere by this program:** not to a log, not into an error, not into a report, not into the audit log, not to a file. That is a property of this program's own code, and clause 2's guard is what keeps it one.

  **What a crash can carry away, which differs by platform — and why.** This is about persistence and transmission: whether a copy of this process's memory, with the PIN in it, can be written to disk or sent anywhere. It is not about whether the memory can be read while the process lives; that is the paragraph after next.

  - **On Linux this program prevents it, and does.** Every process of this binary sets its core-file limit to zero, soft and hard, and marks itself not dumpable, before it does anything else (D-376). Measured with the installed package, the PKCS#11 worker crashed two ways: no core, no crash report, and the system's crash handler never called — where the same crash without the change left a full core and a report the desktop offers to send to a third party (D-377). The worker is the process the module runs in, so this covers the module's own copy of the PIN as well.
  - **On Windows it cannot, and that is a limit of the platform rather than of this program's effort.** Three mechanisms were measured and none closes it: `WerRegisterExcludedMemoryBlock` returns success and does not exclude the buffer from a full-memory dump; a per-process error-reporting disable returns success and cannot be shown to change what a report collects; and `CryptProtectMemory` does keep plaintext out of a dump but covers about 10 µs of a window that is the length of a card operation, which is under one per cent of it (D-292). The operating system may capture the PIN in a crash dump there, and nothing available to this program prevents it.

  **And the copy that matters was never this program's.** `C_Login` takes the PIN *by pointer*. The module reads it and may keep its own copy, in memory this program does not own, cannot reach and cannot wipe, for as long as it chooses. **That is not a limit of the mechanisms tried; it is a limit of handing a secret to somebody else's code**, and no protection of this program's own buffer can change it. Anyone reaching for something that covers more of the window should start here, because there is nothing to find.

  **Reading it while the process lives is a separate question, and the answer is narrower than it sounds.** On Linux the not-dumpable mark has a second effect: the kernel refuses another process of the same user the three routes by which one process reads another's memory — `ptrace`, `process_vm_readv` and `/proc/PID/mem` — including the process that started this one. Measured (D-381). **Ubuntu's own default, Yama at `ptrace_scope` 1, already refuses those routes to any process that is not an ancestor; that is the system's setting doing that work, not this program's, and a distribution may ship it off.** What the mark adds is the ancestor, and independence from that setting. **What remains open to code running as the same user, and this clause claims nothing about it:** anything that runs before the mark is set or instead of this program — an environment variable that preloads a library, a changed launcher or autostart entry, a GTK module; **the input path in front of the dialog.** On Linux the dialog's field is this program's own. It uses no input method, so it hands what is typed to none: in eight consecutive measured runs its process never connected to IBus (D-392, D-394). In every measured run it sent no text to the accessibility bus (D-385, D-392). **What happens to a key before it reaches this process is not measured.** On Wayland every key passes through the compositor, which runs as the same user and decides which client receives each key. This clause says nothing about what the compositor does with a key on the way, or which of its other clients it hands keys to. Windows' equivalent, a message queue this program does not own plus an IME, is unmeasured (open-items B4); the kernel pipe buffer of clause 2; what the module does with its copy; and anything running as root. On Windows none of these routes is closed by this program.

  **So the promise is bounded, and the bound is the window.** The PIN is plaintext for the length of one `C_Login` and no longer, in a process that holds nothing else of value. This clause forbids this program from *recording* the PIN, and on Linux from letting a crash record it. It does not claim that code running as the same user cannot reach it by the routes named above.

  *Amended 2026-09-27 (D-381).* The earlier text said, of every platform, that nothing available to this program keeps the PIN out of a crash dump, and that §6.5 concedes anything running as the same user can read it live. The first half was Windows' measurement; on Linux it stopped being true with D-376. The second was repeated from D-292 without being re-measured, and on Linux it is narrower than it read.

  *Amended 2026-09-28 (D-398).* The earlier text said, as a measurement, that every keystroke into the dialog was handed to IBus, "21 key events for 20 characters (D-380)", and it cited B1 for Windows' path. D-382 withdrew D-380's attribution, and D-383 and D-394 found that the dialog's process never talks to IBus. Windows' path is B4. Three entries corrected the finding, and none corrected this sentence, which quoted it. The finding was fixed and the quotation of it was not.
- **It is never retained between signatures, including between documents of one batch.** A card whose policy is one PIN per signature (§12.9) is asked again.
- **Nothing retries a PIN automatically, ever, for any reason.** One wrong PIN is one attempt. Three block the card, and for a national identity card unblocking means a visit to a police station.
- **The PIN screen says whose it is.** A person must be able to tell they are giving their PIN to Liro Bridge rather than to the card or to Windows. Other programs do not draw that distinction; this one does.
- **This layer enforces `ulMinPinLen` and `ulMaxPinLen` itself.** Measured: the token declares them and the module enforces neither — an empty PIN went straight to the card and cost an attempt. A declared limit describes what the card accepts, not what the module checks. And the limits are the token's, read when they are needed: measured, a MUP token declares 4 and 8 where a Pošta token declares 5 and 15, and both live in one person's drawer. A screen built around either pair is wrong for the other card.
- **The CNG path is untouched.** On Windows, where the operating system's own smart card provider collects the PIN, §6.5's arrangement is unchanged and none of this applies.

This bites only on the PKCS#11 path, and within it only on modules that do not advertise a protected path. **Measured on a Pošta card through SafeSign: it does not advertise one either — `CKF_PROTECTED_AUTHENTICATION_PATH` is clear, so every clause above is live on the path this project's PKCS#11 work is judged by. No module measured so far offers a protected path. The first clause is nonetheless checked per token every time, because the flag is a property of a token through a module rather than of an issuer, and a reader with a pinpad would answer differently through the same DLL.**

#### 6.5.2 When the window cannot put itself in front

On Wayland a client cannot raise its own window; the compositor decides. **This subsection states rules, not measurements.** The readings behind it are in D-337 and D-355, with their limits, and they stay there: a reading written into a specification stops being re-measured, and one of this subsection's earlier readings was overturned within a week of being written.

**What is built:** all of it. A new window for every request, the notification and the timeout as of D-529; asking GTK for the Wayland backend, the consent window's own sentence on an Xorg session, and the display server in the log and the audit entry as of D-540.

What the rules rest on, and nothing more:

- Whether a **new** window takes focus is the compositor's decision. It has been seen to; nothing below depends on it.
- An **existing** window cannot be relied on to come forward when this program asks.
- Whether **clicking a notification** brings the window forward is the desktop's behaviour. It has been seen to, with and without an activation token; nothing below depends on it either way.

Every clause below is a requirement.

- **A new window for every request.** Never a hidden window shown again, never one re-used between requests. It is the one arrangement that does not depend on raising an existing window, and it is what a person sees: a window that appears is one that was not there a moment ago.
- **A desktop notification alongside, where one can be posted.** It tells the person a request is waiting. It is withdrawn when the request is answered — approved, refused or timed out — not when the window closes (D-341, D-357).
- **The notification is best-effort, and its absence is never a refusal.** On a desktop with no notification service the agent logs plainly that it could not post one and carries on. Refusing to sign because a notification could not be shown would block a person for no security gain: the window exists either way, and the timeout protects either way.
- **The caller half is unconditional.** No request, header, parameter, configuration or pairing may suppress, defer, pre-answer or style the consent window. That clause is about the caller rather than about the compositor, and nothing here softens it.
- **Nothing in the security argument may depend on the window having been seen.** A request nobody answers times out as `CONSENT_TIMEOUT` and nothing is signed. That is the safe failure and it is the one this program already had: D-288 established that the code never assumed the window was in front — only this document's sentence did.
- **On Wayland the agent never chooses X11.** In a Wayland session its windows are Wayland windows or they do not open: the agent asks GTK for the Wayland backend before GTK starts, so a session whose Wayland socket cannot be reached gets no window rather than one under XWayland, and nothing is signed without a window (§6.5). Under X11 any local client can send synthetic input to any window, so another program could click Approve; this program has refused synthetic input in its own tests since D-094, and a desktop's display server is not a reason to relax that. F12 §4.1.
- **In an Xorg session any program of this user can operate the consent window, and the agent says so and records it.** A person who chooses an Xorg session at the login screen gets this program's windows as X11 clients, where any program running as the same user can press Approve and, by the protocol's design, read what is typed into this program's windows, the PIN included. The agent does not refuse: a refusal would lock out everyone whose hardware or remote desktop needs Xorg, against an attacker who has other routes on Wayland as well (next clause). Instead the consent window says, in its own text, that on this desktop other programs can press its buttons; the agent logs which display server it got; and every audit entry on Linux records it (§6.7), so a signature made under the weaker arrangement can be told apart afterwards.
- **The consent screen stops a caller that stays within the protocol, not code running as the same user, on either display server.** A caller that can only send requests cannot answer them, and the clause above about the caller keeps that unconditional. A program running as the same user is another matter, on Wayland too: §6.5.1 clause 3 names what it can reach before or instead of this program — a preloaded library, a changed autostart entry, a GTK module — and with any of them it can end the agent and start one it controls, and the agent's own process signs without a PIN once one has been entered (§6.5). X11 turns "replace the agent" into "send a click": a real difference in effort and in traces left, not a boundary Wayland holds and X11 lacks. Whether such a program can press Approve through the accessibility bus is not measured, on either display server.
- **Windows is unchanged.** The agent raises its window there, and this subsection permits nothing for it — the way §1.1 permits a linkage only for Linux and §6.5.1 permits a PIN in memory only for a module with no protected path.

*Amended 2026-09-27 (D-369).* The earlier text carried a table of three readings from D-337. The third — a clicked notification raised nothing and carried no token — was contradicted by D-355 §6: a notification with no action raised the window, by a mechanism not yet explained. The sentence beneath it, "no token without a desktop entry", was contradicted by the same readings: a token arrives whenever an action is invoked, with or without the entry. The second row has not been re-measured. The table was removed rather than corrected, because a corrected reading would be as liable to be overturned as the first, and none of the rules depends on any of them. What remains true is that the compositor decides — and the rules were always written so that it could decide either way.

*Amended 2026-09-28 (D-402).* The earlier text said "the X11 fallback is refused", and F12 §4.1 said that under Wayland another program cannot click Approve. Nothing refused it: no backend was requested and none was checked, and on an "Ubuntu on Xorg" session the agent's Settings window opened as an X11 client carrying the agent's pid, with nothing logged (D-402). F12 §4.1's sentence was true of `xdotool` and not of the attacker it was about, who has clause 3's routes on either display server. What the clause meant for a Wayland session is kept, and the backend request above is how it will be enforced; what it implied for an Xorg session was never decided, and is decided here — say it and record it, do not refuse. At this amendment none of the three mechanisms was built; they are since D-540, and the fallback it guards against — a Wayland session whose socket cannot be reached, with `DISPLAY` set — is measured there too.

### 6.6 What the consent screen shows

Decided: **document count, batch fingerprint, and the list of file names.**

Because file names arrive from a potentially hostile caller, they must be treated as untrusted input:

- **Render as text, never as markup.** The UI is HTML; a file name is inserted with `textContent`, never `innerHTML`.
- **Truncate.** Maximum 120 characters displayed, with the middle elided (`long-start…long-end.pdf`), so a long name cannot push the Approve/Cancel buttons off screen.
- **Strip control characters** and Unicode direction-override characters (`U+202A`–`U+202E`, `U+2066`–`U+2069`). These are used to make `invoice\u202Efdp.exe` display as `invoice exe.pdf`.
- **Cap the visible list.** Show at most 10 names, then "…and N more". Where a name opens its document (below), Details lists every name.
- **In the open where somebody else sent them.** For a request from a server or another program, names are in sight before Approve without opening anything: at most five, fewer where the certificates or the buttons need the room, never none, and then how many more there are (D-551).
- **A document that arrived can be read before it is approved (D-554).** Each name of a request that brought documents opens that document in the agent's own window: pictures of its pages, drawn by the agent's own renderer. Nothing in the document can act: no script runs, no link opens, no attachment is saved. What is opened is the bytes that arrived, by their place in the request — the same bytes the fingerprint covers and the signature is made over. A page that cannot be drawn whole says so, and the document can still be signed. Where only fingerprints arrived, the window says there is nothing to open.
- **Never treat the name as a path.** Display only; the agent must not open, resolve, or act on a name supplied over the API.
- The batch fingerprint (SHA-256 over the concatenated digests) is shown so a technical user can verify what was approved against what the calling application says it sent.

The application's display name shown on the screen is the one bound at pairing time, **not** one supplied in the signing request. Otherwise an application could pair as "Test" and later present itself as "Liro".

### 6.7 Audit log

Append-only, local, never transmitted.

Each entry contains: timestamp, certificate SHA-1 thumbprint, document count, requesting application, outcome, whether the documents' timestamps came from an issuer on the Trusted List (D61), on Linux the display server the consent window was shown on — Wayland or X11 (§6.5.2) — and the hash of the previous entry. The hash chain means an entry cannot be removed or altered without breaking every entry after it.

**Never written to the audit log:** JMBG, email addresses, file names, document contents, personal names.

Rotation by size. Export on user request. There is no upload path in the code.

#### When a chain cannot be continued

The hash chain's defining property cuts both ways. Because each entry
carries the hash of the one before it, an entry cannot be removed or
altered without breaking every entry after it — and **a corrupt final
line can never be appended to.** A power cut mid-write, a full disk, a
killed process: from that moment the last entry cannot be read, the next
`PrevHash` cannot be computed, and every signature after it goes
unrecorded. Measured: one truncated last line made every subsequent
append fail, permanently.

Refusing to append onto a chain nobody can read is correct — a hash
chain continued by guessing is not a hash chain — but it is not the end
of what has to happen. The rule is:

- **The broken file is left exactly as it is.** Never overwritten, never
  truncated, never renamed, never deleted. It is evidence up to the
  point it broke.
- **A new chain is started beside it**, in the same directory. The two
  are distinguished by file name; the original chain keeps the names it
  already had.
- **The new chain's first entry records the discontinuity**: which file
  preceded it, at which sequence and line it stopped, and why, as far as
  that is known. That record is part of what the entry hashes, so it
  cannot be altered without breaking the chain it starts.
- **The person is told once**, on the report screen, as a notice rather
  than an error: the log continued in a new file, and where it is. Only
  the entry that opened the new chain carries the record, so no
  subsequent signature repeats it.
- **The same applies when the log cannot be read at all** — a
  permissions change, a network drive that has gone away. A new chain is
  started whose first entry says the previous one was unreachable. The
  alternative is refusing to sign, and blocking a bookkeeper's afternoon
  over a log is worse than recording that the log moved.
- **Verification and export understand several chains.** Verification
  walks each chain separately — a new chain's first entry has no
  `PrevHash` by construction, so walking the whole store as one sequence
  would report the discontinuity itself as tampering — and reports each
  chain's own result alongside the breaks between them: "three chains,
  each intact, breaks on 12.03. and 04.09., with reasons". Export writes
  every chain.

The break is itself a fact worth recording rather than a state to escape
quietly. That is what append-only logs do.

### 6.8 Telemetry

**None.** The agent makes exactly six kinds of outbound network request, all of them functional and all of them explicable to the user:

| | To | When | What it sends |
|---|---|---|---|
| 1. **TSA** | the timestamp authority the person chose in Settings; none is chosen out of the box (§12.7) | once per document signed at B-T or above, up to three attempts | an RFC 3161 request: a SHA-256 digest of the signature value, a nonce, and the user name and password or client certificate the person entered for it. Never the document. |
| 2. **OCSP / CRL** | the addresses inside the certificates in the signature's chain, the timestamp's and the responders' | when B-LT is attempted, which the default does (§12.6) | OCSP: an `http` POST naming one certificate by its serial number and hashes of its issuer. CRL: a plain GET for the issuer's whole list. |
| 3. **TSL** | `www.mit.gov.rs`, the Ministry's published list; and `ec.europa.eu`, the Commission's list of other countries' lists | the first, each time the program lists the person's certificates. The second, only when that brings a newer list, properly signed, whose signer the program does not know (§11.1, D-542) | a plain GET. The second waits 5 seconds at most. |
| 4. **Update check** | `github.com`, this project's releases | once a day while the tray runs, unless switched off in Settings; when the person presses *Check for updates*; and for the installer itself, on Windows, only after the person presses *Install now* | a plain GET with the fixed `User-Agent: liro-bridge`. No version, no identifier. |
| 5. **AIA `caIssuers`** | the `http` or `https` address the certificate's issuer wrote inside the certificate, for that issuer's own certificate | while signing, for a certificate whose issuer is neither among those at hand nor in the Trusted List: once per such certificate per document. For a MUP card that is once per document, because its root is not in the list (D-514) | a plain GET of that address: no body, no cookie, no header of this program's. The address is the same for every certificate that issuer signs, so it tells the server which issuer and not which person. One attempt, 10 seconds, at most 1 MB read. The answer is used only if it is a certificate (D-524). |
| 6. **The cloud channel** (F14) | the server named in a `liro-bridge:` link the person opened, over `https` only, and only after the person has allowed that server by name | twice per link: once to fetch the request, once to return the answer. Never on a timer, never without a link | **Fetch:** a GET of the link's own address with `Accept` and `User-Agent: LiroBridge/<version> liro-cloud/1`. No cookie, no credential. **Answer:** a POST to an address on the same server, up to three attempts, carrying what a loopback caller would be given: the signed documents with the names the server gave them and the level each reached, or the signatures; which ones failed, by code; the counts; and the batch fingerprint. A signed document contains the signer's certificate. If nothing was signed: §7's code, with the reason's details when the request was refused before any window. |

Every one of them also shows the server this machine's network address, as any connection does.

Any other outbound connection is a bug.

*Amended 2026-12-28 (the owner, D-542):* the second address in row 3.

*Amended 2026-12-26 (the owner, D-529).* This section said four. The AIA fetch (§12.6) and the cloud channel (F14) were built without being added here.

---

## 7. Error model

**Errors are codes, not sentences.** The agent returns a stable machine-readable code; the SDK or the UI translates it.

```go
type Error struct {
    Code    Code           `json:"code"`    // "CARD_NOT_PRESENT"
    Details map[string]any `json:"details"` // optional, machine-readable
}
```

Rules:

- Codes are `SCREAMING_SNAKE_CASE`, stable across versions, and documented.
- Codes are never removed or repurposed. New situations get new codes.
- No human-readable message crosses the API. Not even in English. Not even "for debugging".
- `Details` carries structured facts (`{"reader": "Generic Smart Card Reader"}`), never prose.

Initial code set — extend as phases require, and document every addition:

| Code | Meaning |
|---|---|
| `NOT_PAIRED` | No valid pairing for this origin |
| `AUTH_FAILED` | HMAC, timestamp or nonce check failed |
| `CONSENT_DENIED` | The user pressed Cancel |
| `CONSENT_TIMEOUT` | The user did not respond in time |
| `NO_READER` | No smart card reader attached |
| `CARD_NOT_PRESENT` | Reader present, no card in it |
| `PIN_REQUIRED` | The card needs a PIN and none was supplied |
| `PIN_INCORRECT` | Wrong PIN |
| `PIN_LOCKED` | Card blocked, PUK required |
| `SESSION_EXPIRED` | The batch reached the session's limit (F2 §4.1); the documents that carry it were not signed |
| `CERT_NOT_FOUND` | No certificate with that thumbprint |
| `CERT_EXPIRED` | Certificate outside its validity period |
| `CERT_NOT_USABLE` | Certificate exists but cannot sign (wrong key usage) |
| `CERT_REVOKED` | Revocation check says revoked |
| `TSA_UNAVAILABLE` | Timestamp service did not respond after retries |
| `TSA_REJECTED` | Timestamp service refused the request |
| `PDF_INVALID` | Input is not a parseable PDF |
| `PDF_ENCRYPTED` | Input is password-protected |
| `SIGN_FAILED` | The card refused or failed to sign |
| `STAMP_GLYPH_MISSING` | The visual stamp needs a character the embedded font subset does not contain |
| `VERSION_TOO_OLD` | Client requires a newer agent |
| `INTERNAL` | Anything unclassified — always accompanied by a local log entry |

---

## 8. Coding conventions

### 8.1 Language

Go. Module path `github.com/veljaos/liro-bridge`. Latest stable Go.

### 8.2 Naming

- Packages: short, lowercase, singular, no underscores — `keysource`, `pades`, `trust`.
- Files: `snake_case.go`. Platform-specific files use build constraints and the suffix convention: `secrets_windows.go`, `secrets_darwin.go`, `secrets_linux.go`.
- Exported identifiers are documented with a comment beginning with the identifier's name.
- Acronyms keep their case: `PDFParser`, `CMSBuilder`, `TSLClient`, not `PdfParser`.

### 8.3 Comments

Comments explain **why**, not **what**. `// increment i` is noise. `// Once a PIN is entered this process can sign again without one, so a second batch would not re-prompt — see SPEC §6.5` is the reason this file exists.

Every non-obvious constant carries the measurement or the standard that produced it:

```go
// maxClockSkew is the window within which a request timestamp is accepted.
// Chosen at 60s: long enough for an unsynchronised desktop clock, short
// enough that a captured request is not replayable for long.
const maxClockSkew = 60 * time.Second
```

### 8.4 Errors

- Wrap with `fmt.Errorf("...: %w", err)` to preserve the chain.
- Sentinel errors for conditions callers branch on: `var ErrCardNotPresent = errors.New("card not present")`.
- The API layer maps internal errors to codes (§7). Internal error strings never reach a client.

### 8.5 Concurrency

- Every blocking operation takes a `context.Context` as its first parameter.
- A `Session` is not safe for concurrent use. The orchestration layer owns serialisation.
- No global mutable state. No `init()` that does work.

### 8.6 Dependencies

Minimal. Prefer the standard library. Before adding a dependency, record in `decisions.md` what it does, why the standard library is insufficient, and what the licence is.

Expected acceptable dependencies: a WebView2 binding, a systray binding, `golang.org/x/sys`, and a PKCS#11 binding in phase 11. **ASN.1 and PDF handling are written by hand** — see §12.1.

### 8.7 Formatting and CI

`gofmt` and `go vet` clean. `golangci-lint` with a configuration committed to the repo. CI runs: build for all target platforms, vet, lint, dependency-rule check, and the full test suite. A red CI blocks the phase.

---

## 9. Internationalisation

### 9.1 Locales

Exactly three, always with the script subtag:

- `sr-Latn` — Serbian, Latin script. **Default.**
- `sr-Cyrl` — Serbian, Cyrillic script.
- `en` — English.

**Never use a bare `sr`.** In CLDR, bare `sr` resolves to Cyrillic, which silently gives the wrong script to users who expect Latin. Treat a bare `sr` in any code path as a bug.

### 9.2 Mechanics

- One message catalogue per locale, in `internal/i18n/`, embedded in the binary.
- Message keys mirror error codes where they correspond: the code `CARD_NOT_PRESENT` has the key `error.card_not_present`.
- The UI selects a locale from user configuration, falling back to OS locale, falling back to `sr-Latn`.
- The split is by audience, not by "CLI vs window": code, comments, documentation, and every command's `--help`/usage text are English, like everything else developer-facing — a person invoking `liro-bridge --help` to learn what the program does is reading it the same way they'd read a comment. Everything a non-developer reads at runtime — CLI *output* (a certs listing, an error message, a progress line) and every window's text — is localised in all three catalogues. Log files are English regardless, for the reason already given: they are read by developers, not signers (D-092).
- A missing translation falls back to `en` and logs a warning. It never renders the raw key to the user.

### 9.3 Text that is not localised

Certificate subject fields, file names, error codes, and log lines are data. They pass through unmodified, in whatever script they arrive in. A Cyrillic name from a MUP certificate is displayed in Cyrillic even when the interface is in English.

---

## 10. Visual design

The agent's windows are HTML rendered in an embedded browser view. They must look like Liro applications, but the agent has **no dependency on the Liro Design System** — that is a React monorepo and cannot run here.

**One window is not HTML, and it is the PIN dialog.** §6.5.1's second clause requires the PIN to exist only for the length of one `C_Login` and to be overwritten immediately afterwards. That is a statement about this program's memory, and a page rendered in an embedded browser view is not this program's memory — the browser runs the page in a separate process, and the PIN would exist in a DOM node, a script engine's heap and an inter-process message this program can neither reach nor overwrite. So the PIN dialog is a native window this program draws itself, and it is the only one. **The cost is accepted deliberately and is not to be tidied away later**: its own code, its own three locales, and no design tokens, since §10.1's rule is enforced over CSS and a native window has none. It is also the familiar shape rather than the novel one — Windows already collects the PIN in its own window on the CNG path, and every other program that touches a Serbian card does the same.

The bridge between them is **design tokens as CSS custom properties**.

### 10.1 The token rule

The agent embeds a generated `tokens.css` containing every colour, spacing and typography value as CSS variables. Agent stylesheets use `var(--liro-*)` exclusively.

**A hex colour literal anywhere in the agent's CSS is a lint failure.** Not a warning. This is the same rule the design system enforces on itself, and it is the only thing that keeps the two looking identical over time.

If a value is needed that does not exist as a token, the answer is to add a token — not to write the hex.

### 10.2 Windows

All small, all keyboard-navigable, all trilingual. All but one are HTML; the exception is noted in the table and in §10.

| Window | Purpose |
|---|---|
| Signing | One window whose content changes: the documents, the certificate picker and the approval, how to sign, where the signature goes, then the progress and the report. |
| Placement | The page of a document with the stamp on it, dragged where it belongs. Opened from the signing window and returning to it. |
| Pairing | "«App» wants to connect." Approve / Deny. |
| Settings | Language, TSA, output naming, audit export, update preferences. |
| PIN | The card's PIN, on the PKCS#11 path only — never on the CNG path, where Windows collects it (§6.5). A native window rather than HTML, for the reason in §10. It says it is Liro Bridge asking (§6.5.1), which matters more here than elsewhere precisely because it looks like a system dialog. |

Plus a tray icon with a short menu.

**The signing window is one window.** It was several — a window for the
documents, a window for the approval, a window for the signing method —
each opening on top of the last, each taking the foreground, each
arriving somewhere else on the screen. Every step now replaces the
content of the window already open, and the window resizes to what that
step needs. The placement picker is the one exception, because it has to
show a page of the document at a size worth dragging on.

**No step of that window is ever visible on the way to another.** A step
is a screen a person is being asked something on; showing one for a
moment while the program is on its way somewhere else tells them the
flow went backwards. A page that has just been navigated to shows
nothing until the step that navigated to it says which screen it wants,
and the screen that covers a wait is the one that describes the wait —
"Preparing card…" from the moment Sign is pressed, not from the moment
the first signature completes.

**A step that asks nothing is not a step.** If a screen has no question
on it, its content belongs on the screen before it or in the thing it
was about to open, and the step comes out.

**A window's content is served from a virtual host, and that host's name
must not end in `.local`.** `.local` is reserved for multicast DNS (RFC
6762): Windows resolves such a name through mDNS before the virtual-host
mapping is consulted, and every page load pays a fixed ~2 s for it —
measured. Use a name under `.invalid` (RFC 2606), which is permanently
reserved and can never resolve.

### 10.3 Accessibility

Every interactive element reachable by keyboard. Focus visible. Approve is never the default focused button — the user must move to it deliberately.

*What is proved of this (D-537, 2026-12-26), on Windows, by a person's hands:* Escape reaches the page without a click and closes the server question, steps back and then closes the signing window, and closes Settings; Tab moves the focus into Settings. **That every element of every window can be reached and used by keyboard has not been tried**, and neither has any of it on Linux or macOS. An open list takes Escape for itself; a list that only has the focus does not.

---

## 11. Certificate rules — ground truth

Everything in this section was verified against real certificates from MUP, Pošta Srbije and Halcom. It is the part of the project you are most likely to get wrong.

### 11.1 Qualification is decided by the Trusted List, not by heuristics

The Republic of Serbia publishes an ETSI TS 119 612 XML Trusted List. It lists every recognised provider, its service certificates, and each service's status.

Primary rule: **a certificate is qualified if its chain terminates at a service that was `granted` in the TSL at the time of signing.**

Supporting evidence (used to enrich display, never as the primary test): the eIDAS policy OID and the `qcStatements` extension.

The agent fetches the TSL periodically, verifies its XML signature against the published signer certificates, caches it locally, and **works offline against the last known list**, displaying its age. It never fails closed because the network is down, and never fails open by pretending an unknown certificate is qualified.

The published signer certificates are built in. **One that is not is accepted only when the list in use, itself verified, announced it for this list's own address, or when the EU's list of other countries' lists names it for Serbia and is itself verified by a signer the list in use names**, never on the word of the list it signed (D-542). When a new list is refused, or the one in use is past its next-update date, the person is told in one sentence where certificates are shown, and signing goes on (D-538).

Note: the TSL contains **no `ServiceSupplyPoint` elements**. OCSP and TSA endpoints cannot be derived from it. They come from the certificate's own AIA extension or from configuration.

### 11.2 The eIDAS policy OID is present on all three issuers

Every end-entity signing certificate examined carries:

```
0.4.0.194112.1.2      QCP-n-qscd  (qualified, natural person, on a QSCD)
```

and `qcStatements` containing:

```
1.3.6.1.5.5.7.11.2    PKIXQCSyntax-v2
    0.4.0.194121.1.1  semantics: natural person
0.4.0.1862.1.1        QcCompliance
0.4.0.1862.1.4        QcSSCD
0.4.0.1862.1.6        QcType
    0.4.0.1862.1.6.1  esign
0.4.0.1862.1.5        QcPDS         (Halcom only; MUP and Pošta omit it)
```

`0.4.0.1862.1.6.2` is `eseal` — a legal person's seal rather than a natural person's signature. Recognise it; the UI for it comes in a later phase.

### 11.3 Issuer-specific policy OIDs — and a warning

| Issuer | Own policy OID in the end-entity certificate |
|---|---|
| MUP | `1.3.6.1.4.1.33589.1.1.0` |
| Pošta Srbije | `1.3.6.1.4.1.15672.10.142.1.0` |
| Halcom (legal-person branch) | `1.3.6.1.4.1.5939.10.1.6` |

**Warning:** Halcom's published Certificate Policy document states `1.3.6.1.4.1.5939.11.2.6`. The actual certificate contains `1.3.6.1.4.1.5939.10.1.6`. Different branch.

The lesson generalises: **populate the OID allow-list from real certificates, never from a PDF policy document.** Vendor documents are frequently stale or wrong. The same PKS document was found to label the single OID `0.4.0.194112.1.2` three different ways in three places.

### 11.4 Key usage differs between issuers — this breaks the obvious filter

| Issuer | KeyUsage on the signing certificate |
|---|---|
| MUP | `digitalSignature` + `contentCommitment` |
| Pošta | `digitalSignature` + `contentCommitment` |
| **Halcom** | **`contentCommitment` only** |

A filter requiring `digitalSignature` rejects every Halcom certificate.

> **Rule: a certificate is usable for signing if `contentCommitment` (a.k.a. `nonRepudiation`) is set. Never require `digitalSignature`.**

### 11.5 Two certificates with identical subjects

Serbian CAs issue **two** certificates per card: one for signing, one for authentication/encryption. On Halcom cards their **Subject DN is byte-for-byte identical** — same CN, same email, same serial number attributes. Only KeyUsage and the policy OID differ.

Consequences:

- The `contentCommitment` filter is not stylistic. It is the only thing that separates them.
- **A listing shows only signing certificates by default.** The authentication certificate is not a choice: it cannot sign, and on a Halcom card it carries the same name as the one that can. Showing it disabled — which F1 §6.1 asked for, on the reasoning that hiding it would make a user think their card was broken — shows the person their own name twice, the second time struck through, and makes every list twice as long for nothing. `certs --all` still shows everything. See docs/decisions.md.
- **A *signing* certificate that cannot be used right now stays visible, disabled, with its reason.** An absent card and an expired certificate are real choices temporarily unavailable, and hiding *those* is what would make a card look broken.
- **The certificate list must never rely on CN alone.** Every row shows: the name, the role derived from KeyUsage ("for signing" / "for login"), and the last four characters of the SHA-1 thumbprint.
- Certificate choice is explicit per session. There is no "remember last used" — on a bookkeeper's machine, several clients' certificates may be installed at once, and a remembered default becomes a wrong-signer incident.

### 11.6 Subject DN parsing — three traps

*The names and numbers in §11.6 and §11.7 are made up. Their shapes are the measured ones.* Until 2026-12-26 they were three real people's, one of them with a real JMBG (D-530).

**Trap 1: multi-valued RDNs.** Attributes appear twice inside a *single* RDN, joined with `+`:

```
2.5.4.5  = CA:RS-000000 + 2.5.4.5  = PNORS-0000000000000
2.5.4.97 = MB:RS-17491857 + 2.5.4.97 = VATRS-103026255
```

A parser that returns "the serialNumber attribute" returns one of the two, non-deterministically. **Iterate every value of every attribute.** Getting this wrong is the easiest way to leak a JMBG into a field meant for an internal reference number.

**Trap 2: personal identifiers everywhere.** All three issuers embed the national ID number as `PNORS-<13 digits>`. Halcom additionally uses `IDCRS-<ID card number>` and `PAS<CC>-<passport number>` for non-residents. Strip **all** semantic identifier prefixes, not only `PNORS`.

**Trap 3: the email address is in two different places.**

| Issuer | Email location |
|---|---|
| Halcom | `emailAddress` **inside the Subject DN** |
| MUP, Pošta | `rfc822Name` in **SubjectAlternativeName** |

Both must be scrubbed before anything is displayed publicly or logged.

### 11.7 CN is not the person's name

```
MUP:    "МИЉАН ТЕСТОЈЕВИЋ 000000000 Sign"      (Cyrillic, CA number, literal " Sign")
Halcom: "Miran Testovanović 000000"
Pošta:  "Tedžvel Teštović 000000000"
```

Do not write a regex for this. All three certificates carry `givenName` (2.5.4.42) and `surname` (2.5.4.4) as separate attributes. **Build the display name and the visual stamp from those.** Leave CN untouched for technical display.

### 11.8 Chain completion

| Issuer | Certificates embedded in the CMS of a signed document |
|---|---|
| MUP | **1** — the signer certificate only |
| Halcom | 3 — root + intermediate + signer |
| Pošta | 3 — root + intermediate + signer |

For MUP the chain must be built by the agent, from AIA `caIssuers` or from a bundled trust store. The chain must be present in the output regardless of what the source supplied.

**Halcom AIA defect:** Halcom's `caIssuers` points at a `.crl` file where RFC 5280 requires a certificate. Code that follows AIA blindly receives a CRL where it expects a certificate. Always verify the content type of what you fetched before parsing it.

### 11.9 Revocation endpoints

All three publish an OCSP address. **That does not make B-LT achievable for all of them**, which this sentence claimed from F0 (2026-08-31) until D-476: MUP's OCSP responder refuses a TCP connection, measured two days after it was written and again seventeen days later (D-076), and its CRL is 30 MB, against a 5 MB cap. Pošta's is reachable over HTTP. Halcom's has never been measured.

| Issuer | OCSP | CRL |
|---|---|---|
| MUP | `http://ocsp.mup.gov.rs/MUPGradjaniCAocsp` | `http://ca.mup.gov.rs/MUPGradjaniCA4.crl` |
| Pošta | `http://ldap-ocsp.ca.posta.rs/ocsp` | `http://repository.ca.posta.rs/crl/PostaSrbijeCA1.crl` |
| Halcom | `http://ocsp.halcom.rs` | `http://domina.halcom.rs/crls/...` |

Note that MUP's OCSP URL appears in the **end-entity** certificate, not in the CA certificate. Read AIA from the certificate being checked.

### 11.10 Hardware presence — decided per certificate, never once for the whole machine

Certificates remain listed in the Windows certificate store **after the card is removed**. Verified: with the reader empty, both Halcom certificates still enumerate normally.

> **Rule: presence is determined from `SCardListReaders` and reader state, or by attempting to open the key container. Never from the certificate being enumerable.**

The original wording above was ambiguous enough to permit computing presence once — "is there a card in any reader" — and applying that single answer to every hardware-backed certificate on the machine. Verified this is wrong: on a machine holding several clients' certificates (a bookkeeper's normal case, not an edge case — see §14.1), inserting one card marked *every* hardware-backed certificate as usable, including ones whose card was not present anywhere.

> **The rule stated precisely: presence is a property of one certificate, not of the machine. Determine it per certificate by attempting to open that certificate's own key — this never prompts for a PIN, only signing does — and treat `NTE_BAD_KEYSET` or `SCARD_W_REMOVED_CARD` from that attempt as "this certificate's card is not present." The reader-state check (`SCardListReaders`/`AnyCardPresent`) remains — it answers a different, coarser question, "is there a reader attached at all," and keeps its own message.**

Getting either check wrong produces the worst possible user experience: the agent offers to sign, the user clicks, enters a PIN, and fails five seconds later.

### 11.11 Windows provider reality

Verified on a machine with both middlewares installed:

- MUP and PKS both use **TrustEdgeID** (NetSeT). One middleware, two issuers.
- Halcom uses **Nexus Personal**, which registers a minidriver, so its certificates surface through `Microsoft Smart Card Key Storage Provider` — a CNG KSP.
- No vendor-specific KSP appears in the provider list. Everything goes through Microsoft's.

> **On Windows, CNG is sufficient for MUP, PKS and Halcom. PKCS#11 is not needed on Windows at all.** It is required only for macOS and Linux, in phase 11 and later.

Pošta's middleware (SafeSign) is the only one shipping macOS and Linux builds. On those platforms the agent must not stop at "no certificates found": it says where a person learns which cards and systems are supported — the documentation or the issuer — and does not name issuers itself, because a sentence that names them goes stale with every change an issuer makes.

*Amended 2026-09-27 (D-370).* The earlier text required the agent to say which issuers are supported. On Linux it did, for one day (D-365); the owner ruled that the naming belongs in the guide, where updating it is cheap, and accepted the cost: a Pošta holder no longer learns from the message that SafeSign is what they need.

---

## 12. PAdES rules — ground truth

Verified by taking apart three real signed PDFs, one from each issuer, and independently re-verifying their signatures.

### 12.1 Write the PDF and CMS layers by hand

Do not use a third-party PDF-signing library.

The `/ByteRange` calculation is the single place in this project where a bug produces a signature that *looks* correct, opens without error, and is invalid. That code must be ours, small, and covered by byte-exact tests. An imported library's bug here is a bug we cannot see.

ASN.1 encoding uses `encoding/asn1` from the standard library where it fits, with hand-written structures where it does not (CMS attributes, `qcStatements`, TSTInfo).

### 12.2 Signature dictionary shape

This is what a correct Serbian qualified PDF signature looks like, taken from working documents:

```
/Type      /Sig
/Filter    /Adobe.PPKLite
/SubFilter /ETSI.CAdES.detached
/ByteRange [0 offsetA offsetB lengthB]
/Contents  <hex ... zero-padded ...>
/M         (D:20260324155552+01'00')
```

The document timestamp added afterwards is a second revision with `/SubFilter /ETSI.RFC3161`.

### 12.3 CMS SignedData

```
version: 1
digestAlgorithm: SHA-256
signerInfo:
  sid: issuerAndSerialNumber
  signedAttrs:
    1.2.840.113549.1.9.3    contentType
    1.2.840.113549.1.9.4    messageDigest
    1.2.840.113549.1.9.16.2.47  signingCertificateV2
  signatureAlgorithm: sha256WithRSAEncryption
  unsignedAttrs:
    1.2.840.113549.1.9.16.2.14  signatureTimeStampToken
```

**There is no `signingTime` attribute, and there must not be one.** PAdES takes the time from the timestamp, not from the signer's clock. All three reference documents omit it.

**The signature is computed over the DER encoding of the signed attributes re-tagged as `SET OF`** (tag `0x31`), not over the implicit `[0]` as it appears in the structure. This is a classic error; it is why an independently written verifier is part of the test suite.

`signingCertificateV2` binds the signature to a specific certificate. Without it a signature can be replayed against a different certificate with the same key. Not optional.

### 12.4 Digest algorithms

| Where | Algorithm |
|---|---|
| Document digest (`/ByteRange`) | SHA-256 |
| Signature timestamp imprint | SHA-256 or better |
| Document timestamp imprint | SHA-256 or better |

**SHA-1 must never be produced as any of these, nor as the digest inside a signature.** Where a format defines SHA-1 as a *name* for something, it is used as that name and nothing rests on its strength: the certificate thumbprint Windows and the audit log identify a certificate by, the `/VRI` key of ISO 32000-2, and the issuer hashes of an OCSP request. The reference documents were signed by the state's own tool, which uses SHA-1 for the document-timestamp imprint. That is a defect to be aware of, not a pattern to copy — Pošta's TSA rejects SHA-1 outright.

### 12.5 Timestamp tokens use BER, not DER

Document timestamp tokens in real documents are **BER with indefinite length** (`30 80 ...`), not DER. A strict DER parser fails on them; `openssl pkcs7 -inform DER` fails on them.

> **The parser must accept BER for embedded tokens.** Documents signed through the state portal are common; a DER-only parser breaks on a large share of real-world input.

Output that we generate is DER.

### 12.6 Signature levels

**Corrected in session 33 to describe what the program does (D-433's instruction, [[D-462]]); a draft for the owner, who has not yet read it.** The table it replaces called B-T the minimum and B-LT the default, which described a goal rather than the program.

| Level | Contents | What the program does |
|---|---|---|
| B-B | Signature only | Produced when the person chooses *no timestamp* in Settings, with no question asked (D-531), when the request asks for it, on the hash-only path (the caller timestamps its own CMS), and when no timestamp could be had and the person agreed to sign without one (§12.8). |
| B-T | + signature timestamp | Produced when the timestamp authority the person chose in Settings answered. **None is chosen out of the box** (§12.7). |
| B-LT | + `/DSS` with certificates, OCSP responses, CRLs | **Reached only when every certificate that needs validation data got it** — see below. A level a calling program names, or a person **chooses** in Settings, is reached or refused with `LEVEL_NOT_REACHED`, and nothing weaker is saved (C26, D-469; D-476). |
| B-LTA | + archive timestamp | Not produced. |

**The default is "the best available", not a level (the owner, D-476).** Out of the box `signatureLevel` is empty, which means the most the evidence allows: B-LT where the issuer's revocation evidence can be had, B-T where it cannot, with no warning, because nobody asked for more. The report states the level reached. A level the person picks in Settings (B-B, B-T or B-LT) is a request and is held to the rule above, with the one exception in §12.8: the person may settle for less than they themselves chose. A configuration written before this rule, which cannot say whether its `b-lt` was chosen or was the old default, is read as the best available; a person who wants B-LT held as a request picks it again. **Built in D-478** (`docs/measure-before-release.md` 0.7). Until then the program did what D-469 built: the Settings level was kept at B-T with a warning when B-LT fell short. At the timestamp question, signing without one is offered at the best available and at a B-T chosen in Settings, whether the authority failed or none was chosen (D-534); not at a B-LT chosen in Settings (§12.8).

**What this replaces, and for how long.** From F0 (2026-08-31) until session 33 (2026-10-11), this table called B-T the "minimum" and B-LT the "default". The program could keep neither for anyone: no timestamp authority is built in, so a default install reaches neither B-T nor B-LT until the person configures one, and the citizens' ID card (MUP) cannot reach B-LT at all (D-076, D-466). The session 33 draft kept "requested by default" until D-476.

**What B-LT collects**, after reading how DSS 6.5 reaches BASELINE-LT (nothing of DSS is used; it is Java and LGPL): the signer's certificate and each issuer up to a trust anchor; the signature timestamp's authority and its issuers; and each delegated OCSP responder, unless its certificate carries ocsp-nocheck. An issuer is found among the certificates at hand, then in the Trusted List's CA certificates, then at the certificate's AIA address over HTTP, and is used only if it signed the certificate. A self-signed certificate, or one listed in the Trusted List, is an anchor and needs no evidence. For each of the rest: OCSP first, then the CRL; an answer is used only if its signature verifies under the issuer (or a responder the issuer certified) and it says good or revoked — *unknown* proves nothing. Evidence no newer than the timestamp is asked for once more and, if still no newer, embedded and reported. A `/DSS` already in the document is kept and added to. Only `http` and `https` are dialled: `ldap://` addresses are skipped, and **LDAP is not to be built** (the owner, D-470): the one Serbian certificate published only over LDAP, Pošta's intermediate, is in the Trusted List.

**A revoked certificate.** If the evidence says the signer's certificate or one of its issuers is revoked, **nothing is saved** and the document fails with `CERT_REVOKED`. If it says the timestamp authority or a responder is revoked, the document is kept at B-T and B-LT is not claimed.

**Whether a Serbian signature reaches B-LT is not answered, and by the owner's decision will not be answered here (D-519):** it needs a qualified timestamp, and there will be no contract for one. MUP's OCSP responder has refused every request measured and its CRL is over the 5 MB cap (D-076); Pošta's issuer is in the Trusted List, so its chain completes, but no Pošta B-LT signature has been made since that was read (D-281, session 33). The state's own signing tool stops at B-T with a document timestamp and no `/DSS`.

### 12.7 Timestamp authorities

**The program works with any RFC 3161 authority and ships with none chosen** (§12.6, D-519). Whether a signature carries a qualified timestamp depends on the authority the person chooses, and on nothing this program does.

**Settings offers four items, in this order, and each says in one sentence what the recipient of the document will see** (D-519, D-531):

1. a qualified authority, such as Pošta Srbije: contract needed; the person enters the address and credentials it gave them;
2. FreeTSA.org, free: labelled as an authority that neither Adobe Acrobat, Windows nor the Serbian Trusted List recognises (D-521). Its address is the only one the program knows, and requests to it are at least 1.1 seconds apart, inside its published limit;
3. no timestamp: B-B, and nobody is asked;
4. any other authority, by address.

**Nothing is chosen for the person, and the page says so.** The credentials entered for items 1 and 4 are sent only to the address entered beside them. A second free authority is added only if its published terms allow this use; on 2026-12-26 none did (D-531).

**Development and CI use Pošta's public test TSA:**

```
https://test-tsa.ca.posta.rs/timestamp1     user Test.Korisnik / password 123456
https://test-tsa.ca.posta.rs/timestamp2     client certificate (PFX), password 1234
```

The credentials are the ones Pošta publishes for testing. RFC 3161 version 1, `certReq: true`, nonce optional, **SHA-1 forbidden**. The second endpoint exercises client-certificate authentication, which is what production TSAs require — use it, do not only test the easy one.

### 12.8 TSA failure must never block

Three attempts with backoff. Then a clear choice presented to the user: choose another authority, sign without a timestamp (B-B, visibly marked), or cancel (DECISION 4, D-519; built in D-531).

**Signing without one is not offered, and nothing is saved, where that is not the person's to decide:** B-LT that was asked for, and any level a calling program named (C26). A program's own batch is not asked mid-run: the failure goes back to the program.

**Never silently downgrade the level. Never hang.** A TSA outage must not leave the user staring at a frozen window.

### 12.9 Timing and progress

Two different measurements, and the person's wait is the second:

- **The card alone:** the first signature takes about **4.9 seconds**; every later one in the same session about **0.41 seconds**, with variation under 2 ms across 90 operations. The first-signature cost is card initialisation, and there is no way to avoid it.
- **A whole document, 311 real ones on a MUP card with a timestamp (D-516):** the first of a batch took about **24.7 seconds**, every later one about **4.1**. The difference is the network: the timestamp, and revocation evidence that is asked for and not obtained.

Requirements:

- A distinct UI state, **"Preparing card…"**, covers the first signature. Five seconds of an unmoving progress bar reads as a hang, and the first document takes several times that.
- **The ETA is computed from the measured first signature, not from a constant.** Pošta is migrating to RSA-4096, which will be slower; hard-coded constants will become wrong.
- The agent must support **both PIN policies**: one PIN per batch, and one PIN per signature (`ALWAYS_AUTHENTICATE`). Detect at the first signature of a batch and adjust the ETA and the message. Only MUP is confirmed as one-PIN-per-batch; other issuers are untested.

### 12.10 Batch failure policy

If document 47 of 100 fails, **skip it and continue**, then present a report listing what succeeded and what did not. Aborting would force the user to re-enter the PIN for the remaining 53.

### 12.11 Output naming

`document.pdf` → `document-signed.pdf` by default. Suffix configurable. **The original is never silently overwritten.**

---

## 13. Visual signature stamp

Specified in detail because the geometry and the font handling are already proven and must be reproduced exactly.

### 13.1 Geometry

| Property | Value |
|---|---|
| Width | 190 pt (fixed) |
| Margin from page edge | 24 pt |
| Logo | 36 × 36 pt |
| Internal padding | 4 pt |
| Height by line count | index = lines: `[44, 44, 46, 56, 72]` |

Height grows with the number of lines actually drawn, so there is no empty space. Default corner `bottom-right`; explicit coordinates via an optional position parameter. A visual position picker comes in a later phase.

### 13.2 The font must be embedded

The PDF base-14 Helvetica cannot render Cyrillic, nor č ć đ š ž. Serbian names almost always contain at least one of these.

The stamp embeds a **subsetted NotoSans** as `Type0` / `CIDFontType2` with `Identity-H` encoding. The subset contains exactly the characters needed, which keeps the embedded file small.

Text is converted to two-byte CIDs for `Tj`. **If a character is not in the subset, throw a clear error naming the character and its code point.** Silently drawing nothing is worse than failing.

### 13.3 Page box resolution

Read `/MediaBox` from the target page. If it is not on the Page object, follow the `/Parent` chain — `MediaBox` is frequently inherited from the `Pages` node. Fall back to A4 only if it is genuinely absent anywhere. Works on any page, not only the first.

### 13.4 Separation from the invisible path

Stamp generation is a separate module, invoked **only** when a visual stamp is requested. The default behaviour — an invisible signature with `/Rect [0 0 0 0]` — must remain untouched when no stamp is requested.

### 13.5 Content

Up to four lines: label, signer name, optional identifier line, certificate serial and time.

**The personal identity document number is not shown by default.** It is personal data appearing on a document that will be sent to third parties. Available as an option, never the default.

The signer name is built from `givenName` + `surname` (§11.7), not by parsing CN.

---

## 14. Networking and ports

The HTTP server binds to `127.0.0.1` on the first free port in the range **17580–17590**.

The agent writes the actual port, its version, and its protocol version to:

```
Windows:  %LOCALAPPDATA%\Liro\bridge.json
macOS:    ~/Library/Application Support/Liro/bridge.json
Linux:    $XDG_RUNTIME_DIR/liro/bridge.json  (fallback ~/.local/state/liro/)
```

SDKs read this file to find the agent. **They must never scan ports.**

### 14.1 Multi-session machines

Accounting firms commonly run several users on one machine over RDP or terminal services. This is a supported configuration, not an edge case.

- One agent instance **per user session**, not per machine.
- The discovery file lives in the per-user directory, so each session finds its own agent.
- Sessions must not see each other's certificates, audit entries or pairings.
- The port range makes concurrent instances possible; the discovery file makes them findable.

---

## 15. Distribution

- **Open source**, public repository, permissive licence.
- Windows artefacts: **MSI** (per-user, no administrator rights; plus a per-machine option for GPO deployment) and a plain **EXE** for users who prefer it.
- Published on GitHub Releases.

### 15.1 Code signing

There is currently **no code-signing certificate**. Windows SmartScreen will warn on first run. This is a known, accepted condition, documented for users with a screenshot in the installation guide.

The build pipeline contains a **signing step that is currently a no-op**. When a certificate is obtained, it is filled in; nothing else changes. Do not design around its permanent absence.

### 15.2 Updates

Because there is no code-signing certificate, "signed package" means our own signature, not a Windows one:

- The agent embeds a **public key**. Every release is signed with the corresponding private key.
- The agent checks GitHub Releases **once per day**, verifies the signature of any new release before doing anything with it, and **asks the user** before installing. It never installs by itself.
- A release publishes two installers, one for one person and one for the whole computer, and the signed manifest says which is which. The agent takes the one that matches its own installation, because Windows Installer does not replace one with the other. **The per-user one is listed first**: agents up to 0.9.3 take the first (D-535). It refuses on a computer where Liro Bridge is installed for everybody.
- An update that fails says so in a window that stays until the person closes it, with the address of the releases page.
- The check is disableable in settings.
- The protocol carries a **minimum supported version** so an SDK can tell the user to update the agent rather than failing obscurely.

---

## 16. Testing

Five levels. A phase is not complete until its level of the pyramid is green.

### 16.1 Unit tests

ASN.1 structures, DN parsing, PDF object parsing, `/ByteRange` arithmetic, HMAC canonicalisation. Table-driven. Include the malformed cases: multi-valued RDNs, missing `MediaBox`, BER indefinite lengths, unusual whitespace in PDF dictionaries.

### 16.2 Golden files

Sign with a fixed test key and a fixed timestamp, compare the output **byte for byte** against a stored reference in `testdata/golden/`. This catches accidental changes to output structure that still happen to verify — the class of bug that is otherwise invisible until a validator somewhere else rejects it.

### 16.3 Real-document fixtures

Three real signed PDFs, one from each issuer, live in `testdata/pdfs/local/`. **They carry real people's data and are never committed**, so they exist on the owner's machine and nowhere else: in CI, and in anyone else's checkout, the tests on them skip.

`testdata/pdfs/made-up/` holds documents of the same shapes, signed by invented people with keys made for the purpose, so that the second test below runs in CI too (D-536). They stand in for the shape and not for the issuers: what a real CA's software writes is still read only on the owner's machine. Required tests:

- Parse all three; extract certificates, signatures and timestamps correctly.
- **Sign an already-signed document** and confirm that both the old and the new signature verify afterwards. Incremental update must not disturb the earlier revision. This is the single most important test in the project; if it fails, nothing else matters.

### 16.4 Independent verification

A verifier written independently of the signing code, which:

- recomputes SHA-256 over the `/ByteRange` and compares it to `messageDigest`
- verifies the RSA signature over the re-tagged `SET OF` signed attributes
- validates the timestamp token and its chain

Every generated signature is checked with it in CI. It has already been used successfully against all three reference documents, so its correctness is established independently of ours.

### 16.5 Fuzzing

The PDF parser accepts files from outside. Fuzz it. It must never panic, never allocate unboundedly, and never loop forever on malformed input.

### 16.6 The soft token

A test key source backed by a PKCS#12 file, implementing the same `keysource.Session` interface. It exists so the entire pipeline can be developed and tested with no hardware at all.

Two hard requirements:

1. **It is excluded from release builds by a build tag.** It must be impossible to enable in a shipped binary.
2. Any signature it produces is **visibly marked as a test signature** in the UI and in the audit log.

### 16.7 Manual acceptance

**Before any release that changes signing or the PDF this program writes**, output is checked in all four of: Adobe Acrobat Reader, the EU's DSS, pyHanko, and Poppler's `pdfsig`. All four run on the person's own computer, so no signed document, and no name or JMBG in it, is sent to anybody. PKS (moje.eusluge.rs) is optional. (The owner's decision, D-552; the earlier text named PKS, Inception and eUprava beside Adobe.) A release that changes neither says so in its record in `docs/decisions.md`, naming what it changes. (The owner's decision, D-536; the earlier text asked for it before every release.) **v1 changes signing, so v1 needs it.** What to sign, where to take it and what to write down is `docs/v1-validators.md`.

**This has not been done for any release up to and including 0.9.3** (D-523). 0.9.3 was released without it knowingly, by the owner's decision, because it changes no signing code (D-527).

Documented expectation: **Adobe will report "identity unknown" for MUP-signed documents**, because MUP's CA is not in Adobe's AATL trust list. This is not a defect and cannot be fixed in code. It is documented for users.

### 16.8 The validator landscape

The validators this project checks output against are not interchangeable — each proves a different thing, and a document rejected by one of them while accepted by the rest is not automatically this project's bug. Record what each one actually establishes:

| Validator | What it proves |
|---|---|
| **eUprava validator** | Legal validity under Serbian law. This is the validator that matters most for Liro Bridge's users: it is the one a Serbian qualified signature is legally judged against, and it is more authoritative for our users than Adobe's opinion. |
| **DSS, European Commission** (one of the four, §16.7; run locally, not the Commission's demonstration page) | Conformance to ETSI's PAdES specifications themselves. It is the ETSI reference implementation and produces the most detailed diagnostic report of any validator in this list — the first place to look when a signature is structurally wrong, not just rejected. |
| **PKS** and **Inception** | Registered qualified validation services under Serbian law. Their acceptance is independent evidence of legal validity, alongside the eUprava validator. PKS is optional before a release and the other two are not used (D-552): each is sent the signer's name, and none of the four in §16.7 stands in for what they prove. |
| **pdfsig** (Poppler) | That the signed bytes and the signature are unchanged, by a fourth independent implementation. It cannot tell that something was added after signing, and it does not read timestamps. |
| **pyHanko** | The most rigorous open-source PAdES implementation available. It enumerates every signature in a document, reports byte-range coverage per signature, and diffs revisions to classify exactly what an incremental update changed (form filling, DSS, LTA, or something else). Useful as a fast, local, offline check during development — see the diagnosis below for what it is not a substitute for. |
| **Adobe Acrobat** | What the user actually sees and judges the product by — that alone earns it a permanent place in this list, regardless of how it ranks against the others below. It is also demonstrably **stricter than the specification** in places: Adobe does not read `/ByteRange` through its general PDF object parser but scans it from raw bytes with its own dedicated scanner, before the rest of the document is even parsed (PDF 32000-1 §7.7.5 permits, but does not require, this). That scanner accepts only the exact shape real producers emit and rejects PDF that is otherwise entirely spec-conformant. |

**Measured case that motivated this table.** A document this project signed was rejected by Adobe Acrobat ("At least one signature is invalid", an empty Signature Panel) while **four independent implementations — pyHanko, pypdf, PDFium, and this project's own from-scratch verifier (§16.4) — accepted the same bytes as valid.** pyHanko in particular enumerated all signatures as `SignatureCoverageLevel.ENTIRE_REVISION` and reported no structural defect. The actual fault (documented in `docs/decisions.md`) was real, but specific to how Adobe's raw-byte `/ByteRange` scanner and its signature-widget renderer are stricter than the general PDF object model every other tool here parses through — not a case of Acrobat being wrong and everything else being right, nor the reverse.

The lesson this table exists to fix in place: **do not let a future change "simplify" a formatting decision back to a form Acrobat dislikes** on the reasoning that four other validators already accept it. Four acceptances are not proof a fifth, stricter reader will too — that is exactly the gap this section was written to close.

---

## 17. `docs/decisions.md`

The most valuable file in the repository.

It records what was decided, why, and **what was tried and rejected** — the last of which cannot be reconstructed from the code afterwards.

### Format

```markdown
## D-007 — Presence detection via reader state, not the certificate store

**Date:** 2026-09-01
**Phase:** F1

**Decision.** Hardware presence is determined by SCardListReaders and reader
state, never by whether a certificate enumerates.

**Why.** With the reader empty, certificates remain listed in the Windows
store; both Halcom certificates enumerated normally with no card inserted.
Deciding presence from enumeration would let the agent offer to sign,
accept a click, request a PIN, and only then fail.

**Rejected.** Attempting a signature to test presence — it triggers a PIN
prompt as a side effect, which is unacceptable for a liveness check.
```

### Rules

- Every phase appends at least one entry.
- Entries are numbered sequentially and **never edited or deleted**. A superseded decision gets a new entry that references the old one.
- Rejected alternatives are recorded even when the reason feels obvious at the time. It will not feel obvious in six months.
- Each phase document lists the decisions that phase must record. Recording more is fine; recording fewer means the phase is not finished.

---

## 18. Hard prohibitions

Violating any of these is a defect regardless of what else the code does.

1. **No network traffic** other than the six kinds §6.8 names: TSA, OCSP/CRL, TSL, the update check, the AIA `caIssuers` fetch and the cloud channel — each only to the address, at the moment and with the contents §6.8 gives.
2. **No signature without human approval.** No flag, no configuration, no header bypasses the consent screen.
3. **No JMBG, email address, personal name, file name or document content in the audit log or in any log file.**
4. **No `digitalSignature`-only key usage filter.** Use `contentCommitment`.
5. **No hex colour literals** in agent CSS. Tokens only.
6. **No bare `sr` locale.** Always `sr-Latn` or `sr-Cyrl`.
7. **No human-readable error messages crossing the API.** Codes only.
8. **No SHA-1** in a signature, a document digest, a message digest or a timestamp imprint. As an identifier a format defines, §12.4 says where it is allowed.
9. **`internal/pades` never imports `internal/api`.**
10. **No silent overwrite** of a user's original file.
11. **No silent downgrade** of signature level.
12. **The soft token is never present in a release build.**
13. **No presence detection from the certificate store.**
14. **No third-party library computes `/ByteRange`.**
15. **No "remember this certificate"** default across sessions.

---

## 19. Phase map

Three groups, fourteen phases. Each has a verifiable exit condition.

### Group 1 — signs on my own machine (Windows only)

| Phase | Content | Done when |
|---|---|---|
| **F0** | Repository, Go module, configuration, logging, i18n skeleton, `decisions.md`, CI, dependency-rule linter | `liro-bridge --version` runs; CI green |
| **F1** | Certificates: CNG enumeration, classification, TSL fetch/verify/cache/offline, reader presence | `liro-bridge certs` lists a real e-ID card and marks it qualified |
| **F2** | Hash signing: session, PIN, batch, timing measurement; soft token | Signature over a digest verifies with OpenSSL; CI passes with no hardware |
| **F3** | PAdES engine: parser, incremental update, placeholder, CMS, TSA, B-T, DSS, B-LT | CLI signs a PDF; Adobe reports the document unmodified; PKS validator accepts it |
| **F4** | Visual stamp: logo, subsetted font, geometry, Cyrillic | Stamp renders on all three fixtures with a Cyrillic name correct |
| **F5** | Agent windows: WebView2, tray, tokens, three locales, consent screen, audit log | A human clicks Sign, a signature appears, an audit entry is written |
| **F6** | Local signing: drag and drop, batch, ETA, output naming, shell integration | 100 documents, one PIN, from the agent window |

*First point at which shipping makes sense.*

### Group 2 — any program can call it

| Phase | Content | Done when |
|---|---|---|
| **F7** | Protocol: pairing, HMAC, nonce, port discovery, multi-session and RDP, jobs, error codes | Two sessions on one machine operate independently |
| **F8** | TypeScript SDK, documentation, examples | Integration into a third-party project in three lines of code |
| **F9** | One `sign`, and it shows the consent window; no credential on any command line | A release binary contains no signing path that skips the consent screen, proved by inspecting the binary |
| **F10** | Packaging: MSI and EXE, update channel, GitHub Releases, user guide | A stranger installs it and signs a document |

### Group 3 — runs everywhere

| Phase | Content |
|---|---|
| **F11** | PKCS#11 layer (cgo, cross-compilation) |
| **F12** | Linux: Secret Service, WebKitGTK, PDF preview limitation notice |
| **F13** | macOS: Keychain, WKWebView, SafeSign — **in v1 as a trial version** (see below) |

**Linux precedes macOS deliberately, and the order is not to be swapped back for tidiness.** A Linux machine is available today — a VPS or a virtual machine costs nothing — so the phase is built with the machine in hand, which is how every phase in this project has been built. macOS needs hardware that does not exist here, and writing it blind to verify later on a rented machine is the shape F11 spent a day proving does not work. Linux is also the cheaper place to meet the first platform that is not Windows: F11 measured `CK_ULONG` at 4 bytes on Windows and 8 on Linux, and the first encounter with a second platform will surface every wrong assumption about struct layout — better on a machine that can be rebuilt a hundred times for free.

**macOS is in v1 as a trial version, and says so.** *Amended 2026-12-26 by the owner (D-536).* v1 ships Windows, Linux and macOS, and the macOS one is called a trial version ("probna verzija") in the program itself — the main window's title and the version in Settings — in its file's name, and on the release page. What it stands on is CI's Mac: the packaged application is installed there, launched, and used from outside through macOS's accessibility interface, with every window photographed and a document signed with a software token (`build/macos/drive.py`). That is the test asking for the approval and pressing it, on a machine with nobody at it and a made-up key; the program gained no way past its approval screen for it. **The word is dropped when a person has used it on a Mac with a card**, and not before: F13 §4 lists what that takes. A failure of the macOS package does not hold back a release for the other two.

The four paragraphs below are the reasoning from before that decision. They are kept because what they say about writing a platform blind is why the word "trial" is there.

**macOS was out of v1, and F13 deferred rather than cancelled.** There is no Mac here and none to be had, so F13 cannot be built the way every phase of this project has been built — with the machine in hand, measuring rather than reasoning. The paragraph above gives the reason that matters: writing a platform blind and verifying it later on a rented machine is the shape F11 spent a day proving does not work. **So v1 was to ship Windows and Linux.**

The distinction between deferred and cancelled is the whole of this note. F13 keeps its number, its content and its place in this table, and **nothing in this document that names macOS is withdrawn** — not §1.1's closing bullet, not §6.4's Keychain row, not §14's `~/Library/Application Support` path, not §11.11's observation that PKCS#11 is required wherever there is no CNG. Each of those remains a statement about a platform this project intends to reach. What is withdrawn is any expectation that a *v1 release* covers three of them, and the one thing that would reopen the phase is a Mac.

**What deferring F13 costs is smaller than it looked, and the reason is a machine nobody has to own.** GitHub Actions offers macOS runners, and they are free on public repositories, which this one is. So most of F13 can be built the way every phase of this project has been built — with the machine in hand: compilation and cross-compilation, the Keychain logic of §6.4, the PKCS#11 layer of §11.11 against a software token such as softhsm, the packaging, and even opening a window and photographing it. What genuinely needs hardware on a desk is three things and they are the same three the exit condition already names: **a person clicking Approve** — §6.5's only real gate, which D-094 forbids being simulated — **a card and a PIN**, and **how Gatekeeper meets an unsigned program** (§15.1). This does not undefer the phase: it says that when it is taken up, most of it is measurable rather than reasoned, and that the part that is not is small and known in advance.

**And the Mac days will be days of finding, not confirming.** Everything Linux found had built and passed its tests first: a window host whose binding generates every asynchronous operation's finishing half and none of its starting halves, so the whole of Go→page was unreachable through it; a doc comment that described the opposite of what its own function sent, which the second host was then written to believe; pages that had drifted from their own documented design; and three places where the platform cannot do what the Windows contract says. A green suite on a platform this program has never run on is evidence that it compiles there, and it is not evidence of anything else.

**F3 is the hardest and riskiest phase and deliberately precedes all UI work.** If `/ByteRange` is wrong, everything built on top of it is wasted. F2's soft token exists so that F3 through F6 can be developed without a card.

---

## 20. SDK design principle

The SDK is thick. The README is thin.

Target integration, complete:

```ts
import { LiroBridge } from '@liro/bridge';

const bridge = await LiroBridge.connect({ appName: 'My ERP' });
const signed = await bridge.signPdf(pdfBytes);
```

The SDK is responsible for: reading the discovery file, pairing on first use, storing the device secret, computing HMACs, generating nonces, polling the job, handling consent timeouts, mapping error codes to typed exceptions, and checking the minimum agent version.

The integrator does none of it and should not know it happens.

> **If the README example needs more than five lines, the SDK is wrong — fix the SDK, not the README.**
