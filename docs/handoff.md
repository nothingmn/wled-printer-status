# Handoff — wled-printer-status, `0.12.1`

**Written 2026-12-10, the day `0.12.1` was installed and the operator watched it on the wall.** This file
replaces the `0.5.0` handoff it used to be; nothing in it is carried over from that one without being
re-read against the tree, the running instance, or `docs/installing-locally.md`. It is meant to stand alone:
if you need something that is not here, the documents in §10 or the tree have it, and where neither does,
this file says so rather than filling the gap.

Read this, then `AGENTS.md`, then `docs/product-requirements.md`. `docs/installing-locally.md` is the
run-by-run record — twenty-four sections: the install mechanics first, then one per release from `0.4.0` to
`0.12.1`, and the operator's own reading of the wall at the end — and it is where every claim below can be
checked against the command that produced it.

---

## 1. What this is

A **Prusa Connect service module** in Go that reads printers through the local Connect instance and drives
WLED lights: a colour for the state, a fill for the progress, words on a matrix panel, and one of the light's
own presets for a moment. It has two halves shipped as one directory — a **binary** the host runs as a child
process on stdio, and a **Svelte bundle** the host serves as the module's own pages under Settings,
Extensions.

The configuration lives in **the module's own store**, edited by that bundle through the module's routes. The
manifest declares five settings and all five are light addresses; there is no settings block to fill in.
That is why the UI is not a convenience: it is the only editing surface.

The product sentence is unchanged since the first design: **a light somebody walks past, not a screen
somebody opens.** Everything odd about the code follows from it. A panel is 16,384 pixels this module draws
and pushes a second at a time; a controller takes a small number of writes a second and is usually shared
with somebody's lighting; and neither the printer nor the controller is obliged to answer.

## 2. Where everything is

| | |
|---|---|
| Build host | `kevin`, `10.0.0.160`, RHEL 9 — `ssh -o BatchMode=yes robchartier@10.0.0.160 '<cmd>'` |
| Repository on the host | `/home/robchartier/prusa/wled-printer-status`, branch `main` |
| Public remote | `github.com:nothingmn/wled-printer-status` |
| Connect instance | Docker container `prusa_connect`; the module CLI is `docker exec prusa_connect /prusa_connect module …` |
| Module routes | `http://10.0.0.160:8080/api/v1/modules/com.github.aux.nothingmn.wled-printer-status/…` — **the `.aux.` matters; omit it and every route answers 404** |
| Module's own store | `/config/config.d/module-data/wled-printer-status/config.json`, **schema 10** |
| The settings document | `/config/config.d/wled-settings-4e93d67.json`, 157 B — the five slots `light1_address` … `light5_address`, unchanged since `0.10.1` because the options have not changed |
| The running release | `/config/config.d/wled-release-42394bd` — ten files plus `checksums.txt`, built from `42394bd`, version `0.12.1` |
| Panel | `morpheus`, `http://10.0.0.136` — 256 × 64, 16,384 pixels; driven whole (segment −1) |
| Strip | `CyberDesk`, `http://10.0.0.253` — 48 LEDs in six named zones; this module borrows **segment 2** |
| The way back | `/home/robchartier/wled-rollback/0.12.1-42394bd/` — holds `0.12.0`, its `SHA256SUMS` lists 24 entries and all 24 verified |
| Device backups | `/home/robchartier/wled-backups/<device>-<timestamp>/`, one directory per light per act |
| Signing key | `/home/robchartier/.prusa-signing/wled-printer-status/signing-key.pem`, `0600` inside a `0700` directory — **never copy it, print it, or commit it** |

**The `.core` symlink is the thing that breaks a fresh checkout, so it is the first thing to check.** `go.mod`
replaces the SDK with `./.core/sdk`, and `.core` is a gitignored relative symlink to the Connect checkout
(`ln -s ../prusa-connect .core`). A **bare `git archive` export cannot build** until that link is recreated
inside it as an absolute one (`ln -s /work/prusa-connect <src>/.core`), because a relative link to a host path
does not resolve inside a container. The relative form is right in the checkout and in the marketplace
builder, which is why `go.mod` names it that way.

## 3. State — what is on the host as this was written

- **The tree is clean at `8fa16e6`** ("The 0.12.1 install, seen on the wall"), level with `origin/main`.
- **The running version is `0.12.1`**, built from `42394bd` and staged at
  `/config/config.d/wled-release-42394bd`. Read back from the instance, `GET …/status` answers
  `build: {version 0.12.1, contract 1, store_schema 10}`.
