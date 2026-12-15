# Buyer Social-Audit CAPA Tracker

A single-binary tool for a garment export factory preparing for a brand or retailer social audit.
It keeps three things in one place: a **self-assessment against the code your customer sent you**, an
**index of where your evidence is kept** with expiry reminders, and an **append-only corrective-action
ledger** that says plainly whether any evidence stands behind each claimed closure.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, offline,
MIT-licensed tools for micro and small businesses in India and the Philippines.

**Explainer:** <https://sreenivas-sadhu-prabhakara.github.io/buyer-social-audit-capa-tracker/>

---

## Read this first: what this tool is not

**It does not make anybody compliant and it never claims to.** A self-assessment is the factory's own
record of its own work. It establishes nothing, certifies nothing and **proves nothing to an auditor**.
Every status this tool prints carries the basis it rests on and the fact that nobody outside the
factory has confirmed it. That sentence appears on every screen and at the top of every export.

**It is not an audit-washing aid.** It organises evidence and tracks corrective actions. It will not
generate narrative text that presents a factory as compliant, there is no readiness score anywhere in
it, and there is no feature that helps an open non-conformance disappear before a follow-up audit.
Where something is open, this tool's job is to keep it visible to the factory's own managers.

**It contains no audit scheme's content.** SMETA (Sedex Members Ethical Trade Audit), amfori BSCI,
WRAP and SA8000 are real programmes, and their audit codes, pillars, clause text and question sets are
the copyrighted property of **Sedex Information Exchange Ltd**, **amfori**, **Worldwide Responsible
Accredited Production** and **Social Accountability International** respectively. **None of that
content is reproduced here, in any form, paraphrased or otherwise.** It is not shipped, not seeded,
not hinted at by a placeholder, and there is no hidden file with a copy in it. The tool knows the
scheme *names* — those are facts, and you have to be able to say which audit you are preparing for —
and nothing else about them.

Two reasons, and the second is the one that would hurt you. It is not ours to copy; and these
documents are revised, so a factory working from a stale copy baked into a free tool would be
preparing meticulously for an audit that no longer exists. **You load your own copy of the code you
are audited against**, at the version your customer sent it, into a structure that ships empty.

---

## What it does

### 1. A self-assessment against the code you loaded

You type in, in your own short words, the requirements your customer is assessing you against — the
clause reference, a one-line summary, your own section grouping — and record where you have got to:

| Answer | What it means |
|---|---|
| `notAssessed` | Nobody has looked at it. **Where every requirement starts**, and counted as its own thing for ever after. |
| `conforms` | Your own view that you meet it. Your view, and nobody else's. |
| `observation` | Met, with something worth noting. |
| `nonConformance` | Not met, graded minor / major / critical (your own working grades, not any scheme's scale). |
| `notApplicable` | Does not apply here — **only an answer when it carries a reason**. |

The requirement text field caps at 600 characters on purpose. It asks for your own short summary, not
a transcription: a tool full of somebody else's copyrighted clause text is a tool that cannot be shared.

### 2. An evidence vault that holds no documents

Each row says what a document is, where the paper is kept, the dates on it and how complete the file
is. Six states, each its own column in every roll-up:

| State | What it means | What it is **not** |
|---|---|---|
| `missing` | The vault holds nothing against this row at all. | **Not a pass.** An absence. Blocking if the loaded code calls for it. |
| `expired` | Past its expiry, reported with **days elapsed**. | Never “0 days left”. |
| `expiringSoon` | In date today, not by the time your audit window closes — or inside your reminder lead. | Not a problem yet; a date to move before the auditor arrives. |
| `noExpirySet` | A reference recorded, no expiry date and no validity period given. | **Not “valid”.** Nobody can call a date they never typed in current. |
| `recorded` | Recorded, dated, in date for the whole window. | Still your own record, checked by nobody outside. |
| `notApplicable` | You say it does not apply, with a reason. | With no reason behind it, it is flagged. |

### 3. An append-only corrective-action ledger

Each action gets an owner, a due date and a trail. Three derived states, and this tool will not merge
the last two:

- `open` — no closure has been claimed (and flagged separately when past its due date);
- `closedWithEvidence` — closure claimed **and** at least one vault reference attached;
- `closedWithoutEvidence` — closure claimed with **nothing behind it**. An auditor asking to see the
  fix has nothing to look at, and the board says so in those words.

---

## Who it's for

Compliance officers, HR managers and owners at **garment export factories in India and the
Philippines** facing a brand or retailer social audit — where the person assembling the evidence also
runs HR, and where the corrective-action list from the last audit is somewhere in an inbox.

---

## The rules it implements

This tool implements no statute and no scheme. What it implements are its own stated rules, and they
are listed here so they can be argued with.

| Rule | Where it is implemented | Basis |
|---|---|---|
| A document is covered through the whole of its expiry date; the expiry day itself is nought days left and not yet expired | `internal/audit/evidence.go`, `date.go` | This tool's convention, matching how a certificate reads |
| “Nothing recorded” is a state of its own and is never read as compliant | `internal/audit/evidence.go` | This tool's rule, and the reason it exists |
| “No expiry configured” reads *no expiry set*, never *valid* | `internal/audit/evidence.go` | This tool's rule |
| An expired document reports days elapsed, never a countdown | `internal/audit/evidence.go` | This tool's rule |
| “Not yet assessed” never rolls up with “we meet this” | `internal/audit/code.go` | This tool's rule |
| Closed-with-evidence and closed-without-evidence are different states | `internal/audit/capa.go` | This tool's rule |
| The ledger appends only; corrections supersede and replace | `internal/audit/capa.go` | This tool's rule |
| The recording clock is the tool's; the asserted event date is the author's and may not be in the future | `internal/audit/capa.go`, `server.go` | This tool's rule |
| A 12-month validity from 1 January runs to 31 December; a one-month validity from 31 January runs to the last day of February | `internal/audit/date.go` | Ordinary calendar reading, tested including leap years |
| Reminder lead, 60 days | `internal/audit/register.go` (`DefaultLeadDays`) | **This tool's own convention, nobody's requirement.** Editable. |

**No statutory rates, thresholds or deadlines appear anywhere in this tool.** Minimum wages, PF and
ESI rates, maximum overtime hours and the rest are set by law and change. This tool tracks whether you
hold a document and whether it is in date — which is a different question from whether its contents
are lawful, and it does not pretend to answer the second one.

The twenty **empty labelled vault slots** the tool offers carry a label and a category and *nothing
else*: no dates, no validity periods, no legal assertion. Every one reads “nothing recorded” until you
fill it in, and the validity periods are left at nought deliberately — how long a fire NOC or a factory
licence runs depends on the authority that issued it, and there is no national figure anybody could
honestly seed.

---

## Install and run

Go 1.25 or later. Standard library only; no dependencies.

```sh
# build it once, then run the binary anywhere
go build -o buyer-social-audit-capa-tracker .
./buyer-social-audit-capa-tracker

# or run it straight from the source directory
go run .

# choose a different port or data file
./buyer-social-audit-capa-tracker -addr 127.0.0.1:8137 -data ~/audit.json

# the checks
gofmt -l .
go vet ./...
go test ./...
```

Then open <http://127.0.0.1:8080/>. It binds to the loopback address and is not reachable from your
network unless you deliberately change `-addr`.

Start under **Settings & data**: say which scheme and which document your buyer sent you, set the
audit window, add the empty vault slots, then type in the dates from your own papers.

---

## Your data: where it is and who can read it

One JSON file at the path given by `-data`, printed when the tool starts and shown in the interface.
Written with **owner-only permissions (0600)** and written atomically — to a temporary file in the
same directory, then renamed — so an interrupted write cannot corrupt what you had. Back it up by
copying that one file; it is in `.gitignore` and must never be committed.

**Who can read it.** On the machine it lives on: the operating-system account running the tool, anyone
with administrator or root rights on that machine, and anyone holding a backup, a disk image or a
cloud-sync copy of it. Nobody else — there is no account, no server and no sharing feature. If more
than one person in the factory needs it, give them a copy of the file, and understand that you have
then made a second copy of everything below.

**What a copy of this file would expose.** Not your documents — it holds none. It would expose:

- the shape of your compliance position: which documents you hold and which you do not;
- which of them are expired, and for how long;
- **every non-conformance you have recorded against yourself**, graded, with your own notes;
- every corrective action, who owns it, whether it is overdue, and whether you closed it with
  nothing behind it;
- and, row by row, **where in your factory the age proofs and wage registers are kept**.

That last line is why this tool stores references rather than files. **Age proofs exist precisely to
show that no worker is underage**, so the file they point at holds identity documents of people who
may be very young and are certainly in a weak position. Wage registers are not far behind. A tool that
held copies of those is a tool that could leak them.

Accordingly:

- **No document is ever uploaded or stored.** A vault row holds a reference — “HR cabinet 2, folder A”
  — in your own words. The tool never reads it, copies it or sends it anywhere.
- **No worker names, employee numbers or dates of birth.** There is no field for them. Coverage is a
  count in your own words (“42 of 42 production workers on file”), never a list of people.
- **Content hashes, not content.** You may store a SHA-256 digest of your own scan, which you compute
  with your own tools, so you can show later that the file you produce at the audit is the one you
  recorded. The tool stores 64 hex characters and never the file.
- **Nothing you type reaches a log.** The server logs no request bodies and no field contents.
- **Export filenames are fixed strings** — `evidence-vault.csv`, `corrective-actions.csv`,
  `self-assessment.csv`, `capa-ledger-trail.csv`. Nothing from your data, and above all nothing
  identifying a worker, ever reaches a filename.

**No outbound network call of any kind.** No account, no telemetry, no analytics, no update check, no
third-party script or font, and no connection to Sedex, amfori, WRAP, SAI or any brand portal. The
interface is embedded in the binary and talks only to the same loopback address.

---

## Tamper-evident: exactly what is and is not claimed

Each ledger entry is hashed with SHA-256 over its own contents and the hash of the entry before it,
under the version tag `social-audit-capa-v1`. `GET /api/verify` re-walks the chain and **names the
index of the first entry that no longer hashes to the value stored beside it**, whether it was edited,
removed or reordered. There is a test that serialises a ledger, edits a field inside it the way
somebody editing the data file would, reads it back and asserts the index.

What that claim is **not**: it will not stop anyone editing the data file — the file belongs to
whoever has the machine. And it cannot tell you the file was not replaced wholesale with one built
from scratch. For that, write the head hash down somewhere outside the machine at the end of each
round of corrective actions; the tool prints it for exactly that purpose.

---

## Exports

Four CSVs, each opening with two comment rows: that the column layout is **this tool's own working
layout**, and the honesty caveat.

**The layout is not any audit scheme's prescribed format** and no auditor has asked for it. SMETA,
amfori BSCI, WRAP and SA8000 each have their own corrective-action plan formats, which belong to their
owners and are not reproduced here. If your buyer sent you a CAP spreadsheet, **their** columns are
the ones to fill in; these exports are for your own records and for pasting into theirs. The layout
lives in exactly one file, `internal/audit/csv.go`.

The self-assessment export contains your own transcription of the code your customer sent you. Where
that code is a proprietary document, **the export is as restricted as the document is**: it is for you
and your customer, not for publication.

---

## Scope and accuracy — what it does **not** do

- **It does not establish compliance.** It cannot. Nothing in it is confirmed by anyone outside your
  factory, and every status says so.
- **It does not score you.** No percentage, no overall grade, no “audit-ready”. A percentage is how
  “eleven documents missing” becomes “89 per cent ready” on somebody's slide.
- **It ships no audit code** and no scheme content, and never will.
- **It checks nothing against the law.** It does not know your minimum wage, your overtime ceiling or
  your PF rate, and it never tells you whether a document's *contents* are lawful.
- **It holds no worker-level records** and no documents.
- **It is not legal advice** and it is not a filing service. It submits nothing and is connected to no
  scheme, brand or portal.
- **It knows only what you typed in.** A document you did not add cannot appear. A requirement you did
  not load cannot be assessed. A date typed wrongly stays wrong.
- **Multi-user is out of scope.** One file, one machine. There is no sync, and separate machines
  cannot share a register.

---

## Related tools in Open MSME

Two neighbouring tools cover ground this one deliberately does not:

- **[PoSH Act Compliance Box](https://sreenivas-sadhu-prabhakara.github.io/posh-act-compliance-box/)**
  — the Indian Sexual Harassment of Women at Workplace Act 2013: Internal Committee, policy, annual return.
- **[DOLE OSH Compliance Pack (RA 11058 / DO 198-18)](https://sreenivas-sadhu-prabhakara.github.io/dole-osh-compliance-pack-ra-11058/)**
  — Philippine occupational safety and health: safety-officer training, OSH committee, WAIR reporting.
  Published alongside this one, so the link may be a short while behind.

Those implement *named statutes* and the obligations that follow from them. This tool implements
neither a statute nor a scheme: it holds your own record of your preparation against whatever code
your customer sent. Where a buyer's code asks about harassment prevention or occupational safety, the
evidence you record here can point at the registers those tools maintain.

---

## Layout

```
main.go                      the binary: flags, embedded UI, loopback server
server.go                    stdlib net/http JSON API; no edit or delete route for the ledger
store.go                     one local JSON file, owner-only, atomic write
internal/audit/date.go       calendar days, no clocks and no zones
internal/audit/code.go       scheme NAMES, the self-assessment structure, the answer engine
internal/audit/evidence.go   the vault and the six-state expiry engine
internal/audit/capa.go       the append-only ledger, the hash chain, the three closure states
internal/audit/register.go   the aggregate, the roll-ups, the readiness board
internal/audit/csv.go        every export layout, in one file and nowhere else
web/                         the local interface
docs/                        the GitHub Pages explainer
```

## Licence

MIT. See [LICENSE](LICENSE).