- **Tag `v0.12.1` is at `1881875`**, the commit that wrote the install record; `8fa16e6` on top of it records
  the wall confirmation. Twelve tags exist in total (`v0.1.0`–`v0.5.0`, `v0.7.0`, `v0.9.0`–`v0.9.2`,
  `v0.9.4`, `v0.10.0`, `v0.12.1`) — several releases went out untagged, including `0.11.0` and `0.12.0`, so a
  tag is not evidence that a release happened and its absence is not evidence that one did not.
- **Readiness is `serving 7 declared 7`, `blocked: []`, `ready: true`.**
- **The store is schema 10**, 2,259 B, `c80b4238…a8979` — the same digest before and after the `0.12.1`
  install, because an install that only changes behaviour does not rewrite a document.
- **Two bindings, one printer, two lights**: `Hermes MK4` (`07e893bb…`) drives the whole panel and segment 2
  of the strip. `last_send.ok` is `true` on both.
- **Memory is about 17.5 MiB against the 32 MiB the manifest asks for.**
- **Fifteen rollback directories exist**, one per install from `0.3.0` onward. Thirteen of them are `0.6.0`
  through `0.12.1`, and each is two halves — the store put back first, then the release re-staged with
  `module add -approve -settings` and **one** restart.

## 4. The operator's settings, and why they must not be moved

These are his, not defaults, and a release that quietly overwrote them would be a regression he would see on
the wall rather than in a log. Read them before an upgrade, and read them again after.

| setting | value | why it is that |
|---|---|---|
| `timezone` | `America/Vancouver` | the zone a brightness window is judged in; `origin: operator` |
| `clock` | `24-hour` | his reading of the finish time |
| layout row, key for key | `bar: true`, `bar_band: top`, `bar_rows: 12`, `percent: true`, `percent_scale: 5`, `name: true`, `printer_name: true`, `remaining: true`, `ends: false`, temperatures / elapsed / material / layer all `false`, rotation `take-turns` at 15 s | the row he built and tuned; `percent_scale: 5` is what fits three digits where he wants them, and `ends: false` was a deliberate step back from a wider line |

`GET /bindings/{id}/layout` answers with `overridden: true` and `origin: store` when the row is his rather
than a default, and `GET /timezone` says `origin: store`, `source: operator`. If either of those says
otherwise after a release, the release moved his settings and that is the defect.

## 5. What the panel says, in order

The panel's statements are checked **in this precedence order**, and this order is the specification. A
`0.12.1` panel walks it top to bottom and stops at the first case that is true.

| case, in this order | what the panel says |
|---|---|
| a dialog is open | the dialog's own words — unchanged, and it outranks everything |
| the machine is `PAUSED` | `PAUSED 34%`, or `PAUSED` when there is no percentage it may present |
| the machine is `STOPPED` | `STOPPED`, the same way |
| a spool this build can name against a file that names another | `FLEX LOADED` / `FILE SAYS PETG` |
| no material reported at all, and a job on the bed | `NO FILAMENT` / `LOAD IT TO START` |
| otherwise, the nozzle below its target | `HEATING TO 240` / `FOR FLEX` |
| otherwise | the ordinary picture — the name, the percentage, the bar, the rotation |

`PRINTING`, `IDLE`, `BUSY`, `READY` and `FINISHED` are given **no** word on purpose: on each of those the
picture says more than a word would. The state table's `word` setting is a different feature and is
untouched by any of this.

- **Two lines, 42 characters a line** — the panel's own width at the scale the dialog's text is set in — and
  a statement that does not fit is **refused rather than clipped**, with the band shortened to one line
  rather than a line cut in half.
- **The `PAUSED` and `STOPPED` words sit outside the picture rotation.** They are a statement, held for as
  long as the machine stays in that state and re-pushed on the once-a-second repeat that keeps the controller
  in realtime. They are not one slide in three: the operator watched a forty-five-second window, saw the
  picture change every few seconds, and said a word that appeared one turn in three would read as a fault.
- **All of them are drawn where the job name is drawn.** A layout with that line off keeps the old picture;
  the statement is not given a place of its own. That is a deliberate constraint — one composer decides one
  band — and it is the first thing to check when a statement is reported missing.
- **A word is only shown while it may be trusted.** A paused machine whose readings have gone quiet says
  nothing rather than repeating `PAUSED` from a reading minutes old. A terminal word survives silence, as its
  colour does: nothing the printer says next would change that it was stopped.

## 6. Build, and what proves a build

Go is **not installed on the host and must not be**. Everything runs in `golang:1.26.11` as uid `1000`, with
the tree and the SDK checkout mounted:

```bash
docker run --rm --user $(id -u):$(id -g) \
  -e HOME=/tmp -e GOCACHE=/tmp/gocache -e GOPATH=/tmp/gopath -e CGO_ENABLED=0 \
  -v /home/robchartier/prusa:/work -w /work/wled-printer-status \
  golang:1.26.11 go test ./... -count=1
```

**The five Go gates**, all clean before a commit: `go build ./...`, `go vet ./...`, `go test ./... -count=1`,
`gofmt -l .`, and `CGO_ENABLED=1 go test -race ./...`. The suite is **589 tests** across seven packages —
427 in the root package, 49 in `internal/wled`, 48 in `internal/render`, 38 in `internal/printer`, 14 in
`internal/ddp`, 7 in `internal/text` and 6 in `internal/matrix` — and none of them touches a network or a
device: the fakes and `httptest` servers are the whole of it, and the ones about a five-minute outage move a
fake clock instead of waiting.

**The UI gates** are `pnpm run check` (`svelte-check`) and `pnpm run build`, on the bundle in `ui/`.

**Build a release from `git archive HEAD`, never from a dirty tree** — another writer has been seen restoring
files in this checkout mid-session. The UI half is only rebuilt when `git diff --stat <installed sha>..HEAD --
ui/` is non-empty; when that diff is empty the running bundle is copied out of the installed release and
`cmp` records that it is byte-identical. A stale bundle is a stale screen with every checksum still passing,
and a needless rebuild is a digest nobody can explain.

## 7. How a release goes out

1. **Both halves' versions agree.** `module.yaml`'s `version` and the `extension.Version(...)` the binary
   reports are compared by the host as exact strings; a mismatch is a refused start, not a warning. A version
   bump is therefore a decision, made in two places at once.
2. **The tag must end with the version in `module.yaml`.** `release.yml` fires on `release: published`, and
   the marketplace's builder hands that commit to Prusa for review. Pushing a branch publishes nothing.
3. **Beta is a GitHub pre-release flag**, not a version suffix and not a manifest field.
4. **`release.yml` signs with the environment named `release`**, which holds
   `PRUSA_CONNECT_EXTENSION_SIGNING_KEY`. The key lives in the GitHub environment; the file in §2 is the
   local copy and is never the thing that gets committed.
5. **`Check the release (dry run)` in `ci.yml` is the gate that actually matters.** It builds the release
   directory, signs it with a throwaway key made in the runner and thrown away, packs it and stops before the
   upload — so it proves the whole publish path on every push without needing a privilege. It silently
   skipped for three releases once, which is why it is worth reading its step output rather than the
   workflow's green tick.
6. **Install needs one restart of the core and nothing else.** `module add` writes the record; a core that is
   already answering read its record at start and will not read it again. Readiness is what says it came
   back.

```bash
docker exec prusa_connect /prusa_connect module add \
  github.com/nothingmn/wled-printer-status@0.12.1 \
  -from /config/config.d/wled-release-42394bd \
  -approve -settings /config/config.d/wled-settings-4e93d67.json
docker restart prusa_connect
```

## 8. What is proved, and what is not

**Proved, by command or by eye:**

- **The five Go gates and the two UI gates** on the release commits, including the race run.
- **Thirteen installs, `0.6.0` through `0.12.1`**, each with a verified rollback directory and exactly one
  restart. The `0.12.1` install finished with readiness `7/7`, zero `level=ERROR` lines and both lights
  `last_send.ok`.
- **The operator's own reading, on 2026-12-10, in his words: "stop, pause, wrong filament all confirmed
  working."** He was reading the wall, not the module's pages, and a report by eye is what it is — it is also
  the first hardware evidence for the three statements `0.12.1` added.
- **The ten-second bound has one measured number: about 2 s into a change and about 1 s out of it.** It is
  the operator's timing on the wall, not a stopwatch in an install log; `docs/installing-locally.md` §19–§23
  carry no bound of their own, and what they do carry is the module's own leg — the push following the
  reading by 0.0001 s typical, 0.0009 s worst — plus a start-up that reached both lights in 1.2 s and 2.9 s.

**Not proved:**

- **A restore at real hardware.** Snapshots, the confirmation and the safety copy are code and unit-test
  coverage; nobody has put a light back from a snapshot and compared the result to the backup.
- **A 12-hour clock on a real panel.** The setting exists, `clock: 24-hour` is what the operator runs, and the
  other branch is tested, not seen.
- **`frame.lit` against real pixels.** The count that the frame reports is the composer's own arithmetic; no
  reading has decoded the controller's pixels and compared the two. `GET …/frames` renders the frame, not the
  bytes pushed, so it can disagree with the wall — during a dialog it once reported 16,384 black pixels while
  the panel was carrying 748 red ones.
- **Discovery.** This module does not browse for lights. `POST /lights` with a typed address is how a light is
  added, and `docs/mdns-in-docker.md` is the host-side setting that would let a container see mDNS at all.
- **Replace.** Replacing a light is specified — identical hardware, segments matched by name — and no light
  has been replaced on these two.
- **The `PAUSED` and `STOPPED` words under a name-less layout.** They are drawn where the job name is drawn,
  so a layout with that line off is specified to keep the old picture; no one has run that layout and looked.

## 9. Traps

Each of these has cost somebody an afternoon. They are in the order a person meets them.

- **One writer per checkout.** Another agent's uncommitted work lives in this tree routinely. Never
  `git reset --hard`, `git checkout -- .` or `git clean` here, and commit only files you changed.
- **The panel rotates, so digest the picture before concluding anything.** A sample that reads one instant
  will show you a slide and not the statement. Draw every second of two whole turns, or compare against a
  picture the test stamped itself — which is what `TestAPausedPanelDrawsTheWordAndHoldsIt` does.
- **WLED's realtime hold is 25 s on these two controllers** (2.5 s is the firmware default; the module reads
  the figure from the controller). Stop pushing for longer than that and the light leaves live mode and
  reverts to its own segments. **A JSON state write does not end live mode**, so "I wrote the state and the
  pixels went back" is not a thing that happened.
- **`/job/state` carries a stop while `/state` goes `IDLE`.** A state read from `/state` alone cannot tell a
  stopped print from one that never started — which is why `STOPPED` was dead code until `0.12.1` and why
  `standingState` in `internal/printer` reads both.
- **The printer only reports a spool while a job runs.** An idle machine reports no material, so an absent
  material is not "no filament" and must not be drawn as one.
- **Amber is shared by four states** — `IDLE`, `BUSY`, `PAUSED` and `ATTENTION`. Colour alone cannot tell
  them apart, which is exactly the report that produced `0.12.1` ("everything was amber and nothing said
  paused").
- **`gofmt -l` exits 0 while listing files.** It is a listing, not a check. Any output is a failure, so run it
  and read it; do not rely on the exit code.
- **The race gate needs `CGO_ENABLED=1`.** The default `CGO_ENABLED=0` build silently has no race detector,
  and `-race` appears to pass because it does nothing.
- **`checks:` only take effect on a re-add.** They live in the declaration the host wrote at install, so an
  instance upgraded by swapping files keeps the old list — which is why releases that move permissions say
  "re-add the module after upgrading".
- **`module add` needs the full namespace**: `github.com/nothingmn/wled-printer-status`, not the bare
  repository name, which answers 404.
- **Both halves' versions must agree**, exactly, as strings (§7.1).
- **A newer store is refused by number.** The document carries `storeVersion` (10 today) and a build asked to
  read a higher one refuses it by naming both versions rather than guessing. That is why a rollback carries
  the store with the binary, and why the store is put back first.
- **Staging needs a root container over the config volume.** The volume is root-owned on the host, `docker cp`
  lands files as uid 1000, and the module's own container drops `CAP_CHOWN`, so the `chown` from inside it is
  refused. Use a throwaway container over the volume with `--security-opt label=disable`, then verify with
  `docker exec -u 10001 prusa_connect … sha256sum -c checksums.txt`.

## 10. Where the detail lives

| document | what it is for |
|---|---|
| `AGENTS.md` | the invariants that cost blood, the gates, the traps in their technical form |
| `docs/product-requirements.md` | locked 2026-11-19; eight screens; what is a requirement and what is a preference |
| `docs/installing-locally.md` | §1–§8 the install mechanics; §9–§10 the `0.4.0` and `0.5.0` installs; **§11–§23 one section per release from `0.6.0` to `0.12.1`**, each with its gates, install output, proofs and rollback; **§24 the operator's reading of the wall** |
| `CHANGELOG.md` | one entry per release, in the same order, written for a person |
| `README.md` | the module as an outsider meets it, plus how to install it without the marketplace |
| `docs/mdns-in-docker.md` | the mDNS setting, its check and its undo |
| `docs/design/`, `docs/style-guide.md` | the screens' mockups and the design system they are built on |

**The two facts a reader most often needs and most often gets wrong:** installing restarts the core — the
install is not finished until the container comes back and readiness says so — and a light is found by typed
address, never by browsing.
