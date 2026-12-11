# Installing it on a running Prusa Connect

This is the record of one install, on the operator's own host, with the commands as they were run and
the output they gave. A person repeating it needs a Prusa Connect that runs modules, a WLED controller on
the same network, one printer, and **no Go toolchain on the host** — the container is the whole toolchain.

The host is `kevin` (`10.0.0.160`), the instance is the two containers `prusa_connect` and
`prusa_connect_db`, the controller is `morpheus` at `http://10.0.0.136` — a 256×64 panel, 16,384 pixels —
and the printer is `Hermes MK4`, device id `07e893bb-b922-4ff0-9ad3-061b957400c3`, printing while this was
done, so every reading below is a real one that has since moved on.

The release below was built from commit `156b51f`, which is what the working tree held when the build ran;
the manifest that went into the release is that commit's `module.yaml`. Check `git log -1` before you build
and know that the binaries you install are the ones your tree is at, not the ones `main` moved to since.

## 1. The release is one directory with a binary per declared platform

`module.yaml` declares four platforms, so the release carries four binaries named
`<name>_<GOOS>_<GOARCH>`, `.exe` added for Windows, and the manifest at its root. The name and the platform
list are the manifest's; the host looks the file up by both, and refuses a release that ships no binary for
the platform it is running on.

```console
$ cd ~/prusa/wled-printer-status
$ docker run --rm --user $(id -u):$(id -g) \
    -e HOME=/tmp -e GOCACHE=/tmp/gocache -e GOPATH=/tmp/gopath -e CGO_ENABLED=0 \
    -v /home/robchartier/prusa:/work -w /work/wled-printer-status \
    -v /tmp/wled-release:/out \
    golang:1.26.11 sh -c 'for p in linux_amd64 linux_arm64 darwin_arm64 windows_amd64; do
      goos=${p%%_*}; goarch=${p#*_}; ext=; [ "$goos" = windows ] && ext=.exe
      GOOS=$goos GOARCH=$goarch go build -trimpath -o /out/wled-printer-status_${goos}_${goarch}${ext} .
      echo "exit[$p]=$?"
    done'
exit[linux_amd64]=0
exit[linux_arm64]=0
exit[darwin_arm64]=0
exit[windows_amd64]=0
```

`CGO_ENABLED=0` is not optional: the binary runs inside the Prusa Connect container, so it has to be
static. The parent directory is mounted rather than this one because `go.mod` replaces the SDK with
`./.core/sdk`, and `.core` is a relative symlink to `../prusa-connect` — the same path resolves on the host
and under the mount. `/out` is a second mount so the release lands outside the repository; a build
artefact does not belong in the tree.

```console
$ cp module.yaml /tmp/wled-release/module.yaml
$ ls -l /tmp/wled-release
total 36968
-rw-r--r--. 1 robchartier robchartier     477 Nov 18 12:49 checksums.txt
-rw-------. 1 robchartier robchartier    4768 Nov 18 12:49 module.yaml
-rwxr-xr-x. 1 robchartier robchartier 9293698 Nov 18 12:49 wled-printer-status_darwin_arm64
-rwxr-xr-x. 1 robchartier robchartier 9727883 Nov 18 12:49 wled-printer-status_linux_amd64
-rwxr-xr-x. 1 robchartier robchartier 9015083 Nov 18 12:49 wled-printer-status_linux_arm64
-rwxr-xr-x. 1 robchartier robchartier 9803264 Nov 18 12:49 wled-printer-status_windows_amd64.exe
```

## 2. `checksums.txt` is optional, and unforgiving

The install verifies a checksum file when the release carries one, and records a digest of what it wrote
either way. A release that carries one must list **every** file in the directory but `checksums.txt` and
`checksums.txt.sig` — a file beside it that the list leaves out is refused, because it would be installed
with nothing having checked it. So the file is written from the directory, not by hand:

```console
$ cd /tmp/wled-release
$ sha256sum module.yaml wled-printer-status_linux_amd64 wled-printer-status_linux_arm64 \
    wled-printer-status_darwin_arm64 wled-printer-status_windows_amd64.exe > checksums.txt
$ cat checksums.txt
551258e87bb9193d26eb58abab179543b989cc640d5f67562cd6fec4ff8c85dc  module.yaml
b3d2d47c1a72321c52b3371c7a3af9c05dbb6ba41ae26342f7e1daa5dc010da9  wled-printer-status_linux_amd64
b9f288dd57d01ba9eccd6060b409af51123539ccd1b77bb8fd4f4096e55cbe6f  wled-printer-status_linux_arm64
a5a5a5e378ede6d94e7f5ba25a198f2753f0ae8533077afb53078dcee22bf17e  wled-printer-status_darwin_arm64
214ba33a0b08242f47fdbd7757d4e42db904f184094d47f9085a788e823056d1  wled-printer-status_windows_amd64.exe
$ sha256sum -c checksums.txt
module.yaml: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_windows_amd64.exe: OK
```

There is no `ui/` directory and no entry for one in the release this record installed, because the manifest
that release carried had no `ui` block: this module drew nothing in the app then. The release is the
manifest and the binaries and nothing else. (The bindings tab came later — see run nine — and a release
that carries a bundle lists it in `checksums.txt` like every other file.)

## 3. Copy the release where the core can read it

`/config/config.d` is a Docker volume and the only writable place the core can see. The two files the
install reads go there, and the declaration the install writes lands beside them.

Ownership is the trap. `docker cp` preserves the number the source file carries, so a copy made from a
normal user account lands owned by uid 1000, while the core runs as `prusa` (uid 10001) — and the volume's
root is `0750 prusa:prusa`, so **root inside the container cannot read it either**: the container runs with
`no-new-privileges` and no `DAC_OVERRIDE`. The first attempt failed on exactly that:

```console
$ docker exec prusa_connect /prusa_connect module add … -from /config/config.d/wled-release-0.1.0 …
prusa-connect: read the release's module.yaml: open /config/config.d/wled-release-0.1.0/module.yaml: permission denied
```

The fix is to land the files owned by `prusa` in the first place: untar them as that user, since `tar` run
by `prusa` creates what it extracts, and give the manifest mode 0644 — it is 0600 in the working tree, which
is what the copy carried.

```console
$ docker exec prusa_connect mkdir -p /config/config.d/wled-release-0.1.0
$ tar -C /tmp/wled-release -cf - . | docker exec -i prusa_connect tar -xf - -C /config/config.d/wled-release-0.1.0
$ docker exec prusa_connect chmod 644 /config/config.d/wled-release-0.1.0/module.yaml
$ docker exec prusa_connect ls -l /config/config.d/wled-release-0.1.0
-rw-r--r--. 1 prusa prusa     477 Nov 18 19:49 checksums.txt
-rw-r--r--. 1 prusa prusa    4768 Nov 18 19:49 module.yaml
-rwxr-xr-x. 1 prusa prusa 9293698 Nov 18 19:49 wled-printer-status_darwin_arm64
-rwxr-xr-x. 1 prusa prusa 9727883 Nov 18 19:49 wled-printer-status_linux_amd64
-rwxr-xr-x. 1 prusa prusa 9015083 Nov 18 19:49 wled-printer-status_linux_arm64
-rwxr-xr-x. 1 prusa prusa 9803264 Nov 18 19:49 wled-printer-status_windows_amd64.exe
```

The untar lands as `prusa` without being told to, because `docker exec` runs as the image's own user —
`uid=10001(prusa) gid=10001(prusa)` — and `tar` creates what it extracts as whoever runs it. Prove the core
can read the release before you install it, as the core's uid rather than as your own account:

```console
$ docker exec -u 10001 prusa_connect sh -c \
    "cd /config/config.d/wled-release-0.1.0 && sha256sum -c checksums.txt"
module.yaml: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_windows_amd64.exe: OK
```

A `permission denied` here is the same failure the install would hit a minute later, caught while nothing
is half-installed.

## 4. The settings the install writes into the declaration

`-settings` takes a JSON file whose keys are the options `module.yaml` declares. Nothing else is accepted:
the host checks every key against the manifest when it starts the module, and a key the manifest does not
name refuses the start.

**Read §4a before repeating any of this.** Every run in this record up to the 0.2.0 deploy installs a
manifest that declared those options. The manifest no longer declares any, so the flag now carries nine keys
the host refuses at start; the table below is what the *old* releases read, and `controller_address` in
particular is a setting a new install does not have.

| key | what it is here |
| --- | --- |
| `message` | the default line; left at the manifest's own words |
| `controller_address` | `http://10.0.0.136` — the one controller for an install that lists no `bindings`. It is **no longer required**: an instance that names several printers in `bindings` has no single address to name, and the module refuses to start only when neither is written. The egress entry names this setting |
| `printer` | `07e893bb-b922-4ff0-9ad3-061b957400c3` — the device id, so a second printer arriving later cannot change what this instance watches |
| `brightness` | `128` — written once at start and never moved afterwards, unless a schedule is written, where it is the value that stands between windows |
| `brightness_schedule` | a list of windows, one per line (`from`, `to`, `brightness`, optional `days`); empty is the fixed brightness this instance has always run at |
| `timezone` | the IANA zone a `brightness_schedule` is judged in, such as `America/Denver` — required whenever a schedule is written, and never defaulted to the container's clock |
| `segment` | one segment of a controller that carries several, or `-1` (the default) for the whole controller. A named segment is borrowed, drawn in, and given back; that mode writes no brightness and no power |
| `bindings` | the whole topology as one JSON list — one line per printer with its `controller` and optionally its `segment` — and it wins over the four settings above it when written. The release in run nine is the one that reads it; no install in this record yet carries a settings file that lists more than one binding |

```console
$ cat /tmp/wled-settings.json
{
  "message": "Wled Printer Status is serving.",
  "controller_address": "http://10.0.0.136",
  "printer": "07e893bb-b922-4ff0-9ad3-061b957400c3",
  "brightness": 128
}
$ docker exec -i prusa_connect sh -c "cat > /config/config.d/wled-settings.json" < /tmp/wled-settings.json
```

## 4a. The manifest declares no options — what that changes about installing

`docs/product-requirements.md` §4 keeps the manifest to what the host requires — "name, kind, version,
platforms, permissions, egress, memory, lifecycle. No `options` carrying the product's data model" — and the
release after 0.2.0 is the first one whose `module.yaml` is actually in that shape. Four consequences, in the
order a person installing it meets them.

**1. `-settings` is unnecessary, and with the old file it is fatal.** The flag is optional; leaving it off is
the install a fresh operator wants. Passing the nine-key file is accepted by `module add` — with no options to
mask, `resource.Restore` copies the block into the declaration unvalidated — and then the module fails to
start, because every key in it is one the module does not read:

```console
$ docker exec prusa_connect /prusa_connect module add github.com/nothingmn/wled-printer-status@0.2.0 \
    -from /config/config.d/wled-release-<sha> -settings /config/config.d/wled-settings.json -approve
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
…
# then the instance answers, on its first start:
#   the config block carries a key this type does not read: "bindings", "brightness", "controller_address",
#   … . This module's manifest declares no settings
```

That sentence is the host's, from `moduleSettings` in `internal/app/resourcehost/settings.go`; it is read in
the host's source rather than provoked on this instance, because provoking it costs the operator a restart of a
working module. A `-settings` file holding `{}` installs cleanly and does nothing.

**2. Leaving it off empties the declaration's `config:` block, and that is correct.** `keptSettings` keeps a
stored key only where the new manifest declares it with the same type, so a reinstall over 0.2.0 carries none
of the nine forward. The store on the data directory is untouched and is what the module starts on.

**3. A fresh install starts with nothing configured, and that is a supported state.** No options means no
settings block, and the module must not refuse a start for want of something the host cannot send. Proved on
this tree, against a fresh data directory, with `go test`:

```console
$ docker run --rm --user $(id -u):$(id -g) -e HOME=/tmp -e GOCACHE=/tmp/gocache -e GOPATH=/tmp/gopath \
    -e CGO_ENABLED=0 -v /home/robchartier/prusa:/work -w /work/wled-printer-status golang:1.26.11 \
    go test -run TestAFreshInstallStartsOnNoSettingsAndAnEmptyDirectory -count=1 -v
=== RUN   TestAFreshInstallStartsOnNoSettingsAndAnEmptyDirectory
--- PASS: TestAFreshInstallStartsOnNoSettingsAndAnEmptyDirectory (0.00s)
PASS
```

It asserts the start is not refused, that it runs no binding, that the store is written empty at the current
schema version, and that the second start reads that store instead of looking for settings again. The line the
start writes is:

```
wled-printer-status: nothing is configured and nothing was sent, so this start runs on the defaults this module's code holds: its pages answer, it drives no light, and the first light is added on its own Bindings screen. The configuration store was written empty at <data directory>/config.json, schema version 5
```

The test asserts that line, so a start that stopped saying it fails the suite rather than quietly changing what
a person reads in the log.

**4. The manifest's egress had to stop naming a setting.** Both entries used to be `option:
controller_address`, and the host's manifest parser refuses an `option:` that names a setting the manifest does
not declare. So the two controllers this module is proven against are written out as `host:` entries, each
naming both ports a WLED controller answers on. That is the one place this manifest speaks about the
operator's own network, and a store that names a different controller is a connection the block does not
describe — recorded as a question against the host's manifest schema rather than hidden.

## 5. Install it, approved

`-approve` is what writes the requested permissions and the events into the declaration, grants the
instance what they name, and switches it on. Without it the declaration is written switched off. The
release is named by the module path the namespace is derived from, so the path in the command is the
repository address, not the module's name.

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-0.1.0 \
    -settings /config/config.d/wled-settings.json \
    -approve
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   5 files verified against checksums.txt
  setting     message (string, default Wled Printer Status is serving.). The line GET /wled-printer-status answers with.
  setting     controller_address (string, required, write it under this instance's config block). The WLED controller to drive, as its base URL such as http://10.0.0.136, with no path and no trailing slash.
  setting     printer (string, no default). The printer to watch, by the server's device id for it or by the name an operator gave it. Empty watches the only printer the instance holds, and refuses to choose between several.
  setting     brightness (int, default 128). The brightness written to the controller once at start, 0-255. This module never changes it afterwards.
  connects to the host in the setting controller_address port 80 from the process: The module drives the WLED controller the operator names, and a WLED controller answers HTTP on its own port 80. Sends: The current status colour and progress, as a WLED state write to /json/state. No printer data, no credentials, and nothing beyond the controller's own /json endpoints.
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries view_resource, read_storage
  memory      128 MiB, the default (memory_mib)
  enabled     yes

The record is written to config/config.d/resources.json. A core is answering on :8080 and this command
cannot make it read that file again, so restart it so that it reads the change. The same install through
the API, POST /api/v1/modules, takes effect at once.
The grants are in the database that core is reading, so its next request answers by them. An event stream
already open keeps the access it was opened with until that core restarts.
```

**Installing restarts the core.** The command writes the record and the files; the running core read its
record at start and will not read it again, which is what that paragraph says. The install is finished only
after the restart in the next section.

The install copies what it needs itself: the binary goes to `config/config.d/modules/wled-printer-status/bin/`
and the declaration to `config/config.d/resources.json`. There is no bundle, so no `bundle/` directory.

## 5a. Installing over an install that is already there

**`module add` updates in place. `module remove` is not needed to replace a running module**, so nothing
here has to be uninstalled first. Proved on 2026-11-18 by replacing a live, enabled
`sink:wled-printer-status` built from an older commit with the release from `d0be1a6` — the same four
flags as a first install, pointed at the new release directory:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-d0be1a6 \
    -settings /config/config.d/wled-settings.json \
    -approve; echo "MODULE_ADD_EXIT=$?"
… same lines as §5 …
  memory      32 MiB, set by the author (memory_mib)
  new         memory 32 MiB, which the release it replaced did not ask for
  enabled     yes
MODULE_ADD_EXIT=0
```

Three things that output tells you:

- **`new`** names what changed against the release it replaced. On this run it was the budget alone; the
  declared version did not move, so the same `0.1.0` in the command is right.
- **One restart is still owed.** The command says so itself, and the instance came back `healthy` eight
  seconds after `docker restart prusa_connect`.
- **A reinstall is also how the manifest's catalogue fields reach the settings pane.** An older declaration
  carried `"summary": "One sentence saying what wled-printer-status does."` because that is what its
  manifest said; the same instance after this install carries the real one, a `title`, the `codeowner` as
  `author`, and `asked.memory_mib: 32`. Nothing rewrites those in place — they arrive with the release.

Leave the release directory alone until you are satisfied: the declaration names it as the module's
`source`, and it is the only copy of what was installed. Remove the *previous* one, though — a release
directory left behind is what a later install silently picks up.

**Third run, 2026-11-18 21:14Z, from `bd85035`.** The same four flags and the same settings file
(`controller_address` `http://10.0.0.136`, `printer` `07e893bb-b922-4ff0-9ad3-061b957400c3`, `brightness`
128), pointed at `/config/config.d/wled-release-bd85035`. The command answered `5 files verified against
checksums.txt`, `memory 32 MiB, set by the author` and `enabled yes`, with no `new` lines: the declaration
it replaced already carried every field this release declares. `docker restart prusa_connect` came back
`healthy` ten seconds later, readiness answered `serving 4 declared 4 blocked []`, and the installed
binary's `sha256` (`bc4ca32f37b0a1f817a7e252234e644e75a44e775f9a26ddc2127da4cd821389`) is the release's own
`linux_amd64` line. The release directory from `d0be1a6` was removed afterwards.

That binary carries two things the instance had never run before: the state-transition logging
(`16709f1`, `ef50466`) and the unwired `ddp` and `matrix` packages (`f220e81`). The log shows the
transition strings are in the installed binary — `grep -a "went from %s to %s"` on it finds the format —
but a transition line only appears when the printer's state word moves, so a print that is already
`PRINTING` when the core restarts produces the start lines and no transition until it ends.

**Fourth run, 2026-11-18 21:40Z, from `d141884`.** Two commits, both of the same change: `30e45a0` adds
the `segment` setting and the borrow, `7c9b825` and `d141884` are what the first run against a real
multi-segment controller taught — WLED 16.0.1 answers `o1`–`o3` and `tp` as booleans rather than numbers, so
the read of `/json/state` failed and no segment could be borrowed; and a body written into a segment without
its `n` clears the name that segment had, so the first frames left the operator's zone unnamed.

The target this time was the operator's desk light, **`CyberDesk` at `http://10.0.0.253`** — WLED 16.0.1 on
an ESP32, 48 LEDs in one run, and six named segments he uses: `Base 1` 0–4, `Back 1` 4–14, `Front 1` 14–24,
`Base 2` 24–28, `Back 2` 28–38, `Front 2` 38–48. The settings file named `"segment": 2` — `Front 1` — with
`brightness` 128 left in place and never written:

```console
$ docker exec prusa_connect cat /config/config.d/wled-settings.json
{ "message": "…", "controller_address": "http://10.0.0.253",
  "printer": "07e893bb-…", "brightness": 128, "segment": 2 }
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-d141884 \
    -settings /config/config.d/wled-settings.json -approve
  setting   segment (int, default -1). The number of the one segment to drive … 
  enabled   yes
```

What the run proved, all of it read off the device rather than off the module:

- **The borrow is said once, and it is a read.** `borrowed segment 2 "Front 1" from http://10.0.0.253:
  pixels 14-24, colour 8,255,0 0,0,0 0,0,0, effect 102, brightness 255`.
- **The controller's brightness was never written.** His strip runs at `bri` 255 and stayed 255 for the
  whole run, while the instance's `brightness` setting is 128 — a settle would have written 128. The panel
  at `10.0.0.136`, which this module settles, reads 128 for the same reason.
- **The five segments he did not name were byte-identical before and after**, comparing each `seg` entry
  as a whole: `Base 1`, `Back 1`, `Base 2`, `Back 2`, `Front 2` — bounds, rows, `col`, `fx`, `sx`, `ix`,
  `pal`, `bri` and `n` — over two reads a minute apart and a third four minutes in. `Front 1` went
  14–24 → 14–16 → 14–17 as the print moved, with `n` still `"Front 1"`.
- **The give-back works on hardware.** Three graceful stops each wrote the captured segment back and said
  so: `gave segment 1 "Back 1" back to http://10.0.0.253: pixels 4-14, colour 255,255,255 …, effect 0,
  brightness 255`, after which all six segments were byte-identical to the state captured before the run.

One thing to know when repeating this: **something else writes to that controller too.** Between two reads
`mainseg` moved and `Front 2`'s colour changed, with its `sel` flag flipping. This module's body cannot
carry `mainseg` or `sel`, and it names one segment id per body, so those changes were another client — an
open WLED app or an automation — not this module. A proof against a light somebody else also drives has to
say which writer each difference belongs to.

`10.0.0.136` was restored to the state captured for it before this work, by POSTing that document back, and
reads back with no field differing from it.

**Fifth run, 2026-11-18 22:07Z, from `c649b90`.** The desk light went back to its owner and the instance was
pointed at the panel: `controller_address` `http://10.0.0.136`, the same printer id, `brightness` 128, and
**no `segment`** in the settings — the whole controller. The release was built from `c649b90`, whose
`linux_amd64` digest is `b6f96bb0c75c5983a2a6718822b25488c77735851b87df00ee7235df64b13b54`, and that is what
the installed binary reads back. `module add` answered `5 files verified against checksums.txt`,
`memory 32 MiB, set by the author`, `enabled yes`. `docker restart prusa_connect` came back `healthy` in
twelve seconds, readiness answered `serving 4 declared 4 blocked []`, the instance `ready`, and the log:

```console
… wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128
… wled-printer-status: the controller drives 16384 LEDs
… wled-printer-status: the controller is a 256x64 panel, so a frame is drawn as a rectangle
… pid=14 ppid=1 cmd=config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64
```

The desk light, given back before the new instance started:

```console
… gave segment 2 "Front 1" back to http://10.0.0.253: pixels 14-24, colour 8,255,0 0,0,0 0,0,0,
  effect 102, brightness 255
```

All six segments read back afterwards: `Base 1`, `Back 1`, `Base 2`, `Back 2` and `Front 2` byte-identical
to the document captured before the repoint, and `Front 1` at 14–24 in `8,255,0` with `fx` 102 — the borrow's
own capture, not the green bar it was carrying at the moment of the repoint, which is the give-back doing
its job. The controller's `bri` stayed 255 and `mainseg` 5 throughout.

The panel tracked the print, and then spelled out the transition. Two pairs, taken in the same session:

```console
--- 22:08:28Z  module  "state":"PRINTING","frame":{"colour":{"r":0,"g":170,"b":0},"lit":8683,"total":16384,"reason":"progress"}
--- 22:08:28Z  panel   seg 0 start 0 stop 136 startY 0 stopY 64  col [[0,170,0]]  fx 0
                      136/256 = 53.1 %, and 8683/16384 = 53.0 %

--- 22:58:21Z  module  "state":"FINISHED","frame":{"colour":{"r":0,"g":170,"b":0},"lit":0,"total":16384,"reason":"not-a-live-job"},
                      "last_send":{"at":"2026-11-18T22:58:18.461221809Z","ok":true}
--- 22:58:21Z  panel   seg 0 start 0 stop 256 startY 0 stopY 64 len 256 grp 4 on true
                      n "FINISHED"  col [[0,170,0]]  fx 122  sx 128  ix 24  pal 0  c1 0  c2 0  c3 0
                      seg 1 on false
--- 22:58:18Z  log     the printer Hermes MK4 went from PRINTING to FINISHED
```

That is the event on the device: the word as the segment's name, the effect at 122, the grouping at 4 and
the finished green, over the whole panel, a second after the printer said `FINISHED`. A minute later the
steady frame took the light back —

```console
--- 22:59:18Z  panel   seg 0 start 0 stop 256 startY 0 stopY 64 on true col [[0,170,0]] fx 0
                      seg 1 start 253 stop 256 on false
```

— which is `last_send` at 22:59:18, sixty seconds after the event's own write. Two things a reader should
know about that second read: the word is gone from the drawing because `fx` is back to 0, and **the name
survived** — `n` still reads `FINISHED` — where on WLED 16.0.1 the desk light cleared a name from any body
written without one. The clear-the-name behaviour is firmware's, not the wire's, so nothing may depend on
it; the event writes the name last for that reason.

What is still unverified: **nobody has looked at the light.** The read-back proves the fields the word is
drawn from; whether the letters are 48 pixels tall and where `ix` 24 puts them is a question for eyes, and
WLED's websocket pixel read returned all-zero frames the one time it was tried on this panel. `grp` 4 and
`ix` 24 are this build's guess at the operator's *"big green letters"*.

A third transition arrived two minutes later — `FINISHED` to `PRINTING` at 23:00:15Z, a second job — and it
fired nothing: a print beginning is an event the operator wants and one nobody has designed, so the table
has no entry for it and the panel was given the steady waiting yellow of a job at 0 % instead. By 23:02Z
the frame read `"reason":"starting"`, which is the first time that state has been seen on a panel.

The two release directories from `bd85035` and `d141884` were removed after this install proved healthy.

**Sixth and seventh runs, 2026-11-18 23:18Z and 23:21Z, from `3dd9ce7` and then `ea3bafa`.** These two installs
are the change from *a word the firmware draws* to *a word this module draws*: a 5×7 font carried in
`internal/text`, rasterised onto the panel and written one LED at a time. `AGENTS.md` §5.4 has why, and the
short of it is that effect 122 lit only the first few columns on this panel at four different groupings.

Two runs, because the first one found a defect that only the device could show. The first is worth recording
before the second, because the failure shape is the same fragment the whole change exists to end.

**Run six — `3dd9ce7`, 23:18Z.** Built and installed the same way as the runs above, with one difference in
the build: the release was built from `git archive HEAD` rather than from the working tree, because another
writer was editing this checkout during the session — two files were restored under the session at
16:14:47 local and one was left with a torn tail at 16:15:14, and a build that reads the working tree can
pick up a file mid-write. `git archive` reads committed objects only, so what was built is what was
committed:

```console
$ docker run --rm --user $(id -u):$(id -g) \
    -e HOME=/tmp -e GOCACHE=/tmp/gocache -e GOPATH=/tmp/gopath -e CGO_ENABLED=0 \
    -v ~/prusa:/work -v /tmp/wled-release-3dd9ce7:/out -w /work/wled-printer-status \
    golang:1.26.11 sh -c 'mkdir -p /out/src && git archive HEAD | tar -x -C /out/src &&
      ln -s /work/prusa-connect /out/src/.core && cd /out/src &&
      for p in linux_amd64 linux_arm64 darwin_arm64 windows_amd64; do …; done'
exit[linux_amd64]=0  exit[linux_arm64]=0  exit[darwin_arm64]=0  exit[windows_amd64]=0
$ sha256sum -c checksums.txt
module.yaml: OK   wled-printer-status_linux_amd64: OK   … (four platforms)
```

`module add` answered `5 files verified against checksums.txt`, `memory 32 MiB, set by the author`,
`enabled yes`; the restart at **23:18:56Z** was `healthy` at **23:19:06Z** (fifteen seconds), readiness
`serving 4 declared 4 blocked []`, and the installed `linux_amd64` digest read back as
`bad378ef82…9632b`, which is the release's own line. The log said what it always says — `the controller
drives 16384 LEDs`, `the controller is a 256x64 panel`.

Then the preview, fired at **23:19:12Z**:

```console
$ curl -s -X POST localhost:8080/api/v1/modules/com.github.aux.nothingmn.wled-printer-status/preview-finished
{"colour":{"r":0,"g":170,"b":0},"controller":"http://10.0.0.136","event":"FINISHED","holds_seconds":60,"scale":5}
$ curl -s http://10.0.0.136/json/state | …        # 23:19:14Z
seg 0 start 0 stop 256 rows 0..64 on true  fx 0  n 'FINISHED'  col [0,0,0]
seg 1 start 28 stop 256 rows 0..64 on true  fx 0  n None        col [0,0,0]
```

**Segment 1 was still on, over columns 28 to 256, in black — drawn on top of the word.** The event's
establishing body gave segment 0 the whole panel and left the frame's remainder where it was; a panel draws
its segments in order, so most of the word was under a black band and what was left was a fragment at the
left. Exactly the fragment that started this work, arrived at from the other direction.

**Run seven — `ea3bafa`, 23:21Z.** The body now switches segment 1 off as well, as the steady frame's
"everything filled" edge already did, and the test pins both segments in the first request. Same build, same
`module add` arguments, release `/config/config.d/wled-release-ea3bafa`; restart at **23:21:03Z**, `healthy`
at **23:21:14Z**, readiness `serving 4 declared 4 blocked []`, installed digest `9375e0b6dd…90cc2`.

The preview, fired at **23:21:17Z** — one event, sixty seconds, and this is the read-back either side of it:

```console
$ curl -s -X POST …/preview-finished            # PREVIEW_FIRED_AT 2026-11-18T23:21:17Z
 HTTP=202 {"event":"FINISHED","controller":"http://10.0.0.136","colour":{"r":0,"g":170,"b":0},"scale":5,"holds_seconds":60}

$ curl -s http://10.0.0.136/json/state          # 23:21:19Z, inside the hold
seg 0  start 0  stop 256  rows 0..64  on true   fx 0  n 'FINISHED'  col [0,0,0]
seg 1  start 33 stop 256  rows 0..64  on FALSE  fx 0  n None        col [0,0,0]

$ …  /status                                    # 23:21:19Z
"last_send":{"at":"2026-11-18T23:21:17.462501271Z","ok":true}   printer PRINTING, frame progress 2129/16384

$ curl -s http://10.0.0.136/json/state          # 23:22:32Z, after the hold
seg 0  start 0  stop 36   on true   n None  col [0,170,0]
seg 1  start 36 stop 256  on true   n None  col [0,0,0]
"last_send":{"at":"2026-11-18T23:22:17.463009126Z","ok":true}   frame progress 2293/16384
```

Three things that read-back proves and one it cannot. The event went out in **one** painting and the module
recorded it as taken; it held for **60.0 s** — the write that ended it is 23:22:17.463Z against the event's
23:21:17.462Z — and the frame that took the light back is the running print's progress bar, 36 of 256
columns at 2293/16384 = 14.0 %, which is the printer's own number a second earlier. What it cannot prove is
the letters: **this firmware's `/json/state` carries no `i` array at all** — the segment keys on
`14.7.0-mdev` are `bri c1 c2 c3 cct col frz fx grp id ix len m12 mY mi n o1 o2 o3 of on pal rY rev sel set si
spc start startY stop stopY sx tp` — so a per-pixel read-back is not available here, and the geometry plus
the segment's name is the whole of what the device will say about the word. The letters themselves are the
operator's to look at, which is what the preview route is for.

Neither of the two earlier release directories (`c649b90`, `3dd9ce7`) was removed: they are still the
declared source of an install until this one is signed off, and a directory removed mid-run leaves the
declaration pointing at nothing.

**Eighth run, 2026-11-18 23:41Z, from `16aaf8b`.** The change from *a word written as a JSON per-LED array*
to *a word pushed as pixels over DDP*, because this firmware accepts the array and draws none of it —
`AGENTS.md` §5.4 has the four measurements, and the operator looked twice at a blank panel. Built from
`git archive HEAD` for the reason run six gives, release `/config/config.d/wled-release-16aaf8b`, whose
`linux_amd64` digest is `737651e6b3c167c8ea6dbf9799889bc07864e7d3d7bded30146080e95a782b3b` and is what the
installed binary reads back.

The install answered `5 files verified against checksums.txt`, `memory 32 MiB, set by the author`,
`enabled yes`, and — new — **two egress lines**, because the module now declares the second connection it
makes to the same box:

```console
  connects to the host in the setting controller_address port 80 from the process: … the body that gives
  the panel its geometry and the word as the segment's name. …
  connects to the host in the setting controller_address port 4048 from the process: The word a finished
  print shows is pixels this module draws, and a WLED controller takes pixels over DDP — raw UDP datagrams
  to port 4048 … Raw colour bytes only — no printer data, no credentials, no document.
```

`docker restart prusa_connect` at **23:41:41Z** was `healthy` at **23:41:48Z** (seven seconds), readiness
answered `serving 4 declared 4 blocked []`, the process was `pid=32 ppid=1`, and the log said what it
always says plus nothing new: `the controller drives 16384 LEDs`, `the controller is a 256x64 panel`.

**What was measured before the preview, from inside the module's own container.** A single datagram with a
ten-byte DDP header, written from `docker exec prusa_connect bash` to `/dev/udp/10.0.0.136/4048`, turned
`/json/info`'s `live` from `false` to `true`.

```console
$ curl -s http://10.0.0.136/json/info | jq -c '{live}'                      # 23:36Z
{"live":false}
$ docker exec prusa_connect bash -c 'printf "@\x00\x0b\x01\x00\x00\x00\x00\x00\x03\xc3\xbf\x00\xc3\xbf"     > /dev/udp/10.0.0.136/4048'
$ curl -s http://10.0.0.136/json/info | jq -c '{live}'
{"live":true}
```

From the host, with a full 35-datagram frame: `live=true` 0.3 s after the frame and `live=false` 3.3 s
after it with nothing sent. And **a JSON state write does not end live mode** — a write sent while live
left `live` true, and it went false on the timeout ~2.5 s later. That is why the module writes the steady
frame first and reads the controller afterwards.

**The preview, fired twice.** First at **23:42:01Z**, and the read-back half a second later:

```console
$ curl -s -X POST …/preview-finished        # 23:42:01Z
 HTTP=202 {"colour":{"r":0,"g":170,"b":0},"controller":"http://10.0.0.136","event":"FINISHED","holds_seconds":60,"scale":5}
$ curl -s http://10.0.0.136/json/info       # 23:42:02Z   live=True
$ curl -s http://10.0.0.136/json/state      # 23:42:02Z
seg0 0..256 rows 0..64 on=True fx=0 n='FINISHED' col=[[0,0,0]…]
seg1 84..256 rows 0..64 on=False
```

Second at **23:43:34Z**, sampled every two seconds for the whole hold, which pins both ends:

```console
fired   23:43:34Z  202     last_send=23:43:34.688   (the establishing body and the frame's first push)
23:43:36Z … 23:44:34Z  live=True  seg0 0..256 n='FINISHED'   (thirty consecutive samples)
23:44:34Z  live=True   last_send=23:44:34.689              (the frame that ends the hold)
23:44:36Z  live=False  seg0 0..92 on=True n=''             (the light is back on its own segments)
23:44:37.499Z  the module's log:
  the "FINISHED" word is off the panel and http://10.0.0.136 reports live=false: the light is back on
  its own segments
```

**60.001 s** from the event's own write to the frame that took the light back, `live` true for every sample
in between and false at the first sample after, and one line in the log rather than one a second. Across
both previews: no `not updated` line, no failed write, and the steady frame took the light back both
times — `seg0 start 0 stop 92` at 23:44:36Z and, a minute later, `seg0 0..95` against the module's own
`"frame":{"lit":6062,"total":16384,"reason":"progress"}`, which is 6062/16384 × 256 = 94.7, so 95
columns. The progress bar is exactly what it was before this change.

What this does **not** prove is the letters. `live=true` says the controller took the pixels into the
buffer it draws; nothing on this firmware reports individual colours, so whether the word appears, is the
right size, sits in the right place, and whether this panel's wiring maps row-major the way the frame
assumes, are all questions for a person looking at the light. **Nobody has looked yet.**

**Ninth run, 2026-11-19 00:01Z, from `5c42026`.** The change from *a binding is four settings* to *a
binding is one line of a list*, and the routes an editor would call. Built from `git archive HEAD` for the
reason run six gives, release `/config/config.d/wled-release-5c42026`, whose `linux_amd64` digest is
`d89c63fdd167ccde7cce397838c5be74f1129a8571bf0d6f40ef69f8c4a50832`.

The settings file was **not changed**: `controller_address` `http://10.0.0.136`, the printer id, brightness
128, no `segment`. This run's question was whether a release that can carry several printers still runs
one, from the settings an instance already has — and it does, in the same words as every run before it.
That setting is no longer required in the manifest, so the install now prints `(string, no default)` for
it and a sixth line for the list:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-5c42026 \
    -settings /config/config.d/wled-settings.json -approve
  checksums   5 files verified against checksums.txt
  setting     controller_address (string, no default). The one WLED controller to drive when `bindings` is empty, as its base URL …
  setting     bindings (list, default []). The printers this module shows, one line each, written as a JSON list of objects with a printer key and a controller key. …
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
$ docker restart prusa_connect        # 00:01:33Z
prusa_connect                          # healthy at 00:01:40Z — seven seconds
$ curl -s localhost:8080/api/v1/readiness
{"app":"served","discovery":"announcing","ready":true,"serving":4,"declared":4,"blocked":[],…}
```

The module came back as `pid=30` and said what it always says:

```console
… wled-printer-status 0.1.0 is serving on stdio as pid 30
… wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128
… wled-printer-status: the controller drives 16384 LEDs
… wled-printer-status: the controller is a 256x64 panel, so a frame is drawn as a rectangle
```

**What the new routes answer on the live instance.** Every read below is the module's own, taken through
the host's mount at `.../modules/com.github.aux.nothingmn.wled-printer-status/`:

```console
$ curl -s …/bindings
{"bindings":[{"id":"07e893bb-…","position":1,"printer":"07e893bb-…","printer_name":"Hermes MK4",
 "controller":"http://10.0.0.136","segment":-1,"whole":true,"brightness":128}],"count":1,
 "source":"controller_address, printer, brightness and segment: the four settings that came before bindings",
 "persisted":false}
$ curl -s …/printers
{"count":1,"total":1,"printers":[{"id":"07e893bb-…","name":"Hermes MK4","model":"MK4","connected":true,
 "bound":{"controller":"http://10.0.0.136","segment":-1,"whole":true}}]}
$ curl -s …/controllers
{"controllers":[{"name":"10.0.0.136","address":"http://10.0.0.136","key":"http://10.0.0.136",
 "whole":"07e893bb-…","segments":[],"printers":["07e893bb-…"]}],"count":1,"segments_known":false}
```

**The refusals, on the live instance.** Four requests that must change nothing, each answered by a code:

```console
POST /bindings {"printer":"07e893bb-…","controller":"http://10.0.0.136"}
  409 BINDING_REFUSED  "printer 07e893bb-… is already shown by a binding: one printer is shown by one
                        binding, so change that one with PUT /bindings/07e893bb-…"
POST /bindings {"printer":"Ghost","controller":"http://10.0.0.136"}
  409 BINDING_REFUSED  "no printer in this instance is called \"Ghost\""
POST /bindings {"printer":"07e893bb-…","controler":"http://10.0.0.136"}      # a misspelt key
  400 BINDING_BODY_INVALID  "the body is not one binding: json: unknown field \"controler\" …"
PUT /bindings/nope {"controller":"http://10.0.0.136"}
  404 BINDING_NOT_FOUND  {"params":{"printer":"nope"}, …}
```

**A change reaching the writer without a restart.** The one binding was written back unchanged —
`PUT /bindings/07e893bb-…` with the controller, segment -1 and brightness 128 it already had — because a
change that altered where the panel draws would have been a change to what the operator is looking at:

```console
$ date -u; curl -s -X PUT …/bindings/07e893bb-… -d '{"controller":"http://10.0.0.136","segment":-1,"brightness":128}'
00:01:56Z
 HTTP=200 {"applied":true,…,"persisted":false,"note":"This took effect now: the writer was stopped and
 started again on the new set. It is not saved. …"}
$ docker logs --since 60s prusa_connect | grep "watching printer"
00:01:36.423Z  watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128   ← the start
00:01:56.250Z  watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128   ← the PUT
$ docker exec prusa_connect sh -c 'tr -c "[:print:]" " " < /proc/30/cmdline'
config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64                 ← same pid
$ curl -s …/status
… "last_send":{"at":"2026-11-19T00:01:57.269823185Z","ok":true} …
$ curl -s …/bindings | jq -r .source
a change made through this module's own routes, which the settings do not carry
```

Twenty seconds after the start, the watch was stopped and started again inside the same process, and the
panel took the same frame a second later. `source` is what says the set in force is no longer the one the
settings file carries — which is also the thing a restart undoes.

**What this run does not prove.** Two printers on two controllers, because this instance holds one printer
and the second controller belongs to the desk light that must not be written to. The `bindings` list is
proven by the host's own manifest parser accepting it (`manifest.Parse` answered `ACCEPTED kind=sink
version=0.1.0 options=6 egress=2` with `bindings type=list default="[]"`) and by the tests in the root
package; getting it onto a live instance costs one `module add` and one restart, which this run did not
spend twice. And **nobody has looked at the panel** — this change does not draw anything differently, and
the frame it reports is the frame the run before it reported.

**Tenth run, 2026-11-19 00:25Z, from `1ecdf9c`.** The change from *a brightness written once* to *a
brightness that follows the time of day*, judged in a zone the operator names. Built from `git archive
HEAD` for the reason run six gives; release `/config/config.d/wled-release-1ecdf9c`, whose `linux_amd64`
digest is `dcbd2ef7757cb61150e3f063c885dff530f6a0a57f76998be3fab4b6ad543357` and is what the installed binary
reads back.

`ui/` is unchanged between the release that last carried a bundle (`e8bc059`) and this commit — the only
difference between the two trees is `.github/workflows/ci.yml` — so the browser half in this release is the
bundle that release installed, carried over rather than rebuilt, and it is listed in `checksums.txt` like
every other file. `module add` answered `10 files verified against checksums.txt` and printed the two new
settings among the six it now lists.

**The refusal came first, and on the instance rather than in a test.** The release was installed once with a
misspelt zone — `"timezone": "America/Denverr"`, everything else as below — and the core restarted. The module
printed its handshake line, was asked to configure, and refused. Nothing was written to the panel: the
refusal happens in `plugin.configure`, before a writer exists.

```console
00:25:15.576Z  wled-printer-status 0.1.0 is serving on stdio as pid 15
00:25:15.584Z  WARN resource failed to start  attempt=1 class=permanent
  error="core.internal/RESOURCE_PLUGIN_SETTINGS: the module refused the settings it was given: wirerpc:
  -32603: timezone is \"America/Denverr\", which is not a zone this build can load: write an IANA name such
  as America/Denver, because the schedule is judged in the zone you name and not in this process's own
  clock (unknown time zone America/Denverr)"
00:25:15.584Z  resource state changed  state=failed result=start-error serving=false attempt=1
00:25:16.168Z  readiness ready=true serving=3 declared=4 … sink:wled-printer-status=failed/optional
```

`class=permanent` is the useful half: the core does not retry this, so a misspelt zone is one failed start and
a sentence, not a loop. The rest of the instance stayed `ready` throughout (`serving 3 declared 4` with this
one instance `failed`), which is what an optional instance refusing its own settings should look like.

**Then the settings it should have had.** A schema-valid schedule that does nothing, written on purpose: a
window that covers the whole day at the brightness already in force, so the panel is not changed while the
unverified word on it is still waiting for the operator's eyes.

```console
$ docker exec prusa_connect cat /config/config.d/wled-settings.json
{
  "message": "Wled Printer Status is serving.",
  "controller_address": "http://10.0.0.136",
  "printer": "07e893bb-b922-4ff0-9ad3-061b957400c3",
  "brightness": 128,
  "brightness_schedule": [
    {"from": "00:00", "to": "23:59", "brightness": 128}
  ],
  "timezone": "America/Denver"
}
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-1ecdf9c \
    -settings /config/config.d/wled-settings.json -approve
  checksums   10 files verified against checksums.txt
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
```

`docker restart prusa_connect` at **00:25:44Z** was `healthy` at **00:25:44Z + 25 s**, readiness answered
`serving 4 declared 4 blocked []` with this instance `ready`, and the log named the zone — both the line the
watch prints and the line the brightness write prints:

```console
00:25:46.436Z  watching printer 07e893bb-… and driving http://10.0.0.136 at the brightness of
               brightness_schedule judged in America/Denver, with 128 standing wherever no window covers
               the moment
00:25:46.449Z  the light's brightness is 128, the 00:00-23:59 window of America/Denver, where it is 17:25 MST
00:25:47.450Z  the controller drives 16384 LEDs
00:25:47.450Z  the controller is a 256x64 panel, so a frame is drawn as a rectangle
```

`17:25 MST` against a container clock at `00:25Z` is the whole point of the change in one line: the window was
read in the operator's zone, and the log says which clock it read. A build reading the process's clock would
have printed something else here, and the test that catches that is
`TestAScheduleIsJudgedInItsZoneAndNotInTheContainersClock`.

The panel, read straight after, unchanged and still tracking the print that was running:

```console
$ curl -s http://10.0.0.136/json/state            # 00:26Z
bri 128  on true  mainseg 0
seg0 start 0 stop 202 rows 0..64  col [[0,170,0],[0,0,0],[0,0,0]]  n None  fx 0
seg1 start 202  on true
$ curl -s …/status
"frame":{"colour":{"r":0,"g":170,"b":0},"lit":12943,"total":16384,"reason":"progress"},
"last_send":{"at":"2026-11-19T00:25:47.450858004Z","ok":true}
```

12943/16384 × 256 = 202.2, so 202 columns: the progress bar is the printer's own number, and `bri` is the
128 the fixed setting already had — the schedule wrote the value that was already there, which is what a
do-nothing schedule is for. The installed `linux_amd64` digest read back as the release's own line, above.

**What this run does not prove.** A window's *edge* moving a live panel's brightness. The schedule installed
covers the whole day at the value in force, so no edge was crossed and no second brightness write was made;
that path is proved by the tests with an injected clock and by nothing on this device. It was written that
way on purpose: the `FINISHED` word on this panel is still unverified, nobody has looked at it, and the
brightness is not the thing to change underneath an experiment that only the operator's eyes can settle. The
desk light at `10.0.0.253` was not written to, no preview was fired, and no pixels were pushed.

**Eleventh run, 2026-11-19 00:39Z, from `c817859`.** The change that clears the word's name when its hold
ends, and the removal of the per-LED JSON call (`Paint`) that this firmware accepts and draws nothing of.
Built from `git archive HEAD` for the reason run six gives; release `/config/config.d/wled-release-c817859`,
whose `linux_amd64` digest is `22a137ff9e6ccdd91fe123acca0c6a374335c901529084ef9a7437bdfa54f166` and is what
the installed binary reads back.

`ui/` is unchanged between `e8bc059` and this commit, so the bundle was carried over from the release it was
last built into and is listed in `checksums.txt` with everything else: ten files, which `module add` counted
back. The settings file was **not** touched — a do-nothing whole-day window at 128 in `America/Denver` — so
the panel's brightness is where the tenth run left it. The install printed the eight settings and the two
egress lines (port 80, and port 4048 for the pixels), said `memory 32 MiB, set by the author`, `enabled yes`,
and `MODULE_ADD_EXIT=0`.

```console
$ docker restart prusa_connect        # 00:39:33Z
$ docker ps --format "{{.Names}}\t{{.Status}}" | grep prusa_connect
prusa_connect     Up 27 seconds (healthy)      # and still healthy at two minutes
prusa_connect_db  Up 25 hours (healthy)
$ curl -s localhost:8080/api/v1/readiness
{"ready":true,"serving":4,"declared":4,"blocked":[],…}    # this instance ready
… wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at the brightness of
                       brightness_schedule judged in America/Denver, with 128 standing wherever no window covers
… wled-printer-status: the light's brightness is 128, the 00:00-23:59 window of America/Denver, where it is 17:39 MST
… wled-printer-status: the controller drives 16384 LEDs
… wled-printer-status: the controller is a 256x64 panel, so a frame is drawn as a rectangle
```

**The name, proved on the device rather than in a test.** The debt this run closes was a `FINISHED` name that
outlived its own event, because this firmware keeps a segment's name through a body that does not mention
`"n"`. A preview could not be fired to make one — the operator's word experiment is unverified and must be
left exactly as it was — so the leftover state was reproduced directly, with a body that carries the name
and nothing else, and the module's ordinary write was watched clearing it:

```console
$ curl -s -X POST -H 'Content-Type: application/json' -d '{"seg":[{"id":0,"n":"FINISHED"}]}' \
    http://10.0.0.136/json/state                    # 00:40:07.997Z
{"success":true}
$ curl -s http://10.0.0.136/json/state              # 00:40:08Z
seg 0  start 0  stop 236  rows 0..64  on true  fx 0  n 'FINISHED'  col [0,170,0]
                                                    # 00:40:49Z — no request from anyone but the module
seg 0  start 0  stop 238  rows 0..64  on true  fx 0  n None        col [0,170,0]
seg 1  start 238 stop 256            on true          n None        col [0,0,0]
$ curl -s …/status                                  # 00:40:54Z
… "frame":{"colour":{"r":0,"g":170,"b":0},"lit":15237,"total":16384,"reason":"progress"},
  "last_send":{"at":"2026-11-19T00:40:48.992686417Z","ok":true}
```

The write that cleared the name is the write the progress bar was making anyway — `last_send` is
`00:40:48.993Z`, the read a second later shows the bar two columns further on and no name, and nothing was
sent to make the clear happen. `bri` reads 128 throughout, so the brightness the tenth run settled is
untouched.

**What this run does not prove.** That a letter is lit. No preview was fired and no datagram was pushed: the
word itself is still exactly as the operator left it, unlooked at, and `AGENTS.md` §8 says so. What is proved
here is the hand-back's other half — the name does not survive the event on this firmware, and clearing it
costs no request.

**Twelfth run, 2026-11-19 01:34Z, from `87fb786`.** The change that stops a finished panel
flapping into the stale red while its printer cools, and the nine tests behind it. Built from
`git archive HEAD` for the reason run six gives; release `/config/config.d/wled-release-87fb786`,
whose `linux_amd64` digest is
`c477de39ad7eae516c37ce785d40e78bf9f087ae545080d2565e0f69014a65f4` and is what the installed binary
reads back. `ui/` is unchanged between `e8bc059` and this commit (`git diff --stat e8bc059..HEAD --
ui/` is empty), so the browser half is the bundle that release installed, carried over rather than
rebuilt, and it is listed in `checksums.txt` like every other file: ten files, which `module add`
counted back. The settings file was not touched.

```console
$ docker exec -u 10001 prusa_connect sh -c \
    "cd /config/config.d/wled-release-87fb786 && sha256sum -c checksums.txt"
module.yaml: OK   README.md: OK   CHANGELOG.md: OK   LICENSE: OK
ui/index.js: OK   ui/locales/en.json: OK
wled-printer-status_linux_amd64: OK  … (four platforms)
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-87fb786 \
    -settings /config/config.d/wled-settings.json -approve
  checksums   10 files verified against checksums.txt
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
$ docker restart prusa_connect        # 01:34:42Z
prusa_connect                         # Up 20 seconds (healthy) at 01:35:03Z
$ curl -s localhost:8080/api/v1/readiness
{"ready":true,"serving":4,"declared":4,"blocked":[],…}   # 01:34:45.890Z
… the module's files are serving … draws=true
… watching printer 07e893bb-… and driving http://10.0.0.136 at the brightness of brightness_schedule …
… the light's brightness is 128, the 00:00-23:59 window of America/Denver, where it is 18:34 MST
… the controller drives 16384 LEDs
… the controller is a 256x64 panel, so a frame is drawn as a rectangle
```

**What it was there to fix, and what the old build was doing.** The MK4 had finished its print and
its bed was still cooling, so a value moved every minute or two, which restarted the change clock;
30 s later the reading was stale again, and every one of those dips was painted as a light that had
lost contact. The log from the build this one replaced, and `/status` read a minute later:

```console
01:06:59Z  the reading from the printer Hermes MK4 is live again
01:07:38Z  the reading from the printer Hermes MK4 is stale
01:08:55Z  the reading from the printer Hermes MK4 is live again
01:10:23Z  the reading from the printer Hermes MK4 is stale
… and so on through 01:27:56Z …
$ curl -s …/status                              # 01:29:35Z
"state":"FINISHED", "age_seconds":128.317, "stale":true,
"frame":{"colour":{"r":70,"g":0,"b":0},"lit":0,"total":16384,"reason":"stale"}
```

**The same printer, after the restart, read on both sides of one of those former flaps.** The tree
moved for the last time at `01:37:29.135Z`; the reading crossed the 30 s horizon at about
`01:38:00Z`, which is the moment the old build painted `70,0,0`:

```console
01:37:51Z  /status  FINISHED  age=22.0     stale=false  frame 0,170,0  lit 0/16384  not-a-live-job
01:38:00Z            the reading ages past 30 s — the old build's dip into the stale red
01:38:16Z  /status  FINISHED  age=47.0     stale=true   frame 0,170,0  lit 0/16384  not-a-live-job
01:40:31Z  /status  FINISHED  age=181.999  stale=true   frame 0,170,0  lit 0/16384  not-a-live-job
```

And the panel's own answer, read at `01:40:31Z` while the reading was 182 s stale — not the
module's claim about it:

```console
$ curl -s http://10.0.0.136/json/state            # 01:40:31Z
bri 128  on true  mainseg 0
seg0 start 0 stop 256 on true col [0,170,0] n None fx 0
seg1 start 253 stop 256 on false
$ … /status  "last_send":{"at":"2026-11-19T01:39:45.227585555Z","ok":true}
```

Segment 0 covers columns 0–256 in `[0,170,0]` — the whole panel in the finished green — and the
write that put it there was the heartbeat repaint at `01:39:45.228Z`, while the reading was already
stale. From `01:38:00Z` to the last sample the reading did not recover, and the light did not move.

**The log said it once.** Between the restart and `01:40:31Z` the reading entered staleness at
`01:35:16Z`, came back three times as the bed moved, and entered it again at about `01:38:00Z`;
one line exists for all of that, and no `live again` line at all:

```console
$ docker logs prusa_connect 2>&1 | grep -a "the reading from the printer Hermes MK4"
01:35:16.133Z  the reading from the printer Hermes MK4 is stale
```

**Read again forty-six minutes later, at `02:26:04Z`, from the same recording.** The tree had moved at
`02:23:57.591Z` — the change clock the age is measured from — so the reading had come back at that
moment and aged past the 30 s horizon again since. The log had still written nothing for it:

```console
$ curl -s …/status                                  # 02:26:04Z
"state":"FINISHED", "age_seconds":126.543, "stale":true,
"frame":{"colour":{"r":0,"g":170,"b":0},"lit":0,"total":16384,"reason":"not-a-live-job"},
"last_send":{"at":"2026-11-19T02:25:45.969Z","ok":true}
$ curl -s http://10.0.0.136/json/state              # 02:26:04Z
bri 128  on true  mainseg 0
seg0 start 0 stop 256 startY 0 stopY 64 col [0,170,0] fx 0 frz true
$ docker logs prusa_connect 2>&1 | grep -a "the reading from the printer Hermes MK4" | wc -l
27          # 26 of them from the build this one replaced, the last line at 01:35:16.133Z
$ docker logs prusa_connect 2>&1 | grep -ac "live again"
13          # the latest at 01:32:26.992Z, before this build was installed
```

So the green held on the panel for the whole of that window, and a silence that had come and gone at
least once cost no line — what the two-minute samples above could only begin to show. The panel's own
JSON is the controller's account of what it holds, not a person's look at the light, and it does not
change the verdict on the word.

**What this run does not prove.** The live case — no print was started to put a *printing* job's
reading into staleness, so that half of the rule is proved by
`TestALiveJobIsStillDowngradedBySilence` and the tests beside it and not by this device. The word on
the panel is still unlooked at: no preview was fired, no DDP frame pushed, and `10.0.0.253` was not
written to.

**Thirteenth run, 2026-11-19 05:23Z, from `ea47a1b`.** The change that makes one look at the panel
enough: `POST /preview-pattern` draws one of three diagnostic pictures — `solid`, `border`, `quarters` —
over the same writer, establishing body, once-a-second DDP repeat and hand-back the finished word uses,
and both preview routes take `hold` in whole seconds (default 60, ceiling 300, refused past it by name).
Built from `git archive HEAD` for the reason run six gives; release
`/config/config.d/wled-release-ea47a1b`, whose `linux_amd64` digest is
`a3a9f6e01143a2e007ea8f8fad6b37ad5afb1daf617d42ed5c16d70a66b36d38` and is what the installed binary
reads back. `ui/` is unchanged between `e8bc059` and this commit, so the bundle was carried over from the
release it was last built into: `ui/index.js` and `ui/locales/en.json` are the same two digests run twelve
installed, and `module.yaml`'s digest is unchanged too — this change touches no setting. Ten files, which
`module add` counted back. The settings file was **not** touched.

```console
$ docker exec -u 10001 prusa_connect sh -c \
    "cd /config/config.d/wled-release-ea47a1b && sha256sum -c checksums.txt"
module.yaml: OK   README.md: OK   CHANGELOG.md: OK   LICENSE: OK
ui/index.js: OK   ui/locales/en.json: OK
wled-printer-status_linux_amd64: OK  … (four platforms)
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-ea47a1b \
    -settings /config/config.d/wled-settings.json -approve
  checksums   10 files verified against checksums.txt
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
$ docker restart prusa_connect        # 05:23:12Z
prusa_connect                         # Up 20 seconds (healthy) at 05:23:34Z
$ curl -s localhost:8080/api/v1/readiness
{"ready":true,"serving":4,"declared":4,"blocked":[],…}   # 05:23:36Z
… the module's OpenAPI document is served … paths=9        # eight before this release
… watching printer 07e893bb-… and driving http://10.0.0.136 at the brightness of brightness_schedule …
… the controller drives 16384 LEDs
… the controller is a 256x64 panel, so a frame is drawn as a rectangle
```

**The three pictures, fired once each with `hold=15` and read on both sides.** The panel was holding the
steady finished green and `live:false` before the first one; every firing was followed by a read of
`/json/info` once a second for twenty seconds, and by a read of `/json/state` five seconds in, while the
picture was up. `10.0.0.253` was not touched. Nothing here says a pixel was drawn: `/json/info`'s `live`
is the only thing this firmware reports about a pushed frame, and it says the controller took the
datagrams into the buffer it draws instead of its segments.

```console
$ curl -s http://10.0.0.136/json/info | grep -o '"live":[a-z]*'
"live":false                                  # 05:23:44, before anything
$ curl -s -X POST …/preview-pattern?pattern=solid&hold=15
{"answers":"does DDP draw at all: …","controller":"http://10.0.0.136","holds_seconds":15,"pattern":"solid"}
05:23:45 … 05:24:00  "live":true              # sixteen samples, one a second
05:24:01 … 05:24:05  "live":false             # seventeen seconds after the fire

$ curl -s -X POST …/preview-pattern?pattern=border&hold=15   # 05:24:17
05:24:18 … 05:24:33  "live":true
05:24:34 … 05:24:39  "live":false
$ curl -s http://10.0.0.136/json/state        # 05:24:22, five seconds in
seg0 start 0 stop 256 rows 0..64 on true  n 'border'

$ curl -s -X POST …/preview-pattern?pattern=quarters&hold=15 # 05:24:41
05:24:42 … 05:24:58  "live":true
05:24:59 … 05:25:02  "live":false
$ curl -s http://10.0.0.136/json/state        # 05:24:47, five seconds in
seg0 start 0 stop 256 rows 0..64 on true  n 'quarters'
```

Each hold ran the fifteen seconds it was given and no longer, and the hand-back was said once per
firing — `the picture is off the panel and http://10.0.0.136 reports live=false: the light is back on
its own segments` (the first at `05:24:02.236Z`) — because the line names "the picture" and not the word
now that a pattern holds the panel through the same path.

**The refusals, on the live instance rather than in a test.**

```console
$ curl -s -o /dev/null -w "%{http_code}\n" -X POST …/preview-pattern?pattern=quaters
400
{"code":"…/PREVIEW_PATTERN_UNKNOWN","title":"This module draws no diagnostic pattern of that name",
 "detail":"this module draws no pattern of that name: \"quaters\" is not one of them: this module draws
            solid, border and quarters","params":{"pattern":"quaters"},"status":400}
$ curl -s -X POST …/preview-pattern?pattern=solid&hold=301
{"code":"…/PREVIEW_HOLD_OUT_OF_RANGE","detail":"… 301 seconds is outside it; it defaults to 60 and may
  not exceed 300","params":{"hold":"301"},"status":400}
$ curl -s -X POST …/preview-finished?hold=abc
{"code":"…/PREVIEW_HOLD_OUT_OF_RANGE","detail":"… \"abc\" is not a whole number of seconds; it defaults
  to 60 and may not exceed 300","status":400}
```

Nothing was fired by any of the three, and the steady frame was untouched: the panel read back at
`05:25:12Z` exactly as it had at `05:23:44Z` — `on true`, `bri 128`, `mainseg 0`, seg0 `start 0 stop 256`
rows `0..64` `on` `col [0,170,0]` `fx 0` `frz true` and no name on it, seg1 `253..256` off, `live:false`.
The release directory for `87fb786` was **left in place**, against the usual practice of removing the one
an install replaced: the operator's own look at the panel is tomorrow and a release that is known to run
is worth more overnight than a tidy volume.

**What this run does not prove.** That a pixel of any of the three pictures was drawn, or that the
letters of the word are. The word itself was **not** fired: `preview-finished` without a `hold` still
holds for its own minute by the tests behind it, and putting it up here would have spent the operator's
experiment. What is proved is that the routes answer, that the frames leave, that the controller takes
each one into realtime for the hold asked for, and that the light comes back to the picture it was
holding. `AGENTS.md` §8 says the rest.

**Fourteenth run, 2026-11-19 05:51Z, from `8b67c7e`.** The change from *a panel filled with the state
colour* to *a composed picture*, and the setting that arranges it: a twelve-row bar at the bottom of the
panel, the percentage in digits, and the job's own name on the other half of a fifteen-second rotation —
`POST /preview-frame` draws exactly what a printing panel draws, from the same function. Built from
`git archive HEAD` for the reason run six gives, into a build tree of its own under `/tmp` with `.core`
pointed at the mounted core checkout, because the release directory is checksummed and must carry ten files
and nothing else. Release `/config/config.d/wled-release-8b67c7e`; its `linux_amd64` digest is
`967bdf068d37f143d9d9fadadf915727c3202df1ea9924930e189adf72fe5318` and is what the installed binary reads
back.

`ui/` was carried from `wled-release-ui-e8bc059` as in the runs before this one, since the bundle is built
outside this repository. `module add` answered `10 files verified against checksums.txt`,
`memory 32 MiB, set by the author`, `enabled yes`, and printed **nine** settings, the new one among them:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.1.0 \
    -from /config/config.d/wled-release-8b67c7e \
    -settings /config/config.d/wled-settings.json -approve
  setting     layout (object, default {}). The arrangement of a panel, as one JSON object with the keys
              bar, bar_band, bar_rows, percent, name, remaining and rotate_seconds. …
  checksums   10 files verified against checksums.txt
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
```

The settings file was **not** changed: it carries no `layout` key, which is the case this release had to
work for an existing install. `docker restart prusa_connect` at **05:51:10Z** was `healthy` twelve seconds
later, readiness answered `serving 4 declared 4 blocked []` with this instance `ready`, and the OpenAPI
document reported **paths=10** — nine before this release:

```console
… wled-printer-status 0.1.0 is serving on stdio as pid 23
… the module's OpenAPI document is served … paths=10
… the module's files are serving … draws=true
… watching printer 07e893bb-… and driving http://10.0.0.136 at the brightness of brightness_schedule …
… the light's brightness is 128, the 00:00-23:59 window of America/Denver, where it is 22:51 MST
… the controller drives 16384 LEDs
… the controller is a 256x64 panel, so a frame is drawn as a rectangle
```

**The new picture was on the panel before any preview was fired**, because the printer was printing. Read at
**05:51:32Z**, twenty seconds after the start:

```console
$ curl -s …/status
"frame":{"colour":{"r":0,"g":170,"b":0},"lit":983,"total":16384,"percent":6,
         "name":"5_1_0.4n_0.2mm_PLA_MK4IS_1h52m.gcode","reason":"progress"},
"last_send":{"at":"2026-11-19T05:51:13.3222857Z","ok":true}
$ curl -s http://10.0.0.136/json/info   →  live true
$ curl -s http://10.0.0.136/json/state
seg 0  start 0 stop 256  rows 0..64  on true   fx 0  n None  col [[0,0,0],…]
seg 1  start 15 stop 256 rows 0..64  on false  fx 0  n None  col [[0,0,0],…]
```

That is the composed establishing body, exactly as designed: segment 0 the whole panel in the background
colour with its name **cleared**, segment 1 switched off, and `live: true` because the pixels are on their
way over DDP. `last_send` is the one JSON write that put the body there; `percent` and `name` are the two
facts the picture is composed from, on the route for the first time.

**`preview-frame`, fired twice.** The first at `percent=41&name=MK4IS&hold=120`, the second at
`percent=100&hold=120` — three digits and no name, which is the other half of the same question:

```console
$ date -u +"BEFORE %H:%M:%SZ"          # 05:51:41Z   live=true before the fire
$ curl -s -X POST "…/preview-frame?percent=41&name=MK4IS&hold=120"      # FIRED 05:51:41Z
{"controller":"http://10.0.0.136","halves":["41%","MK4IS"],"holds_seconds":120,
 "layout":{"bar":true,"bar_band":"bottom","bar_rows":12,"percent":true,"name":true,
           "rotate_seconds":15},
 "name":"MK4IS","percent":41,"rotation_seconds":15}
$ …/status    # 05:51:46Z
"last_send":{"at":"2026-11-19T05:51:41.531862518Z","ok":true}
$ …/json/state  # 05:51:43Z, inside the hold
seg 0  start 0 stop 256 rows 0..64 on true  n None
seg 1  start 15 stop 256 rows 0..64 on false
$ …/json/info at 05:51:43Z, 05:53:44Z, 05:53:49Z  →  live true, live true, live true

$ curl -s -X POST "…/preview-frame?percent=100&hold=120"                # FIRED 05:53:49Z
{"controller":"http://10.0.0.136","halves":["100%"],"holds_seconds":120,
 "layout":{…},"name":"","percent":100,"rotation_seconds":15}
$ …/status    # 05:53:54Z
"last_send":{"at":"2026-11-19T05:53:49.694789608Z","ok":true}
$ …/json/info at 05:53:51Z, 05:55:52Z, 05:55:57Z  →  live true, live true, live true
```

Both answered `202`, both echoed the layout this instance is running, and both wrote **one** body — the
establishing body — at the second they were fired. `halves` is what a person can read without walking
anywhere: the first preview shows the digits and then the name, the second only the digits, because a
preview with no name has nothing to rotate to.

**What the reads prove and what they cannot.** `live` is true before, during and after both previews — and
that is this release working, not the preview's hand-back: the printer is printing, so the panel is held
over DDP by the composed picture the whole time, and the module's own picture is what it went back to when
each hold ended. Twenty samples three seconds apart, taken straight after the second hold, show the steady
state and are the strongest evidence in this record that the transport decision is the right one:

```console
05:56:20Z live=true 10 | 2026-11-19T05:53:49.694789608Z | progress
… sixteen more samples, live=true, percent 10 …
05:57:03Z live=true 11 | 2026-11-19T05:53:49.694789608Z | progress
… four more samples, live=true, percent 11 …
```

Fifty-eight seconds, the progress moved from 10 % to 11 %, the panel stayed in realtime throughout, and
`last_send` did not move at all: **the picture changed and not one JSON body was written.** The composed
frame is carried entirely by the once-a-second push, and the controller's web server saw exactly two writes
in the four minutes the two previews ran.

What this run does **not** prove is the picture itself. No pixel is readable on `14.7.0-mdev` — the segment
keys still carry no `i` array — so whether the bar is twelve rows at the bottom, whether `41%` is 85 by 35
pixels in the right place, whether the name reads `MK4IS 0.4N 0.2MM PLA` on a real light, and whether the
rotation actually swaps every fifteen seconds are all questions for a person standing in front of it.
`AGENTS.md` §8 says so; the tests say what the arithmetic is.

**Fifteenth run, 2026-11-19 11:31Z, from `3c12d89`.** The change that lets one printer sit on several
lights: `81281f2` moves the binding set out of the settings and into this module's own store, refuses a
change it cannot write there, and teaches the store to step a version 3 document up to 4; `3c12d89` is
the README sentence that still claimed a printer appears in at most one binding. Version **0.1.0**,
release `/config/config.d/wled-release-3c12d89`, and its `linux_amd64` digest is what the installed
binary reads back:

```console
$ docker exec prusa_connect sha256sum \
    /config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64 \
    /config/config.d/wled-release-3c12d89/wled-printer-status_linux_amd64
e6bb2abc7f09cc5e83091d821e74a3b8f54bfa711bb180d7ac046497508d8f18  …/bin/wled-printer-status_linux_amd64
e6bb2abc7f09cc5e83091d821e74a3b8f54bfa711bb180d7ac046497508d8f18  …/wled-release-3c12d89/wled-printer-status_linux_amd64
$ docker exec prusa_connect sh -c 'cd /config/config.d/wled-release-3c12d89 && sha256sum -c checksums.txt' | tail -3
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
```

**The store, in five lines.** A release that changes the schema is the one deploy where a healthy module
proves nothing, so the log is the evidence, read in order:

```console
$ docker logs prusa_connect 2>&1 | grep -a 'wled-printer-status' | grep -a 'schema version'
10:24:48Z  … the store was written for the first time …, from the settings, at schema version 3 …
11:13:58Z  … was upgraded from schema version 3 to 4 …
11:13:58Z  … the set this start runs is the one in this module's own store …, schema version 4 (1 bindings) …
11:31:14Z  … schema version 4 (1 bindings) …
11:31:48Z  … schema version 4 (2 bindings) …
```

The document was seeded at version 3 when this module first owned its settings; the release before this
one stepped it to 4 in place; the install's own restart at **11:31:14Z** read the migrated document with
one binding; the second binding was added after that; and the core restart at **11:31:47Z** — read off
`bedmesh` and `storage:local` going `starting`→`ready` in the same second, so it is the container and
not the module alone — brought this instance up at **11:31:48Z** on **two** bindings. The store
therefore carried two bindings across a restart, which is what a schema change has to survive:

```console
$ curl -s …/bindings | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["count"], d["persisted"], [b["id"] for b in d["bindings"]])'
2 True ['07e893bb-b922-4ff0-9ad3-061b957400c3', '07e893bb-b922-4ff0-9ad3-061b957400c3@10.0.0.253:whole']
$ docker exec prusa_connect cat /config/config.d/module-data/wled-printer-status/config.json \
    | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["version"], len(d["bindings"]), {k: len(v) for k, v in d.items() if isinstance(v, list) and k != "bindings"})'
4 2 {'states': 0, 'moments': 0, 'layouts': 0, 'windows': 0, 'pauses': 0}
```

Two bindings and five empty tables at version 4 on disk: the same printer on the panel
(`http://10.0.0.136`, the whole controller) and on the desk strip (`http://10.0.0.253`) at once, which
is the case the settings file could not express and the locked requirement §2.2 asks for. Health after
the restart, read at 11:39Z:

```console
$ docker ps --format '{{.Names}} {{.Status}}' | grep prusa_connect
prusa_connect Up 8 minutes (healthy)
$ curl -s localhost:8080/api/v1/readiness
{"app":"served","discovery":"announcing","ready":true,"serving":4,"declared":4,"blocked":[],
 … {"resource":"sink:wled-printer-status","state":"ready","required":false,"serving":true}]}
```

**The way back** is the release this one replaced, `714417b`, copied out before the install as
`/home/robchartier/wled-rollback/wled-release-0.1.0-714417b-20261119T112841Z.tar.gz` (24 MB) with
`ROLLBACK-714417b.md` beside it: that file carries the exact `module add … -from …` line and the digest
of the binary it restores, `c7ea4fa7a66b351342069190d1bad1c236c7bc762cd2b9d3cc5810f897d37a2a`. The store
is not a second complication on this step — `714417b` is the build that wrote schema 4 in the first
place, the 11:13:58 upgrade above being its own start — so a binary-only rollback lands on a document
it reads. One thing to know before reaching for `LATEST`: it still names the `8b67c7e` archive, which is
three releases behind what runs.

The rest of this run is the functional check of the two-light install, on 2026-11-19 between 04:33 and
04:40 MST. Every read route answered, a state's word reached the panel and the panel's own `/json/state`
carried it as the segment's name, a pause put both lights out and a resume brought them back within the
second, a brightness window moved both controllers to 40 and back to 128, and both lights were left solid
green at 128 with the store's five tables empty again. Three routes did **not** answer:
`preview-finished`, `preview-pattern` and `preview-frame` each refused with `PREVIEW_NOT_RUNNING` —
*this module is not driving exactly one light* — which is `main.go`'s own rule, so on a two-light install
the diagnostic ladder cannot be fired at all. The frames' own pixels were not read either — nothing on
this firmware exposes them — and both lights are still on the printer's finished green, so a composed
layout and a progress bar remain questions for a print.

**Sixteenth run, 2026-11-19 12:17Z, from `69cc791`.** The two defects the two-light sweep found, and the
one test the previous wave left uncommitted. `5104b90` makes all four preview routes fire at every light
the module drives and makes a word set on a state that is already showing hold from the write; `1d5bb59`
and `69cc791` are **test-only** commits on top of it, and that is a claim with a command behind it rather
than a hope:

```console
$ docker run --rm … golang:1.26.11 sh -c 'CGO_ENABLED=0 go build -trimpath -o /work/…-check/from-5104b90 .'   # from git archive 5104b90
$ sha256sum …/from-5104b90 …/wled-build-69cc791/release/wled-printer-status_linux_amd64
2f3daf3ea55bf79e4b23ef9921e81fd5fa7eea2121c8100093c5c25d066625ab  …/from-5104b90
2f3daf3ea55bf79e4b23ef9921e81fd5fa7eea2121c8100093c5c25d066625ab  …/release/wled-printer-status_linux_amd64
```

Version **0.1.0**, release `/config/config.d/wled-release-69cc791`, ten files and `sha256sum -c` OK inside
the container before the install. **The UI half was not rebuilt**: `git diff --stat 3c12d89..HEAD -- ui/`
is empty, so the bundle was copied out of the running release and `cmp` reports it byte-identical —
`ui/index.js` `a46ac73bf2bf5d224f9313f63e3059dd43a2f31d911d833dcfb7fb43859d118a` on both sides. The same
version was accepted for the fourth time (`installed … as sink:wled-printer-status … checksums 10 files
verified … enabled yes`), and one restart at **12:17:46Z** brought it back healthy in six seconds with the
status route answering `200`.

**The store, in three lines** — the schema change is the part a healthy module proves nothing about:

```console
$ docker logs prusa_connect 2>&1 | grep -a 'was upgraded from schema version'
12:17:48.995Z … the configuration store at …/config.json was upgraded from schema version 4 to 5 …
12:17:48.997Z … the set this start runs is the one in this module's own store …, schema version 5 (2 bindings) …
12:17:48.984Z … wled-printer-status 0.1.0 is serving on stdio as pid 15 …
```

**The ladder, on both lights, at once.** `POST /preview-pattern?pattern=quarters&hold=8` answered `202`
with `count: 2` and both lights named, each carrying its own sentence about what the picture answers; then
`?pattern=solid&hold=8&light=10.0.0.253` answered with **one** light. What the lights were actually
displaying was taken off the wire, because a picture never appears in `/json/state`: the module writes one
establishing body that names the picture and sends the pixels themselves over DDP, and no firmware here
reads pixels back. A `tcpdump` in a `--net=host` container on `udp port 4048`, reassembled by DDP offset,
is the picture.

```console
WINDOW A — the quarters request, aimed at both lights
  10.0.0.136 panel: 245 datagrams, 16384 pixels
    corners: TL (255,0,0)  TR (0,255,0)  BL (0,0,255)  BR (255,255,255)
    areas:   (255,0,0) x4096, (0,255,0) x4096, (0,0,255) x4096, (255,255,255) x4096
  10.0.0.253 strip: 8 datagrams, 48 pixels
    band 0 (pixels  0-11): (255,0,0) x12
    band 1 (pixels 12-23): (0,255,0) x12
    band 2 (pixels 24-35): (0,0,255) x12
    band 3 (pixels 36-47): (255,255,255) x12
WINDOW B — the solid request, aimed at the strip alone
  10.0.0.136 panel: 0 datagrams, 0 pixels          ← untouched, which is what light= promises
  10.0.0.253 strip: 8 datagrams, 48 pixels, all (255,255,255)
```

The controller's own documents agree with the picture and cannot show it: during the hold both answered
`/json/info` `live=true lm='DDP'`, and `/json/state` carried the establishing body — `seg0 n='quarters'
start=0 stop=48` on the strip, `0..256` with the remainder segment off on the panel. After the hold both
were back on their own segments, green, with the name cleared.

**A word on the long-running state.** The printer finished hours before this, so `FINISHED` had been in
force far longer than any hold — the case that used to spend the word before anybody could read it.

```console
$ PUT …/states/FINISHED {"word":"QA","holds":"60s"}
  {"applied":true,"note":"The word \"QA\" is on the light now, for 60 more second(s), until 2026-11-19T12:22:35Z. …"}
$ curl -s http://10.0.0.136/json/state    # 3 s later, the panel's own document
  seg0 n='QA' start=0 stop=256     /json/info live=true lm='DDP'
$ GET …/frames    panel png 259 B  ef8511f3c365de64  →  331 B  42246fdc7d0f1efe     (changed)
                  strip png  86 B  03fe38e28f44551d  →   86 B  03fe38e28f44551d     (a strip cannot draw a word)
$ docker exec prusa_connect cat …/config.json
  {"state": "FINISHED", "word": "QA", "holds": "30s", "set_at": "2026-11-19T12:24:33.160940222Z"}
$ DELETE …/states/FINISHED   → removed true
```

The word appears and the panel goes back to plain green — with one thing to know: the return is not always
at the instant the hold ends. Measured three times, the panel was back to green at the hold's end once and
**13 s and 15 s late** twice, and in that gap it is not green but black — the establishing body with the
word's name still on segment 0, waiting for the module's sixty-second repaint heartbeat to put the steady
frame back. The frame digest returns to `ef8511f3c365de64` exactly.

**What was left running.** Both lights solid green at brightness 128 with the finished colour
(`[0,170,0]`), `live=false` on both, no pause (`GET /pause` → `paused false, pauses []`), no state
overrides (`GET /states` → 12 rows, 0 overridden), and the store at version 5 with two bindings and five
empty tables. Both controllers' `/json/cfg` were compared against the copies taken before the install and
are **byte-identical** — 5,182 bytes for the panel, 4,185 for the strip, the `ins` members stored empty in
both. Configuration did not move; only pixels did.

**The way back** is `3c12d89`, copied out before the install as
`/home/robchartier/wled-rollback/wled-release-0.1.0-3c12d89-20261119T1212Z.tar.gz` with
`ROLLBACK-3c12d89.md` beside it. That note matters more than the earlier ones: `3c12d89` writes **schema
4** and refuses a version-5 document by name, so its restore puts the saved version-4 store back **before**
the restart. Rolling back also gives up the ladder — `3c12d89` still refuses every preview route on a
two-light install.

**Ninth run, 2026-11-19 12:39Z, from `531e73c`.** The word's hand-back, which the run above left as a
measured defect: a word set on a state already in force stood in front of a frame that had already been
delivered, and when its hold ran out the steady frame was compared against that frame, found equal, and
suppressed as "already shown" — leaving the panel on the word's black establishing body, name and all,
until the next write that was not suppressed. How long that took was nothing but where the
sixty-second heartbeat happened to sit: on the stroke once, 13 s and 15 s late twice. The writer now
carries `overwritten`, set where a held word takes the light and cleared where a frame lands, and the
suppression asks it first.

The four binaries were built from `git archive HEAD`. **The UI bundle was not rebuilt**: `git diff --stat
69cc791..HEAD -- ui/` is empty for this range, so the bundle the release carries is the installed one,
and that was proved rather than asserted:

```console
$ sha256sum /tmp/ui-check/{installed,release}/ui/index.js
a46ac73bf2bf5d224f9313f63e3059dd43a2f31d911d833dcfb7fb43859d118a  …/installed/ui/index.js
a46ac73bf2bf5d224f9313f63e3059dd43a2f31d911d833dcfb7fb43859d118a  …/release/ui/index.js
CMP-OK: installed ui/index.js is byte-identical to the installed release's
$ … /ui/locales/en.json
9e88bd7d4d7858db426321f98fc34c61cbc96bc616c69bbcfe940bc9e44d00a9  (both, cmp OK)
$ sha256sum -c checksums.txt
10 files: OK
```

`module add … -from /config/config.d/wled-release-531e73c -settings … -approve` answered
`MODULE_ADD_EXIT=0`, `memory 32 MiB`, `enabled yes`, the same two egress lines run eight describes;
`docker restart prusa_connect` at **12:39:52Z** was `healthy` at **12:40:09Z**, `/status` answered `200`,
and the installed binary reads back `17189a45fcd9094b88dfab6c2bfb2dc0b277b124eab79fd69a564686da61d6a3`,
which is the release's own line. The log said `schema version 5 (2 bindings)` and named both controllers.

**The proof is the panel's own `/json/state` read ten times a second across the stroke**, because that
document carries the body the panel falls back to the moment live mode ends — so it is black exactly while
it says black, and green exactly while it says green. Two rounds, each with the hold the module stamped in
its own log line:

| round | `holds` | word's body written | hold ended (module's own words) | steady body written | late by |
|---|---|---|---|---|---|
| A | 60 s | 12:40:45.051 `col [0,0,0] n 'QA'` | `…T12:41:44Z` | **12:41:44.289** `col [0,170,0] n None` | **0.29 s** |
| B | 30 s | 12:42:28.938 `col [0,0,0] n 'QA'` | `…T12:42:58Z` | **12:42:58.069** `col [0,170,0] n None` | **0.07 s** |

Round B is the shape the defect was measured in — a thirty-second hold set fifteen seconds after the
panel was last painted, so the heartbeat was still fifteen seconds away at the stroke — and it is the one
that used to be black for the rest of that cycle. The segment name is cleared in the same body, which is
the other half of the hand-back on this firmware.

**What was left running.** Both lights solid green at brightness 128 (`[0,170,0]`) with no segment name,
`live=false`, no pause (`/pause` → `paused false`), the state table empty again (`DELETE /states/FINISHED`
→ `removed true`, row `overridden false`), the store at version 5 with two bindings and no rows, and both
controllers' `/json/cfg` **byte-identical** to the copies taken before the install.

**The way back** is `69cc791`, copied out before the install as
`/home/robchartier/wled-rollback/wled-release-0.1.0-69cc791-20261119T1238Z.tar.gz` with
`ROLLBACK-69cc791.md` beside it. Unlike the `3c12d89` note, this restore needs no store step: both builds
read schema 5, so the saved document is for a damaged file and not for a version mismatch.

**Seventeenth run, 2026-11-19 18:15Z, from `905454f`.** The release that puts a page on the module and
gives the module a version of its own: **`0.2.0`**, tagged `v0.2.0` as a new annotated tag on a new commit.
`v0.1.0` is published at `701d090` — the eight-route module from before all of this — and a published tag
is not ours to rewrite, so this is a second tag rather than a moved one.

**The version is two declarations, and they have to agree.** After the bump the manifest said `0.2.0` while
the process still reported `0.1.0` through `extension.Version`. The host compares the manifest's `version`
against the child's own answer as exact text, so that pair installs cleanly and then **never starts**. Both
moved in the one commit:

```console
$ git diff c621984..905454f --stat
 CHANGELOG.md           | 10 ++++++----
 main.go                |  2 +-
 module.yaml            |  2 +-
 ui/src/locales/en.json |  2 +-
 4 files changed, 10 insertions(+), 6 deletions(-)
```

**The way back was taken before anything was installed**, out of the config volume and through the
container: `wled-release-0.1.0-531e73c-20261119T1812Z.tar.gz` (sha256 `4a6fe68d…`, ten files `OK` on a
`sha256sum -c` of the archive re-extracted after packing), the store at schema 5 with two bindings
(`config-v5-531e73c-20261119T1812Z.json`), the settings file every install since `9f95c11` has been given
(`882f2cb6…`), and both controllers' `/json/cfg`, `/presets.json` and `/json/state` under
`lights-531e73c-20261119T1812Z/`, every file proved to parse and every `nw.ins` stored empty. The installed
binary was `cmp`-identical to the archive's `linux_amd64` (`17189a45…`), so what is archived is the thing
that was running. `ROLLBACK-531e73c.md` carries the restore line and the store half.

**The bundle was rebuilt, not carried forward.** `ui/src` has changed enormously since the installed
`a46ac73b…` — one screen, 22,803 bytes:

```console
$ … pnpm install --frozen-lockfile && pnpm run check && pnpm run build
svelte-check found 0 errors and 0 warnings
dist/ui/index.js  217.15 kB │ gzip: 43.68 kB
✓ built in 573ms
$ sha256sum ui/dist/ui/index.js ui/dist/ui/locales/en.json
4434ddc6261bd40ad2b9a62dd9304c0f316d857932ed766d113e099ffaa87872  ui/dist/ui/index.js
bac1d3ccaa7093bd187bddea4401ed23efd3655e9e24d05b50a162378755b7c0  ui/dist/ui/locales/en.json
$ sha256sum /config/config.d/modules/wled-printer-status/bundle/ui/index.js   # what was installed
a46ac73bf2bf5d224f9313f63e3059dd43a2f31d911d833dcfb7fb43859d118a
```

The two digests differ, which is the point: a stale copy would have passed every checksum in the release and
shown the operator the previous screen.

**What the bundle carries is seven screens, not eight.** `ui/src/screens.ts` lists seven, and the built
bundle holds each one's id and its catalogue key. `screen.settings` appears nowhere in it, because the
requirements' §2.8 Settings screen has no component in this tree — the rail a person sees has seven
entries. Read from the shipped file rather than from the source:

```console
$ python3 - <<'PY'   # findall r'id: "([a-z-]+)",\s*key: "(screen\.[a-z_]+)"' over ui/dist/ui/index.js
SCREENS entries in the shipped bundle: 7
  right-now    screen.right_now
  bindings     screen.bindings
  events       screen.events
  colours      screen.colours
  layout       screen.layout
  devices      screen.devices
  diagnostics  screen.diagnostics
screen.settings present: False
PY
```

**The install**, the same four flags as every run above:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.2.0 \
    -from /config/config.d/wled-release-905454f \
    -settings /config/config.d/wled-settings.json -approve; echo "MODULE_ADD_EXIT=$?"
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  … one `setting` line per option in module.yaml …
  connects to the host in the setting controller_address port 80 from the process: …
  connects to the host in the setting controller_address port 4048 from the process: …
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries
              view_resource, read_storage
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
```

It asked for nothing new — no `new` line, because `observe` was already granted and the data directory
already approved. `docker restart prusa_connect` came back `Up (healthy)`, `/status` answered `200`, and the
log named the release from both ends:

```console
$ docker logs --since 5m prusa_connect | grep -E 'is serving on stdio|plugin_version|own store'
msg="wled-printer-status 0.2.0 is serving on stdio as pid 32" instance=sink:wled-printer-status
msg="… the set this start runs is the one in this module's own store at
     /config/config.d/module-data/wled-printer-status/config.json, schema version 5 (2 bindings);
     the settings are a migration source and are not applied again"
… plugin=wled-printer-status plugin_version=0.2.0 contract=1.1.0 wire_minor=0 mount=/api/v1/modules/…
msg="the module's OpenAPI document is served" … paths=26
msg="the module's files are serving" … draws=true
```

**Every route the work names, answered by the installed build.** Reads only, one line of each body, taken
at 18:16–18:18Z:

| route | status | what it answered |
|---|---|---|
| `GET /status` | `200` | two bindings, `PRINTING`, frame `[0,170,0]`, `reason: progress`, `stale: false` |
| `GET /controllers` | `200` | both lights by address, `10.0.0.136` and `10.0.0.253` |
| `GET /controllers/10.0.0.136` | `200` | `segments_known: true`, the panel's own segment list |
| `GET /controllers/10.0.0.253` | `200` | `segments_known: true`, the strip's six zones |
| `GET /printers` | `200` | `Hermes MK4`, `bound_count: 2` |
| `GET /bindings` | `200` | `count: 2`, `persisted: true`, `source: … its own configuration store` |
| `GET /bindings/07e893bb-…` | `200` | the panel's binding, `whole: true`, `brightness: 128` |
| `GET /bindings/07e893bb-…@10.0.0.253:whole` | `200` | the strip's binding, minted rather than the printer's id |
| `GET /states` | `200` | twelve rows: ten states, then `Disconnected` and `Stale` as conditions |
| `GET /states/PRINTING` | `200` | `[0,170,0]`, `holds: forever`, `word_shows: none` |
| `GET /lights/10.0.0.136/moments` | `200` | the panel's moment table, one printer on it |
| `GET /lights/10.0.0.253/moments` | `200` | the strip's, keyed on the composite binding id |
| `GET /bindings/…/layout` | `200` | `bar: true`, `bar_band: bottom`, every value with its origin |
| `GET /bindings/…@10.0.0.253:whole/layout` | `200` | the strip's own layout, not the panel's |
| `GET /windows` | `200` | `count: 0`, `judged_in: America/Denver` |
| `GET /pause` | `200` | both bindings `paused: false`, `effect: off` |
| `GET /frames` | `200` | panel 256 × 64 PNG 379 B, strip 48 × 1 PNG 91 B, both `last_send.ok: true` |
| `GET /devices/10.0.0.136/presets` | `200` | `presets_known: true`, the panel's own presets by slot and name |
| `GET /devices/10.0.0.253/presets` | `200` | `presets_known: true`, three presets, slot 0 deliberately absent |
| `GET /devices/10.0.0.136/snapshot` | `200` | `count: 0`, `persisted: true` |
| `GET /devices/10.0.0.253/snapshot` | `200` | `count: 0`, `persisted: true` |

`/devices/{name}` keys on the **light**, not on the printer: asking it for the printer's device id answers
`404 CONTROLLER_NOT_FOUND` with "This module drives no light of that name. It drives 10.0.0.136,
10.0.0.253." — which is the route telling you the right parameter. The presets route is new in this release
and answered `ROUTE_NOT_FOUND` on the build it replaced.

**Identify, fired exactly once, on the strip** — never on the panel. It answers `202` as the flash starts,
because ten seconds does not fit the host's ten-second call, so the proof is the light's own document read
on both sides of it:

```console
$ curl -s http://10.0.0.253/json/state | jq -c '{on,bri,seg0:{col:.seg[0].col[0],stop:.seg[0].stop}}'
{"on":true,"bri":128,"seg0":{"col":[0,170,0],"stop":23}}           ← 18:16:52Z
$ curl -s -o id.json -w '%{http_code}' -X POST …/devices/10.0.0.253/identify
202
$ jq -c . id.json
{"controller":"http://10.0.0.253","light":"10.0.0.253","flashing":true,"already":false,"flashes":5,
 "seconds_per_state":1,"seconds":10,"was_on":true,"ends_at":"2026-11-19T18:17:02Z","note":"…"}
$ sleep 14; curl -s http://10.0.0.253/json/state | jq -c '{on,bri,seg0:{col:.seg[0].col[0],stop:.seg[0].stop}}'
{"on":true,"bri":128,"seg0":{"col":[0,170,0],"stop":23}}           ← 18:17:06Z
$ sha256sum /tmp/strip-{before,after}.json     # the same document, volatile members dropped
6faddf76f34f19e490ca153ed17d2e3c94c376b1ac2b4c2fc3fc3a44c2c3bc34  /tmp/strip-before.json
6faddf76f34f19e490ca153ed17d2e3c94c376b1ac2b4c2fc3fc3a44c2c3bc34  /tmp/strip-after.json
```

The module's own log said when it was back: `the light went on and off 5 times, one second in each state,
and was put back as it was found: power on, brightness 128, 6 segment(s)` at `18:17:02.922Z`.

**The page is served, and it is the bytes that were shipped.** The bundle root is the module's `ui/`, and
`ui.entry` is `ui/index.js` relative to it, so the asset sits at the doubled `ui/ui`:

```console
$ curl -s -o /tmp/served.js -w 'HTTP %{http_code}  size=%{size_download}\n' \
    http://10.0.0.160:8080/api/v1/modules/com.github.aux.nothingmn.wled-printer-status/ui/ui/index.js
HTTP 200  size=217153
$ sha256sum /tmp/served.js /home/robchartier/build-wled-905454f/release/ui/index.js
4434ddc6261bd40ad2b9a62dd9304c0f316d857932ed766d113e099ffaa87872  /tmp/served.js
4434ddc6261bd40ad2b9a62dd9304c0f316d857932ed766d113e099ffaa87872  …/release/ui/index.js
$ curl -s -o /dev/null -w 'HTTP %{http_code}  size=%{size_download}\n' \
    http://10.0.0.160:8080/            # the Connect SPA, not the module
HTTP 200  size=3431
```

**What was left running.** Both lights on at **brightness 128** with the printing colour `[0,170,0]` and a
progress fill — 49 % of the print, so a bar rather than a solid fill: 8,028 of 16,384 pixels on the panel and
23 of 48 on the strip. Nothing paused (`/pause` → both `paused: false`), every table in the store empty
(`states`, `moments`, `layouts`, `windows`, `pauses` all `0`), the store at schema 5 with two bindings, and
both controllers' `/json/cfg` **byte-identical** to the copies taken before the install. One measured
wrinkle worth knowing: the strip was at `bri 255` when the rollback was taken and the module's start write
put it back to `128`; the brightness is written once at start and never touched again, so a controller
somebody else dimmed stays where they left it until the next restart.

**What this run does not prove.** That a person saw the page — **no browser was opened against it.** What is
proved is that the asset answers `200`, is 217,153 bytes, hashes to the shipped file, and carries seven
screens; whether those seven draw correctly is what the browser was not used for. Nor does it prove the
panel is painting: its `/json/state` segment colour is the establishing body (`[0,0,0]`, `stop 256`),
because a panel's frame arrives over DDP, and only `/status` and `/frames` describe what was drawn.

**Tenth run, 2026-11-19 20:32Z, from `962371f`, tagged `v0.3.0`.** The first release since `0.2.0` that
carries what the operator is waiting to try: the host Settings pane gone from the manifest, the seven
optional panel lines and the font's colon, slash and underscore, the **Lights** screen with a list of lights
and a light added by address, the Layout screen as four groups with the picture held in view, and test
fixtures no longer anchored to a wall clock. One commit of another writer's work rides with it —
`e8fc754`, the mDNS document and the one Lights sentence it corrects — because it landed before the build
and a release is built from `git archive HEAD`.

**The version is its own commit and both halves move in it.** `version: 0.3.0` in `module.yaml`,
`extension.Version("0.3.0")` in `main.go`, and the changelog's newest heading is `## 0.3.0 — 2026-11-19`
instead of an `Unreleased` that named no version. The host compares the two strings as exact text and a
mismatch installs and never starts, so a release that moves one and not the other is a module that goes
dark. The tag is annotated and `v0.1.0` (`701d090`) and `v0.2.0` (`905454f`) did not move.

**The store half of the way back is not the same document any more.** `0.2.0` writes schema 5 and this
release writes 7, so a rollback needs the version-5 document put back, not just the old binary.
`/home/robchartier/wled-rollback/ROLLBACK-905454f.md` carries both halves, and records the correction that
what was running is `905454f` (`v0.2.0`), not the `531e73c` the brief named: the declaration's `source`, the
installed binary's `1b0629e3…` and the tag all say so.

**The bundle is rebuilt, not carried.** `ui/src` moved heavily, so a copied bundle would be a stale screen
with every checksum still passing. Out of `git archive HEAD`, with the lockfile pinned:

```console
$ docker run --rm --user $(id -u):$(id -g) -e HOME=/tmp -e CI=true \
    -v $SRC:$SRC -w $SRC/ui node:22-bookworm \
    sh -c 'set -eu; mkdir -p /tmp/bin; corepack enable --install-directory /tmp/bin; \
           export PATH=/tmp/bin:$PATH; \
           pnpm install --frozen-lockfile --store-dir /tmp/pnpm-store \
             && pnpm run check && pnpm run build'
$ svelte-check --tsconfig ./tsconfig.json --fail-on-warnings
svelte-check found 0 errors and 0 warnings
$ vite build
dist/ui/index.js  238.60 kB │ gzip: 48.94 kB
✓ built in 617ms
```

Run a second time over the same export it produced the **same** digest, so the build is reproducible and
`cmp` reports the two byte-identical:

```console
shipped  53d175cddda478c91cf148f2d71e393962bac417b091a97035d9e7e8593cd2c5  release/ui/index.js  (238,604 B)
installed 53d175cddda478c91cf148f2d71e393962bac417b091a97035d9e7e8593cd2c5  modules/…/bundle/ui/index.js
served    53d175cddda478c91cf148f2d71e393962bac417b091a97035d9e7e8593cd2c5  <base>/ui/ui/index.js
was       4434ddc6261bd40ad2b9a62dd9304c0f316d857932ed766d113e099ffaa87872  the 0.2.0 bundle
```

**The shipped bundle holds all seven screens and the rename.** Counted in the built file, not the source:

```console
$ for id in right-now bindings events colours layout devices diagnostics; do
    printf '%-12s %s\n' $id "$(grep -o -F "\"$id\"" ui/index.js | wc -l)"; done
right-now    1
bindings     4
events       1
colours      1
layout       1
devices      1
diagnostics  1
$ grep -o -F 'screen.lights' ui/index.js | wc -l        # 1
$ grep -o -F 'devices.title' ui/index.js | wc -l        # 1
$ grep -n '"screen.lights"\|"devices.title"' ui/locales/en.json
15:  "screen.lights": "Lights",
386:  "devices.title": "Lights",
```

The locale file is the discriminator a stale bundle cannot pass: **567 flat keys**, against the installed
0.2.0 bundle's **512**, and the add-a-light text is present only in the new one — `devices.add_label`,
`devices.add_button` ("Read it and add it"), `devices.added` — with **zero** `devices.add` keys in the old
file. Each catalogue value is still a top-level string, which is the shape the host's loader accepts.

**The install, with no `-settings`.** The manifest declares no options, so a settings block is a block of
keys this build does not read and the host refuses the start (§4a). The command and its answer, verbatim:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.3.0 \
    -from /config/config.d/wled-release-962371f -approve; echo "MODULE_ADD_EXIT=$?"
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  connects to 10.0.0.136 port 80,4048 from the process: The module drives this WLED controller, a 256x64
              panel, over the two connections such a controller answers on. …
  connects to 10.0.0.253 port 80,4048 from the process: The module drives this WLED controller, a strip,
              over the two connections such a controller answers on. …
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries
              view_resource, read_storage
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
```

It asked for nothing new — no `new` line, because `observe`, the data directory and the 32 MiB budget were
already in the declaration. `sha256sum -c checksums.txt` had already passed inside the container against
the staged directory, so the ten files the host recorded are the ten it verified.

**One restart, then healthy in four seconds.**

```console
$ docker restart prusa_connect
20:32:32Z → 20:32:33Z
t+1s starting   t+2s starting   t+3s starting   t+4s healthy
prusa_connect|Up 6 seconds (healthy)
```

**The store stepped 5 → 7 and the log says so in one line; the document proves both steps ran.** The two
steps are separate in `store.go`: 5 → 6 stamps the layout rows' seven optional lines (absent means off, so a
layout nobody switched a line on gains no key), and 6 → 7 seeds the lights list from every address a
binding already names.

```console
msg="wled-printer-status 0.3.0 is serving on stdio as pid 23"
msg="wled-printer-status: the configuration store at /config/config.d/module-data/wled-printer-status/config.json
     was upgraded from schema version 5 to 7"
msg="wled-printer-status: the set this start runs is the one in this module's own store at
     /config/config.d/module-data/wled-printer-status/config.json, schema version 7 (2 bindings);
     the settings are a migration source and are not applied again"
msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128"
msg="wled-printer-status: watching printer 07e893bb-… and driving segment 5 of http://10.0.0.253,
     leaving its other segments and its brightness and power alone"
msg="wled-printer-status: 10.0.0.136 answered, and what it says about itself is now in the store"
msg="wled-printer-status: 10.0.0.253 answered, and what it says about itself is now in the store"
msg=readiness ready=true serving=4 declared=4 …
```

The document after it, read straight out of the config volume:

```console
$ docker exec prusa_connect sh -c 'cat /config/config.d/module-data/wled-printer-status/config.json' | jq -c …
{"version":7,"bindings":2,"lights":2,"states":0,"moments":2,"layouts":1,"windows":0,"pauses":0}
lights: [{"address":"http://10.0.0.136","calls_itself":"morpheus","firmware":"14.7.0-mdev","pixels":16384,
          "kind":"panel","width":256,"height":64,"probed_at":"2026-11-19T20:32:34Z"},
         {"address":"http://10.0.0.253","calls_itself":"CyberDesk","firmware":"16.0.1","pixels":48,
          "kind":"strip","probed_at":"2026-11-19T20:32:34Z"}]
```

Two bindings, one per light, both unchanged: the panel whole at segment `-1` and brightness 128, the strip
on segment `5`. The two moments and the one layout row are the operator's own and travelled through the
upgrade untouched — the layout row still carries its eight fields (`bar_band: top`, `bar_rows: 12`,
`percent_scale: 5`, `take-turns` every 15 s) and no optional line, which is what step 6 writes for a layout
nobody switched a line on.

**`GET /lights` lists both lights, and a light it has never seen is read before it is kept.**

```console
$ curl -s -o lights.json -w 'HTTP %{http_code}\n' $B/lights
HTTP 200
{"count":2,"persisted":true,"lights":[
  {"name":"10.0.0.136","address":"http://10.0.0.136","calls_itself":"morpheus","firmware":"14.7.0-mdev",
   "pixels":16384,"kind":"panel","width":256,"height":64,"facts_known":true},
  {"name":"10.0.0.253","address":"http://10.0.0.253","calls_itself":"CyberDesk","firmware":"16.0.1",
   "pixels":48,"kind":"strip","facts_known":true}]}
```

**The egress experiment: the module's own process inside the container reached an address it had never
talked to.** `10.0.0.99` is a light the operator has, and nothing in the declaration or the store named it:

```console
$ curl -s -X POST -H 'Content-Type: application/json' -d '{"address":"10.0.0.99"}' \
    -o post.json -w 'HTTP %{http_code} in %{time_total}s\n' $B/lights
HTTP 201 in 0.118163s
{"light":{"name":"10.0.0.99","address":"http://10.0.0.99","calls_itself":"DamonAward","firmware":"16.0.1",
 "pixels":24,"kind":"strip","probed_at":"2026-11-19T20:32:59Z","facts_known":true}, …}
$ GET /lights again   → count 3, persisted true
$ store digest        → bb3f3112… → b8a7774…   (the add reached the file, in the same act)
```

So the container's network passes a plain HTTP read to a light on the LAN, and mDNS is not needed for a
typed address. **It answers `201` and the list now holds three lights**, the third being one this build was
not told about; `DELETE /lights/10.0.0.99` is what takes it off again. Worth knowing beside it: the
manifest's `egress` block declares only the two controllers this release was built against, so reading a
third address is traffic the operator's install prompt did not describe — a gap the manifest schema has no
form for while the module keeps its own inventory.

**The page is served and the bytes are the shipped ones**, at the doubled `ui/ui` the route prefix and the
bundle root each contribute:

```console
$ curl -s -o served.js -w 'HTTP %{http_code} bytes=%{size_download}\n' $B/ui/ui/index.js
HTTP 200 bytes=238604
$ sha256sum served.js release/ui/index.js
53d175cddda478c91cf148f2d71e393962bac417b091a97035d9e7e8593cd2c5  served.js
53d175cddda478c91cf148f2d71e393962bac417b091a97035d9e7e8593cd2c5  release/ui/index.js
$ curl -s -o served-en.json -w 'HTTP %{http_code}\n' $B/ui/ui/locales/en.json
HTTP 200        # 50,818 bytes, 0d532ac3…, 567 flat keys, devices.title "Lights"
$ curl -s -o /dev/null -w '%{http_code}\n' \
    http://10.0.0.160:8080/settings/extensions/com.github.aux.nothingmn.wled-printer-status
200
```

**What was left running.** Both lights on at brightness 128 with the printing colour `[0,170,0]` and the
progress at 74 %: 12,124 of 16,384 pixels on the panel, 35 of 48 on the strip, `last_send.ok: true` on both
(the panel at `20:33:12Z`, the strip at `20:32:35Z`). `GET /pause` answers `paused: false` with `pauses: []`,
`states` and `pauses` are empty, and no identify or preview was fired — the operator fires those.

One measured wrinkle, taken before the deploy rather than after it: the panel's HTTP is slow. Two of three
`/json/info` probes at `20:28Z` took **7.4 s** while a third took 0.03 s, and the module's `/status` carried
`last_send.ok: false` with `context deadline exceeded` against it at `20:28:26Z`. Every capture taken with a
60 s timeout answered `200`, and after the restart both writes report `ok: true`. It is a fact about the
device's responsiveness, not about this release, and it is the first thing to look at if the panel's picture
stops moving.

**What this run does not prove.** That a person saw the page — **no browser was opened against it**; the
asset answers `200`, is 238,604 bytes and hashes to the shipped file, and the catalogue it draws from is
served beside it, but whether the seven screens render correctly is the operator's look. Nor does it prove
the panel is painting: its `/json/state` segment is the establishing body in black, because a panel's frame
arrives over DDP, and only `/status` and `/frames` describe what was drawn.

## 6. Restart the core once, and prove it is well

```console
$ docker restart prusa_connect
prusa_connect
$ docker ps --format "{{.Names}}\t{{.Status}}" | grep prusa_connect
prusa_connect	Up 2 minutes (healthy)
prusa_connect_db	Up 20 hours (healthy)
$ curl -s localhost:8080/api/v1/readiness
{"app":"served","discovery":"announcing","ready":true,"serving":4,"declared":4,"blocked":[],"instances":[
 {"resource":"storage:local","state":"ready","required":true,"serving":true},
 {"resource":"sink:bedmesh","state":"ready","required":false,"serving":true},
 {"resource":"sink:threemf","state":"ready","required":false,"serving":true},
 {"resource":"sink:wled-printer-status","state":"ready","required":false,"serving":true}]}
$ docker exec prusa_connect /prusa_connect module list
INSTANCE                  TYPE                                                              RUNTIME  ENABLED  UI     SOURCE   PATH
sink:bedmesh              com.github.aux.honzajaros.connect-bed-mesh/bedmesh                service  true     true   overlay  config/config.d/modules/bedmesh/bin
sink:threemf              com.github.aux.prusa3d.threemf/threemf                            service  true     true   overlay  config/config.d/modules/threemf/bin
sink:wled-printer-status  com.github.aux.nothingmn.wled-printer-status/wled-printer-status  service  true     false  overlay  config/config.d/modules/wled-printer-status/bin
```

The readiness line is the one to read: `serving` and `declared` are both 4, `blocked` is empty, and the new
instance is `ready`. It came back healthy about five seconds after the restart and was still healthy a
minute later.

## 7. What proves it is driving the panel

**The process is a child of the core.** The image carries no `ps`, so the process table is read from
`/proc`:

```console
$ docker exec prusa_connect sh -c 'for d in /proc/[0-9]*; do pid=${d#/proc/};
    cmd=$(tr -c "[:print:]" " " < "$d/cmdline"); [ -z "$cmd" ] && continue;
    ppid=$(cut -d" " -f4 < "$d/stat"); echo "pid=$pid ppid=$ppid cmd=$cmd"; done' | grep 'ppid=1'
pid=15 ppid=1 cmd=config/config.d/modules/threemf/bin/threemf_linux_amd64
pid=22 ppid=1 cmd=config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64
pid=31 ppid=1 cmd=config/config.d/modules/bedmesh/bin/bedmesh_linux_amd64
```

**The module's own status route answers with a frame.** The route is `/status` under the mount the host
assigns, which is derived from the repository address, so its full path runs through the namespace:

```console
$ curl -s localhost:8080/api/v1/modules/com.github.aux.nothingmn.wled-printer-status/status
{"printer":{"id":"07e893bb-b922-4ff0-9ad3-061b957400c3","name":"Hermes MK4","connected":true,
 "retired":false,"state":"PRINTING","state_known":true},
 "reading":{"last_change":"2026-11-18T19:54:21.456199775Z","observed_at":"2026-11-18T19:54:22.420166747Z",
 "age_seconds":0.964,"stale":false},
 "frame":{"colour":{"r":0,"g":170,"b":0},"lit":9666,"total":16384,"reason":"progress"},
 "last_send":{"at":"2026-11-18T19:54:22.470636692Z","ok":true}}
```

Green, 9,666 of 16,384 pixels lit, the rule `progress`, and the last write to the controller taken —
`ok: true`. The read is under a second old, so the frame is not resting on a stale printer.

**The panel is holding what the module decided, and it advances with the print.** Two reads ninety
seconds apart, each beside the printer's own progress, taken in the same session:

```console
--- 19:54:14Z  printer  "/job/progress":58
--- 19:54:23Z  module   "frame":{"colour":{"r":0,"g":170,"b":0},"lit":9666,"total":16384,"reason":"progress"},"last_send":{…"ok":true}
--- 19:54:23Z  panel    "seg":[{"id":0,"start":194,"stop":256,"startY":37,"stopY":64,"len":62,…,"col":[[0,0,0],…],"fx":0,…}]

--- 19:55:53Z  module   "frame":{"colour":{"r":0,"g":170,"b":0},"lit":9830,"total":16384,"reason":"progress"},"last_send":{…"ok":true}
--- 19:55:53Z  panel    "seg":[{"id":0,"start":102,"stop":256,"startY":38,"stopY":64,"len":154,…,"col":[[0,0,0],…],"fx":0,…}]
--- 19:55:57Z  printer  "/job/progress":60
```

The segment in that read is the **unfilled** half of the panel — the range the module writes in black after
it writes the lit range in green — and on a 256-wide panel its first pixel index is the module's lit count,
exactly:

```console
37*256+194 = 9666   (module: lit 9666)
38*256+102 = 9830   (module: lit 9830)
9666/16384 = 0.590  9830/16384 = 0.600   (printer: 58 %, then 60 %)
```

So the fill the panel is holding is the printer's progress, decided by the module a second after the
printer last reported, and it moves as the print moves: 9,666 → 9,830 pixels in ninety seconds.

**That arithmetic belonged to the build installed that day.** It wrote a flat pixel index, and a flat index
is not a rectangle: on a 256-wide panel it paints down columns and wraps, which is the block that was on the
panel. The build from `d0be1a6` writes column geometry instead — segment 0 is `start 0 … stop N`,
`startY 0`, `stopY 64` in the state colour, segment 1 the black remainder from `N` to 256 — so the `stop` on
segment 0 *is* the fill, and it equals the frame's fraction of 256:

```console
--- 20:25:49Z  printer  {"progress":87,"state":"PRINTING",…}
--- 20:25:49Z  module   "frame":{"colour":{"r":0,"g":170,"b":0},"lit":14254,"total":16384,"reason":"progress"},"last_send":{…"ok":true}
--- 20:25:49Z  panel    "seg":[{"id":0,"start":0,"stop":223,"startY":0,"stopY":64,…,"col":[[0,170,0],…]},
                            {"id":1,"start":223,"stop":256,"startY":0,"stopY":64,…,"col":[[0,0,0],…]}]

--- 20:28:45Z  printer  {"progress":90,"state":"PRINTING",…}
--- 20:28:45Z  module   "frame":{"colour":{"r":0,"g":170,"b":0},"lit":14745,"total":16384,"reason":"progress"},"last_send":{…"ok":true}
--- 20:28:45Z  panel    "seg":[{"id":0,"start":0,"stop":230,"startY":0,"stopY":64,…,"col":[[0,170,0],…]},
                            {"id":1,"start":230,"stop":256,"startY":0,"stopY":64,…,"col":[[0,0,0],…]}]
```

14,254/16,384 × 256 = 222.7, so 223 columns; 14,745/16,384 × 256 = 230.4, so 230. The fill's `stop` moved
with the printer's 87 % → 90 % over those three minutes, and the black remainder shrank from 33 columns to
26. Green is `[0,170,0]`, the state colour for printing.

Two things to know when you read this yourself:

- `GET /json/state` reports the segments and their geometry, not the pixels. The lit range is written
  first and the remainder second, so the read shows the remainder — the black half — and the fill has to be
  worked out from the index it starts at, as above. To see the colours themselves you have to look at the
  panel.
- A read of the panel's pixels over WLED's own websocket (`/ws`, `{"lv":true}`) returned all-zero frames
  during this run, including with a known red patch in a second segment, so **that instrument did not
  work here and the pixel colours below the segment level are unverified** — the geometry above is what
  was measured against the module.

The module's log is worth a look after an install, because a light that is off or out of reach is a
logged line and not a stopped module:

```console
$ docker logs --since 15m prusa_connect 2>&1 | grep wled-printer-status | head -3
… level=INFO msg="wled-printer-status: the light was not updated: wled: http://10.0.0.136/json/state is unreachable: Post \"http://10.0.0.136/json/state\": dial tcp 10.0.0.136:80: connect: no route to host" …
… level=INFO msg="wled-printer-status: the controller drives 16384 LEDs" …
```

Those two lines are the first minute after the restart: the controller was briefly unreachable from the
container's network, the module kept its frame, and when the controller answered it read the geometry and
carried on.

## 8. Removing it

**This section is the removal path, not a run recorded here**: the module was left installed and driving
the panel, which is the demonstration it was installed for. The commands are checked against
`module remove --help` on this build; the readiness line below is what that route answers when the instance
is gone, and it is for the person removing it to confirm.

`module remove` takes the declaration and the installed files away and leaves the operator's own
configuration alone. The argument is the instance — `sink:wled-printer-status` — or the module path, or the
name:

```console
$ docker exec prusa_connect /prusa_connect module remove sink:wled-printer-status
$ docker restart prusa_connect
prusa_connect
$ curl -s localhost:8080/api/v1/readiness
```

`serving` and `declared` dropping back to 3, with `blocked` empty, is the check that the instance is gone
and nothing else was disturbed. Then take away what was copied in for the install — the release directory
and the settings file are not the core's, they are only what the install was given:

```console
$ docker exec prusa_connect rm -rf /config/config.d/wled-release-0.1.0 /config/config.d/wled-settings.json
$ docker exec prusa_connect ls /config/config.d
```

A removal that keeps the release directory costs nothing but leaves a stale copy of a binary inside the
core's config volume, and the next install can silently use it. Remove it.

## 9. `0.4.0`: the same install, with the screens it added

Everything since `0.3.0` is a screen, a link or a line of copy — the Overview screen with its always-on
gap lists, the Lights screen's `Name (address)` heading with both parts links, printer names as links to
their Prusa Connect page, `Last Updated` on Bindings, a Layout press that lands where it is aimed, the
folded-away prose blocks and the dark-mode dropdowns. The store is still schema 7 and the install asks
for the same one permission, so the install below is the same shape as the last one.

**Both halves of the version moved together, in one commit.** `version: 0.4.0` in `module.yaml` and
`extension.Version("0.4.0")` in `main.go` are compared by the core as exact text, and a release whose
manifest disagrees with the process it launches installs and then never starts:

```console
$ grep -n '^version:' module.yaml
17:version: 0.4.0
$ grep -n 'extension.Version' main.go
128:	release = extension.Version("0.4.0")
$ git log --oneline -1
c3ce253 0.4.0, and both halves say so
$ git for-each-ref refs/tags --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.1.0 tag 701d090
v0.2.0 tag 905454f
v0.3.0 tag 962371f
v0.4.0 tag c3ce253
```

The gate on that commit, in `golang:1.26.11` with `CGO_ENABLED=0`: `go build ./...` and `go vet ./...`
clean, `gofmt -l .` silent, `go test ./... -count=1` exit 0 with every package `ok`.

**The release was built from `git archive HEAD`, not from the working tree, and its bundle was rebuilt
in the same act.** `ui/src` changed in every wave since `0.3.0`, and a carried-over `ui/index.js` passes
every checksum while the operator sees the old screens — so the tree was exported, the bundle built from
that export, and the binaries built from the same export:

```console
$ git archive HEAD | tar -x -C ~/prusa/relbuild-c3ce253
$ ln -s ../prusa-connect ~/prusa/relbuild-c3ce253/.core        # go.mod replaces the sdk with ./.core/sdk
$ docker run --rm --user 1000:1000 -e HOME=/tmp -e CI=true \
    -v /home/robchartier/prusa/relbuild-c3ce253:/work \
    -v /tmp/ui-gate.sh:/tmp/ui-gate.sh:ro \
    -w /work node:22-bookworm /bin/sh /tmp/ui-gate.sh
node v22.23.5 / pnpm 11.3.0
✓ Lockfile passes supply-chain policies (130 entries in 1s)
svelte-check found 0 errors and 0 warnings
dist/ui/index.js  250.57 kB │ gzip: 51.51 kB
GATE-OK
```

`/tmp/ui-gate.sh` is a file and always has been — `set -eu`, `corepack enable --install-directory
/tmp/bin`, `pnpm install --frozen-lockfile --store-dir /tmp/pnpm-store`, `pnpm run check`, `pnpm run
build`. Nested quoting through `ssh` is what made an earlier run look like a pnpm failure.

**The two bundle digests differ, and the new screens are in the shipped one:**

```console
$ sha256sum ~/prusa/wled-release-c3ce253/ui/index.js
5ab9236cdee9206dbfc9445a49994e8c1e1158c7331be9fd5caeaeae7810babf  …/ui/index.js      # 250,573 B
$ docker exec prusa_connect sha256sum /config/config.d/modules/wled-printer-status/bundle/ui/index.js
53d175cddda478c91cf148f2d71e393962bac417b091a97035d9e7e8593cd2c5  …/bundle/ui/index.js   # 238,604 B, the 0.3.0 page
$ for s in Overview 'Last Updated' printers/ 'Right now'; do
    printf '%-14s index.js=%s en.json=%s\n' "$s" \
      "$(grep -o -F "$s" release/ui/index.js | wc -l)" \
      "$(grep -o -F "$s" release/ui/locales/en.json | wc -l)"; done
Overview       index.js=0  en.json=2
Last Updated   index.js=0  en.json=1
printers/      index.js=1  en.json=0
Right now      index.js=0  en.json=0
```

The headings are values in the locale file and the link builder is in the JS, which is why they split
across the two — `"screen.right_now": "Overview"` and `"overview.title": "Overview"` at lines 12 and 42,
`"bindings.last_updated": "Last Updated"` at 107, and `printers/${encodeURIComponent(e)}` inside a
`target="_blank"` anchor. The internal key `screen.right_now` is unchanged on purpose: the screen's id is
what the rail and the design record use, and only the words a person reads moved.

**Staged, then installed with no `-settings` and one restart.** The release directory goes in through the
container, because `/config/config.d` is `0700 prusa:prusa`:

```console
$ docker exec prusa_connect mkdir -p /config/config.d/wled-release-c3ce253
$ tar -C ~/prusa/wled-release-c3ce253 -cf - . \
    | docker exec -i prusa_connect tar -xf - -C /config/config.d/wled-release-c3ce253
$ docker exec prusa_connect sh -c 'cd /config/config.d/wled-release-c3ce253 && sha256sum -c checksums.txt'
CHANGELOG.md: OK   LICENSE: OK   module.yaml: OK   README.md: OK
ui/index.js: OK   ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK   wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK   wled-printer-status_windows_amd64.exe: OK
```

`module add` wants a module **path**, not a bare name: `module add wled-printer-status@0.4.0` exits 1
with *"names no namespace … a namespace of one label is not an error domain"*, because the namespace is
derived from the path. The install is:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.4.0 \
    -from /config/config.d/wled-release-c3ce253 -approve
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  connects to 10.0.0.136 port 80,4048 from the process: …     # and 10.0.0.253, both as the manifest declares
  granted     org:local#viewer@sink:wled-printer-status for observe. …
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
```

There is no `-settings`: the manifest declares no options. The store, not the host's settings, is this
module's configuration — the settings are read once as a migration source and never applied again.

```console
$ date -u +%Y-%m-%dT%H:%M:%SZ; docker restart prusa_connect
2026-11-19T21:43:11Z
prusa_connect
$ docker ps --format '{{.Names}}\t{{.Status}}' | grep prusa_connect
prusa_connect      Up 5 seconds (healthy)          # healthy at 21:43:17Z, six seconds after the stop
prusa_connect_db   Up 46 hours (healthy)
```

**What it says about itself, straight after the restart:**

```console
msg="wled-printer-status was asked to stop"
msg="wled-printer-status: gave segment 5 \"Front 2\" back to http://10.0.0.253: pixels 38-48, …"
msg="wled-printer-status 0.4.0 is serving on stdio as pid 15"
msg="wled-printer-status: the set this start runs is the one in this module's own store at
     /config/config.d/module-data/wled-printer-status/config.json, schema version 7 (2 bindings);
     the settings are a migration source and are not applied again"
msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128"
msg="wled-printer-status: watching printer 07e893bb-… and driving segment 5 of http://10.0.0.253, …"
msg="the child process is serving" … plugin_version=0.4.0 contract=1.1.0
     mount=/api/v1/modules/com.github.aux.nothingmn.wled-printer-status
msg="the module's files are serving" … mount=/api/v1/modules/com.github.aux.nothingmn.wled-printer-status/ui/ draws=true
msg=readiness ready=true serving=4 declared=4 …
```

No `was upgraded` line, and there should not be one: `0.3.0` and `0.4.0` both write schema 7, and the
document came through untouched. The store, read out of the volume after the restart:

```console
version 7 | bindings 2 | lights ['morpheus', 'CyberDesk', 'DamonAward'] | layouts [(07e893bb, remaining=True)] | pauses 0
```

Two bindings on the one printer — the panel whole at segment `-1` and brightness 128, the strip on
segment `5` — and three known lights, the third being `DamonAward` at `10.0.0.99`, which has no binding
and is what the Overview's *lights with no printer* list is for. The one layout row still has
`remaining: true`: the operator set time-remaining on deliberately and nothing in this install touched
it. Nothing is paused.

**The proofs, each with its answer:**

| read | answer |
|---|---|
| `GET /status` | `200`, both bindings `PRINTING`, frame `[0,170,0]`, `reason: progress`, `percent 14`, `stale false`, `last_send.ok: true` on both |
| `GET /frames` | `200`, **two** frames: panel 256 × 64 PNG 483 B, strip 10 × 1 PNG 87 B, both `cached: false`, panel lit 2,293/16,384, strip 6/48 |
| `GET /lights` | `200`, `count 3`, `persisted true`, `10.0.0.99 → DamonAward` beside morpheus and CyberDesk |
| `GET /bindings` | `200`, `count 2`, `persisted true`, both ids as the document holds them |
| `GET /pause` | `paused: false`, `pauses: []` |
| `GET …/ui/ui/index.js` | `200`, 250,573 B, `5ab9236c…` — **the shipped file**, byte for byte |
| `GET …/ui/ui/locales/en.json` | `200`, 51,943 B, `ae51f0f4…` — the shipped catalogue |
| `GET /settings/extensions/…` | `200 text/html`, 3,431 B |

The panel's `/json/state` segment is the establishing body in black, because a panel's frame arrives over
DDP and `GET /frames` is the only description of what was drawn; the strip's borrowed segment 5 does show
the module's colour, `[0,170,0]`. That the three lights are all reachable and that the page renders are
the operator's look, not this table's. No identify and no preview was fired — he fires those.

One wrinkle, and it is the same one the last install recorded rather than anything new: the panel's HTTP
is slow. At `21:43:16Z` the module logged `http://10.0.0.136/json/info did not answer in time … context
deadline exceeded`, and nine seconds later it read the geometry and logged *"the controller is a 256x64
panel, so a frame is drawn as a rectangle"*. Both writes report `ok: true`, so the picture is moving;
if the panel ever stops moving, that device's responsiveness is the first thing to look at.

The way back is `/home/robchartier/wled-rollback/ROLLBACK-962371f.md`: the `0.3.0` release directory is
still on the volume as `wled-release-962371f`, its binary is `2a0a9593…`, and both lights were dumped to
`/json/cfg`, `/presets.json` and `/json/state` before anything was installed, every file proved to parse.

## 10. `0.5.0`: the design system, and a store step that changes the way back

Everything since `0.4.0` is the look, plus one screen that got deeper. One token layer maps every colour,
space, radius and type role onto the host's own CSS variables, eight primitives draw from it, and all
seven screens were restyled onto them — so the module follows the instance's light or dark theme with none
of its own colours written down. The Lights screen is three levels now (*Lights*, then In-Use / Available /
Ignored, then one tab per light) and a light can be ignored. **The store moves to schema 8**, which is the
one thing here an operator can trip over: a `0.4.0` build refuses a document this one writes, by name, so
the way back is no longer a binary on its own.

**Both halves of the version moved together, in one commit**, and the changelog gained two entries for
changes that had shipped without one — the look, and a printer drawn as its name and its address:

```console
$ grep -n '^version:' module.yaml
17:version: 0.5.0
$ grep -n 'release = extension.Version' main.go
128:	release = extension.Version("0.5.0")
$ git log --oneline -1
572cc61 0.5.0, and both halves say so
$ git for-each-ref refs/tags --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.1.0 tag 701d090
v0.2.0 tag 905454f
v0.3.0 tag 962371f
v0.4.0 tag c3ce253
v0.5.0 tag 572cc61
```

`v0.5.0` is the annotated tag on the release commit; the four before it sit where they sat. Gates on that
commit, in the containers: `go build ./...` and `go vet ./...` clean, `gofmt -l` silent, `go test ./...
-count=1` with all seven packages `ok`, and `svelte-check found 0 errors and 0 warnings`.

**The release was built from `git archive HEAD`, and its bundle was rebuilt in the same act — by a script
mounted into the container, never by a command with its body in the `ssh` string.** The container's `/tmp`
is not the host's `/tmp`, so a gate written host-side is invisible to a container that expects it:

```console
$ ssh robchartier@10.0.0.160 'cat > /tmp/ui-gate.sh' < ui-gate.sh
$ ssh robchartier@10.0.0.160 'wc -l /tmp/ui-gate.sh'
11 /tmp/ui-gate.sh
$ docker run --rm --user 1000:1000 -e HOME=/tmp -e CI=true \
    -v /home/robchartier/prusa/wled-build-572cc61/src:/work \
    -v /tmp/ui-gate.sh:/tmp/ui-gate.sh:ro -w /work \
    node:22-bookworm /bin/sh /tmp/ui-gate.sh
…          # pnpm install --frozen-lockfile, pnpm run check, pnpm run build — exit 0, or the build stops
```

The gate's own evidence, re-run against the same export with the build step left off, so the check's answer
can be quoted rather than inferred from the exit status:

```console
Already up to date
Done in 417ms using pnpm v11.3.0
$ svelte-check --tsconfig ./tsconfig.json --fail-on-warnings
Getting Svelte diagnostics...

svelte-check found 0 errors and 0 warnings
```

The four binaries came out of the same export in `golang:1.26.11` with `CGO_ENABLED=0` and `-trimpath`;
`file` reads the linux one as *statically linked*, `ldd` answers *not a dynamic executable*. The release
directory is `module.yaml`, `README.md`, `CHANGELOG.md`, `LICENSE`, `ui/` and the four binaries, its
`checksums.txt` covers ten files, and `sha256sum -c` says **OK** for all ten.

**The two bundle digests differ, and the new screens are in the shipped one.** The catalogue is a separate
asset: the words a person reads live in `ui/locales/en.json`, the link builder and the tokens live in
`ui/index.js`, so a single-file grep reads a correct release as broken. Both files, both counts:

```console
$ sha256sum release/ui/index.js release/ui/locales/en.json
2b664c212b22bb1ccfe31d149d81b96364499bc9aaa44677a9d197065b2a5a40  release/ui/index.js        # 289,611 B
6517b85fdda0a296a351d4f2ca8ea184dc8d0e0402ee755de70ef78f51a1d8c9  release/ui/locales/en.json # 54,014 B
$ sha256sum /config/config.d/modules/wled-printer-status/bundle/ui/index.js   # what 0.4.0 served
5ab9236cdee9206dbfc9445a49994e8c1e1158c7331be9fd5caeaeae7810babf  …/bundle/ui/index.js        # 250,573 B
$ for s in Overview 'Last Updated' 'Right now' --wled-canvas --wled-panel; do
    printf '%-14s index.js=%s en.json=%s\n' "$s" \
      "$(grep -o -F -- "$s" release/ui/index.js | wc -l)" \
      "$(grep -o -F -- "$s" release/ui/locales/en.json | wc -l)"; done
Overview       index.js=0  en.json=3
Last Updated   index.js=0  en.json=1
Right now      index.js=0  en.json=0
--wled-canvas  index.js=1  en.json=0
--wled-panel   index.js=1  en.json=0
```

`Overview` and `Last Updated` are catalogue values; `Right now` is in neither file; the two token variables
are in the JS, which is the new UI's own evidence that the restyle shipped rather than a restyled mockup.

**Staged through the container, installed with no `-settings` and one restart.** `/config/config.d` is
`0700 prusa:prusa`, so the release goes in with `docker cp` rather than a host-side copy. The files land
owned by the build uid (`1000`) because the container's root is remapped and cannot `chown` them; they are
world-readable and mode `755` on the binaries, which is what the module user needs — proved by reading the
manifest and both bundle files back **as** that user before installing.

```console
$ docker cp ~/prusa/wled-build-572cc61/release prusa_connect:/config/config.d/wled-release-572cc61
$ docker exec prusa_connect sh -c 'cd /config/config.d/wled-release-572cc61 && sha256sum -c checksums.txt'
CHANGELOG.md: OK   LICENSE: OK   module.yaml: OK   README.md: OK
ui/index.js: OK    ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK   wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK    wled-printer-status_windows_amd64.exe: OK
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.5.0 \
    -from /config/config.d/wled-release-572cc61 -approve
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  connects to 10.0.0.136 port 80,4048 from the process: …    # and 10.0.0.253, both as the manifest declares
  granted     org:local#viewer@sink:wled-printer-status for observe. …
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
```

The full namespace is required — `module add wled-printer-status@0.5.0` exits 1 with *"names no
namespace"* — and there is no `-settings`, because the manifest declares no options and the store is this
module's configuration.

```console
$ date -u +%H:%M:%SZ; docker restart prusa_connect; date -u +%H:%M:%SZ
22:52:26Z
prusa_connect
22:52:27Z
$ docker ps --filter name=prusa_connect --format '{{.Names}}  {{.Status}}'
prusa_connect  Up 30 seconds (healthy)
$ docker restart prusa_connect   # and that was the only one this install ran
```

**What it says about itself, straight after that restart** — and this time there *is* a `was upgraded`
line, because the schema moved:

```console
msg="wled-printer-status: gave segment 5 \"Front 2\" back to http://10.0.0.253: pixels 38-48, …"
msg="wled-printer-status 0.5.0 is serving on stdio as pid 14"
msg="wled-printer-status: the configuration store at /config/config.d/module-data/wled-printer-status/config.json
     was upgraded from schema version 7 to 8"
msg="wled-printer-status: the set this start runs is the one in this module's own store at
     /config/config.d/module-data/wled-printer-status/config.json, schema version 8 (2 bindings);
     the settings are a migration source and are not applied again"
msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128"
msg="wled-printer-status: watching printer 07e893bb-… and driving segment 5 of http://10.0.0.253, …"
msg="the child process is serving" … plugin_version=0.5.0 contract=1.1.0
     mount=/api/v1/modules/com.github.aux.nothingmn.wled-printer-status
msg="the module's files are serving" … mount=…/ui/ draws=true
msg=readiness ready=true serving=7 declared=7 …
```

The store across that start, read out of the volume before and after:

```console
before: version 7 | bindings 2 | lights 3 | layouts 1 | pauses 0 | sha256 884e841d…
after : version 8 | bindings 2 | lights 3 | layouts 1 | pauses 0 | sha256 a0bfcb81…
        layout rows: [binding 07e893bb…, remaining=True, percent=True]
        lights: 10.0.0.136 ignored=False | 10.0.0.253 ignored=False | 10.0.0.99 ignored=False
```

Two bindings on the one printer — the panel whole at segment `-1` and brightness 128, the strip on segment
`5` — three known lights, and the operator's single layout row still carrying `remaining: true`. Nothing
is paused. The step added the `ignored` flag to each light and changed no value.

**The proofs, each with its answer:**

| read | answer |
|---|---|
| `GET /status` | `200`, both bindings `PRINTING`, frame `[0,170,0]`, `reason: progress`, `percent 85`, `remaining_seconds 960`, `stale false`, `last_send.ok: true` on both |
| `GET /frames` | `200`, **two** frames: panel 256 × 64, strip 10 × 1, both `reason: progress`, `percent 85` |
| `GET /lights` | `200`, `count 3`, `persisted true` — `morpheus` 10.0.0.136, `CyberDesk` 10.0.0.253, `DamonAward` 10.0.0.99, every one `ignored: false` |
| `GET /bindings` | `200`, `count 2`, both ids as the document holds them |
| `GET /pause` | `paused: false`, `pauses: []` |
| `GET …/ui/ui/index.js` | `200`, 289,611 B, `2b664c21…` — **the shipped file**, byte for byte |
| `GET …/ui/ui/locales/en.json` | `200`, 54,014 B, `6517b85f…` — the shipped catalogue |
| `GET /settings/extensions/…` | `200 text/html`, 3,431 B |
| the strip itself, `GET http://10.0.0.253/json/state` | segment 5 `on: true`, `col: [[0,170,0], …]`, pixels 38–46, so the borrowed segment is showing the module's colour |

The panel's frame arrives over DDP, so `GET /frames` is the only description of what it is drawing; its
`/json/state` segment stays the establishing body in black and is not evidence either way. No identify and
no preview was fired, and nothing was cleared — the operator fires and clears those himself.

One observation, recorded because it is in this restart's log and is not this release's doing:
`modules promise more memory than the pool holds promised_mib=3168 pool_mib=1536`. The module's own ask is
unchanged at 32 MiB, which is its measured high-water mark plus headroom; the figure is the sum over six
installed modules against the instance's pool, and it appeared before this install as well.

The way back is `/home/robchartier/wled-rollback/ROLLBACK-c3ce253.md`: the `0.4.0` release is still on the
volume as `wled-release-c3ce253`, its binary is `7985ed85…` and its bundle `5ab9236c…`, and **that document
has two halves because this release has two** — the `module add` line and the schema-7 store copy. Restoring
the binary alone leaves the module installed and not starting.

## 11. `0.6.0`: the zone in this module's store, and a store step to 9

Everything since `0.5.0` is one capability and the way back to it: a brightness window and a panel's ends
line both needed an IANA zone, and since `0.4.0` took the manifest's `options` out there was nowhere to put
one — so the zone moved into this module's own store, the Overview screen sets it, and `POST /refresh`
pushes the current picture to every light on demand. **The store moves to schema 9**, which is the one thing
here an operator can trip over: a `0.5.x` build refuses a document this one writes, by name, so the way back
is not a binary on its own.

**Both halves of the version moved together** and the release was built from `git archive HEAD`:

```console
$ grep -n '^version:' module.yaml
17:version: 0.6.0
$ grep -n 'release = extension.Version' main.go
128:\trelease = extension.Version("0.6.0")
$ git log --oneline -1
f7d1d2a Refresh everything writes every binding from the reading taken now, and says what each light did
```

Gates on that export, in the containers: `go build ./...` exit 0, `go vet ./...` exit 0, `gofmt -l` silent,
`go test ./... -count=1` with all seven packages `ok`, and `svelte-check found 0 errors and 0 warnings`. The
UI bundle was **built fresh in the same act** (`pnpm install --frozen-lockfile`, `check`, `build`) — 303,281 B,
`c099ec52…` against the 289,611 B `2b664c21…` that `0.5.0` shipped.

**Staged through the container, installed with no `-settings`, one restart.** `/config/config.d` is
`0700 prusa:prusa`, so the release went in with `docker cp` and was verified as the core's own uid before the
install read it:

```console
$ docker cp ~/prusa/wled-build-f7d1d2a/release prusa_connect:/config/config.d/wled-release-f7d1d2a
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-f7d1d2a && sha256sum -c checksums.txt'
… ten lines, every one OK, EXIT=0
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.6.0 \
    -from /config/config.d/wled-release-f7d1d2a -approve
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  checksums   10 files verified against checksums.txt
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
$ date -u +%H:%M:%SZ; docker restart prusa_connect; date -u +%H:%M:%SZ
00:30:18Z
prusa_connect
00:30:19Z
```

**What it says about itself, straight after that restart** — the `was upgraded` line is the schema step:

```console
msg="wled-printer-status 0.6.0 is serving on stdio as pid 61"
msg="wled-printer-status: the configuration store at /config/config.d/module-data/wled-printer-status/config.json
     was upgraded from schema version 8 to 9"
msg="wled-printer-status: the set this start runs is the one in this module's own store … schema version 9
     (2 bindings); the settings are a migration source and are not applied again"
msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128"
msg="wled-printer-status: watching printer 07e893bb-… and driving segment 2 of http://10.0.0.253,
     leaving its other segments and its brightness and power alone"
msg="the child process is serving" … plugin_version=0.6.0 contract=1.1.0
     mount=/api/v1/modules/com.github.aux.nothingmn.wled-printer-status
msg=readiness ready=true serving=7 declared=7 …
```

The store across that start, read out of the volume before and after:

```console
before: version 8 | bindings 2 | lights 3 | layouts 1 | moments 2 | sha256 7e294586…
after : version 9 | bindings 2 | lights 3 | layouts 1 | moments 2 | sha256 008e086f…
        timezone "" then "America/Denver", timezone_origin "operator"
```

Both bindings survived — the panel whole at segment `-1` with brightness 128, the strip on segment `2` — and
so did the three known lights (`morpheus`, `CyberDesk` unignored, `DamonAward` ignored) and the two moments.
The step added an empty zone and changed no value.

**The proofs, each with its answer:**

| read | answer |
|---|---|
| `GET /status` | `200`, `build` `{"version":"0.6.0","contract":1,"store_schema":9,"repository":"https://github.com/nothingmn/wled-printer-status"}`, both bindings `ATTENTION`, colour `[210,165,0]`, `percent 64`, `stale false`, `last_send.ok: true` on both |
| `GET /timezone` before the write | `origin: none`, `timezone: ""`, `stored: false` — nothing had captured a browser zone |
| `PUT /timezone {"timezone":"America/Denver","source":"operator"}` | `200`, `origin: store`, `source: operator`, `stored: true`, `persisted: true`; `GET` then repeats `America/Denver` |
| `GET …/ui/ui/index.js` | `200`, 303,281 B, `c099ec52…` — **byte-identical to the built bundle** (`cmp`, exit 0) |
| `GET …/ui/ui/locales/en.json` | `200`, 56,812 B, `bb70766f…` — byte-identical to the built one |
| the strip itself, `GET http://10.0.0.253/json/state` | segment 2 `"Front 1"` `on: true`, `col: [[210,165,0],…]`, pixels 14–20, so the borrowed segment is showing the module's colour |
| `POST /refresh` | `200`, `count 2`, `refreshed 2`, `skipped 0`, `failed 0`: panel `outcome: refreshed, wrote: pixels`, strip `outcome: refreshed, wrote: segments` |

**The panel is proved by its frame, not by its state.** A panel is painted over DDP, so its own
`/json/state` keeps the black establishing body (`col [[0,0,0]]`) and is not evidence either way — the same
finding as the `0.5.0` run. What says it is being driven is `last_send.ok: true` on a beat of seconds and
the composed frame: `GET /frames` returns a 256 × 64 picture for it. What the picture carries is the row's
own business, and this binding's row has `ends: false`: the picture is the bar, `64%`, `39M` and
`HERMES MK4`, with no end time among them.

**The ends line does not fit the layout the binding holds, and that is worth knowing before pressing the
toggle.** The row has `percent_scale: 5`, `bar_rows: 12`, `remaining: true` and `printer_name: true`.
Turning `ends` on makes three lines, and `/frames` refused the whole picture rather than cropping it:

```
This frame could not be drawn: … time remaining, the time it ends at and the printer's name are on, and this
panel is 64 rows high with a 12-row bar, which leaves 52 rows for the text; the digits at scale 5 take 35 of
them, so 2 of the 3 fit … A percent_scale of 3 would take all 3.
```

The line does fit at `percent_scale: 3`: the frame composes at 256 × 64 and the decoded PNG then shows the
bar, `64%`, `39M`, `ENDS 18:10` and `HERMES MK4`, `18:10` being right for a sweep at `00:31Z` on a Denver
evening at `MST (UTC−7)` with 39 minutes left. **That was a setting change and not a property of the
release, and it was put back.** The ends line is the operator's to switch on, and it costs him the larger
digits to have it: the row went back to `ends: false` with `percent_scale: 5`, and `GET /frames` composes
the panel at 256 × 64 with `64%` in the larger digits and `39M` and `HERMES MK4` beneath them.

The way back is `/home/robchartier/wled-rollback/0.6.0-572cc61/ROLLBACK-0.6.0-572cc61.md`: the `0.5.0`
release is still on the volume as `wled-release-572cc61`, its binary is `7760db0f…` and its bundle
`2b664c21…`, and **that document has two halves because this release has two** — the schema-8 store copy and
the `module add` line. Restoring the binary alone leaves the module installed and not starting.

## 12. `0.7.0`: the clock on a layout row, and a store step to 10

Everything since `0.6.0` is one toggle and the way back to it: a layout row writes its wall time on a
12-hour or a 24-hour clock, and it is the row's own key — `clock` — rather than a setting for the instance,
because two panels showing two machines are read by two people. **The store moves to schema 10**, and this is
the only step so far that writes nothing at all on a row: a version 9 document has no field to put a format
in, an absent `clock` reads as 24-hour, so the upgrade cannot change what a panel draws. The way back is
still two halves, because a `0.6.0` build refuses a document this one writes, by number.

**Both halves of the version moved together, and the release was built from `git archive HEAD`.** Three
commits make up the release: the `0.6.0` record, the toggle, and one removal — the browser harness that the
toggle's own wave had committed under `ui/harness-clock/`, six files that mount the screens against a stub
transport in Chromium, are not part of the bundle any install serves, and need an unpinned Playwright to run
at all:

```console
$ grep -n '^version:' module.yaml
17:version: 0.7.0
$ grep -n 'release = extension.Version' main.go
128:	release = extension.Version("0.7.0")
$ git log --oneline -3
8e61d04 The clock harness is not the repository's to carry
e7dd56d A layout writes its wall time on a 12- or 24-hour clock, and the store moves to schema 10
0575511 The 0.6.0 install, recorded
$ git for-each-ref refs/tags --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.1.0 tag 701d090
v0.2.0 tag 905454f
v0.3.0 tag 962371f
v0.4.0 tag c3ce253
v0.5.0 tag 572cc61
```

**No tag was made for `0.7.0`**, so this release is named by its commit `8e61d04` and nothing else;
`v0.5.0` is still the last tag on the repository. The harness removal is the last commit, not the toggle's,
and the gates were re-run on that commit rather than before it — removing files can break an import.

**The gates, run on `8e61d04` with no tracked file dirty** (`HEAD=8e61d04 dirty=0`), in the containers:

```console
GATE[build] exit=0
GATE[vet] exit=0
GATE[gofmt] exit=0
ok  	github.com/nothingmn/wled-printer-status	6.111s
ok  	github.com/nothingmn/wled-printer-status/internal/ddp	0.006s
ok  	…/internal/matrix, /internal/printer, /internal/render, /internal/text, /internal/wled — all ok
GATE[test] exit=0
… the same seven packages again under -race, all ok
GATE[race] exit=0
$ svelte-check --tsconfig ./tsconfig.json --fail-on-warnings
svelte-check found 0 errors and 0 warnings
CHECK_EXIT=0
$ vite build
dist/ui/index.js  307.82 kB │ gzip: 59.44 kB
✓ built in 816ms
BUILD_EXIT=0
```

**That 307,822 B build is not the release, and the difference is worth stating rather than smoothing over.**
The operator's tree carries two untracked source files, `ui/src/disclosure.svelte` and
`ui/src/overview.orig.svelte`, that `git archive HEAD` does not carry; a build inside the tree is 1,794 B
larger than the one that shipped. Built from the export instead, the bundle reproduces exactly:

```console
$ docker run … -w /home/robchartier/prusa/wled-build-8e61d04/src/ui node:22-bookworm \
    sh -c '… pnpm install --frozen-lockfile; pnpm run build; sha256sum dist/ui/index.js; ls -l dist/ui/index.js'
81e4683b9349c7f9e40dc0a486e121a9239346f058fd235f92628b61905f6592  dist/ui/index.js
-rw-r--r--. 1 node node 306028 …  dist/ui/index.js
```

So the shipped bundle is `81e4683b…` at 306,028 B, against `0.6.0`'s `c099ec52…` at 303,281 B. The four
binaries came out of the same export in `golang:1.26.11` with `CGO_ENABLED=0` and `-trimpath`; the linux one
is 12,005,586 B and hashes to `a162b7ca…`, against `0.6.0`'s 11,991,922 B and `05c503b0…`. The release
directory is the same ten files as before — `module.yaml`, `README.md`, `CHANGELOG.md`, `LICENSE`, `ui/`, four
binaries, `checksums.txt` — and `sha256sum -c` reports **OK for all ten, exit 0**, in the build directory and
again in the directory the core read it from:

```console
$ docker exec prusa_connect sh -c 'cd /config/config.d/wled-release-8e61d04 && sha256sum -c checksums.txt; echo EXIT=$?'
module.yaml: OK   README.md: OK   CHANGELOG.md: OK   LICENSE: OK
ui/index.js: OK   ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK   wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK    wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**Staged into the volume, installed with no `-settings`, one restart.** `/config/config.d` is
`0700 prusa:prusa`, so the release went in through the container rather than a host-side copy, and the
manifest the install read says `version: 0.7.0`. The install is one line:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.7.0 \
    -from /config/config.d/wled-release-8e61d04 -approve
$ docker exec prusa_connect /prusa_connect module list | grep wled
sink:wled-printer-status  com.github.aux.nothingmn.wled-printer-status/wled-printer-status  service  true  true  overlay  config/config.d/modules/wled-printer-status/bin
```

**`module add`'s own summary was not captured to a file this time, so it is not quoted here.** What the
install wrote is in the declaration and the lock, and both were read back afterwards — this is the record
`0.6.0`'s entry quotes from the terminal instead:

```json
"module":  { "version": "0.7.0", "constraint": "0.7.0",
             "source": "/config/config.d/wled-release-8e61d04",
             "asked": { "permissions": ["observe"], "memory_mib": 32, "data": true } },
"service": { "checksum": "sha256:a162b7ca…", "contract_major": 1,
             "assets": { "path": "config/config.d/modules/wled-printer-status/bundle",
                         "checksum": "sha256:3ecc202a…" } },
"enabled": true, "runtime": "service"
```

The lock file's entry for the namespace, read out of `/config/config.d/modules.lock.json`:

```console
namespace   com.github.aux.nothingmn.wled-printer-status
version     0.7.0
constraint  0.7.0
source      /config/config.d/wled-release-8e61d04
digest      none — the entry names a directory on this volume, not a download URL
```

**One restart, and it was the core's** — every module comes back with it, which is why the install is a
single restart and not a restart per module. The module was asked to stop at `01:00:34.729Z`,
the container's `StartedAt` is `01:00:35.066Z`, and the module was serving `0.7.0` 1.8 seconds later:

```console
msg="wled-printer-status was asked to stop"
msg="wled-printer-status: gave segment 2 \"Front 1\" back to http://10.0.0.253: pixels 14-24, colour
     8,255,0 0,0,0 0,0,0, effect 102, brightness 255"
msg="wled-printer-status 0.7.0 is serving on stdio as pid 60"
msg="wled-printer-status: the configuration store at /config/config.d/module-data/wled-printer-status/config.json
     was upgraded from schema version 9 to 10"
msg="wled-printer-status: the set this start runs is the one in this module's own store … schema version 10
     (2 bindings); the settings are a migration source and are not applied again"
msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128"
msg="wled-printer-status: watching printer 07e893bb-… and driving segment 2 of http://10.0.0.253,
     leaving its other segments and its brightness and power alone"
msg="the child process is serving" … plugin_version=0.7.0 contract=1.1.0
     mount=/api/v1/modules/com.github.aux.nothingmn.wled-printer-status
msg=readiness ready=true serving=7 declared=7 …
```

**The store across that start, and the step wrote nothing.** Before and after, read out of the volume:

```console
before: version  9 | bindings 2 | lights 3 | layouts 1 | moments 2 | windows 0 | pauses 0
        2,232 B, sha256 497f5dec…
after : version 10 | bindings 2 | lights 3 | layouts 1 | moments 2 | windows 0 | pauses 0
        2,233 B, sha256 6f417052…
```

Diffed, the two documents differ on one line and on nothing else:

```console
--- the document as version 9 wrote it
+++ the document as version 10 wrote it
@@ -91,3 +91,3 @@
  "timezone_origin": "operator",
- "version": 9,
+ "version": 10,
  "windows": []
```

The version byte is the step, and it costs one byte of file. The operator's zone is untouched —
`timezone "America/Vancouver"`, `timezone_origin "operator"` — and so is his layout row, key for key:
`bar`, `bar_band: top`, `bar_rows: 12`, `percent: true`, `percent_scale: 5`, `name: true`,
`printer_name: true`, `remaining: true`, `ends: false`, temperatures/elapsed/material/layer `false`,
rotation `take-turns` at 15 s. Both bindings and all three lights survived as they were (`morpheus` and
`CyberDesk` unignored, `DamonAward` ignored), and both moments. **The row does not gain a `clock` key**, which
is what "the step writes nothing" means here: the row answers `clock: 24-hour` from the default, not from the
document, and `clock_origin: default` is the route saying so.

**The proofs, each with its answer:**

| read | answer |
|---|---|
| `GET /status` | `200`, `build` `{"version":"0.7.0","contract":1,"store_schema":10,"repository":"https://github.com/nothingmn/wled-printer-status"}`, both bindings `ATTENTION`, colour `[210,165,0]`, `percent 64`, `remaining_seconds 2340`, `stale false`, `last_send.ok: true` on both |
| `GET /frames` | `200`, **two** frames: panel 256 × 64 (PNG 646 B), strip 10 × 1 (PNG 88 B), both `reason: progress`, `percent 64` |
| `GET /bindings` | `200`, `count 2` — `07e893bb-…` at `-1` and `07e893bb-…@10.0.0.253:whole` at segment `2`, as the document holds them |
| `GET /bindings/07e893bb-…/layout` | `200`, `origin: store`, `overridden: true`, `clock: 24-hour`, `clock_origin: default`, `zone: America/Vancouver`, and the row's own values above |
| `GET …/@10.0.0.253:whole/layout` | `200`, `origin: default`, `overridden: false`, `clock: 24-hour`, `clock_origin: default` — the strip still has no row of its own |
| `GET /timezone` | `200`, `America/Vancouver`, `origin: store`, `source: operator`, `stored: true`, `persisted: true` |
| `GET …/ui/ui/index.js` | `200`, 306,028 B, `81e4683b…` — **byte-identical to the built bundle** (`cmp`, exit 0) and to the file in the staged release |
| `GET …/ui/ui/locales/en.json` | `200`, 57,360 B, `0d72ca5f…` — the shipped catalogue |
| the strip itself, `GET http://10.0.0.253/json/state` | segment 2 `"Front 1"` `on: true`, `col: [[210,165,0], …]`, so the borrowed segment is showing the module's colour |

**The 12-hour clock has never been seen on the panel, and this release draws no wall time at all right now.**
Turning the clock to 12-hour means writing the operator's layout row, and that write was not made: no live
12-hour render was performed, by rule, so `ENDS 6:10 PM` has not been put on either light. The panel's row
also holds `ends: false`, and the ends line is the only line the clock writes — the decoded 256 × 64 frame
carries a top bar filled to 64%, then `64%`, `39M` and `HERMES MK4`, and no time of day anywhere in it. What
is proved is the value and where it came from: `clock: 24-hour` with `clock_origin: default` on both
bindings, which is also how a document that names no clock is read.

**`POST /refresh` was skipped in this deploy, by rule** — it writes the current picture to every light, and a
deploy's proofs are reads. The log carries no refresh line since the restart (`grep` count 0), which is
consistent with that and is the absence of evidence rather than proof of it; what the route does is `0.6.0`'s
business and its entry records the one run it had.

**Two numbers here do not agree with the record above, and neither was written by this install.** The
`0.6.0` entry closes with a schema-9 document at `008e086f…` holding `America/Denver`; the document this
install stepped is `497f5dec…` holding `America/Vancouver`, still `timezone_origin: operator`. So the store
moved between that reading and this deploy, and the zone is one of the things that moved; the record cannot
say what else did, and this install wrote neither value. The other is the strip: the borrow line this start
printed says segment 2 is `pixels 14-24`, which is what the module's own snapshot of that light taken at
`2026-11-19T18:39:03Z` holds, while the controller answers `start 14 stop 20` — and `0.6.0`'s entry already
recorded `14-20` at `00:31Z`. The controller's answer is the light's; the log line is the snapshot's.

The way back is `/home/robchartier/wled-rollback/0.7.0-e7dd56d/ROLLBACK-0.7.0-e7dd56d.md`: the `0.6.0`
release is still on the volume as `wled-release-f7d1d2a`, its binary is `05c503b0…` and its bundle
`c099ec52…`, and **that document has two halves because this release has two** — the schema-9 store copy and
the `module add` line. Restoring the binary alone leaves the module installed and not starting. One thing in
it is worth naming here: it says the release it preceded was built from `e7dd56d`, while the directory that
was actually installed, and the declaration that names it, read `wled-release-8e61d04`. Both commits carry
`0.7.0` and differ only by the harness removal, which is in no bundle; the archive is of `0.6.0`, so the
restore is the same either way. The two do not agree, and that is recorded rather than tidied.

## 13. `0.9.0`: five declared addresses, and a settings change that restarts the module only

Everything since `0.7.0` is one shape and the way back to it. The marketplace refused `0.8.0` because the
process connects to WLED controllers and the manifest declared no `egress`; the format cannot name a host a
module learns at run time, and has no form for a list, so this release adopts the shape it does support:
five `url` options, `light1_address` to `light5_address`, each with one `egress` entry on ports 80 and 4048
from the process. Those five values are then the whole of the address set — the module reads them from its
own settings on every pass, and a binding, a light row or a route naming any other address is not driven,
not probed and never written to. The Lights screen stops adding and removing lights and draws the five
slots instead; `POST /lights` and `DELETE /lights/{name}` are gone, and `GET /lights` answers `slots` and
`slot_count`. **The store does not step**: `storeVersion` is `10`, the number `0.7.0` wrote, so nothing here
is refused by an older build for its version — the way back is still two halves, because this release's
declaration carries `options` and `checks` that `0.7.0`'s code cannot read.

**Both halves of the version moved together, and the release was built from `git archive`.** The tag is
annotated and points at this commit:

```console
$ grep -n '^version:' module.yaml
17:version: 0.9.0
$ grep -n 'release = extension.Version' main.go
129:	release = extension.Version("0.9.0")
$ git log --oneline -1
987fb81 Declare the five light addresses, and reach nothing else
$ git for-each-ref refs/tags/v0.9.0 --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.9.0 tag 987fb81
```

The four gates and the race run were made in the containers against this commit before the build, as
every release here has been. Unlike §12 this record does not carry their output: the transcript was not captured
to a file, so what follows is the release they produced and the install that followed it, and nothing about
the gates is claimed beyond that they were run.

**The release directory is the same ten files as `0.7.0`, and `sha256sum -c` reports OK for all ten** —
verified in the container, as the core's own uid, in the directory the install read:

```console
$ docker exec prusa_connect sh -c 'cd /config/config.d/wled-release-987fb81 && sha256sum -c checksums.txt; echo EXIT=$?'
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

The linux binary is 12,060,486 B and hashes to `01db3056…`, against `0.7.0`'s 12,005,586 B and `a162b7ca…`.
The shipped bundle is `800e3992…` at 305,175 B, against `81e4683b…` at 306,028 B, so 853 B smaller than
`0.7.0`'s; nothing here measured why, and the two screens differ in both directions. `ui/locales/en.json` is
`e99a4ced…` at 57,406 B.

**Staged through the container, installed with `-settings`, one restart.** `/config/config.d` is
`0700 prusa:prusa`, so both the release and the settings document went in with `docker cp`, and the
settings file was read from inside the container like the release:

```console
$ cat wled-settings-987fb81.json
{
  "light1_address": "http://10.0.0.136",
  "light2_address": "http://10.0.0.253",
  "light3_address": "",
  "light4_address": "",
  "light5_address": ""
}
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.9.0 \
    -from /config/config.d/wled-release-987fb81 \
    -settings /config/config.d/wled-settings-987fb81.json -approve
```

The flag is `-approve`; `module add -h` lists no `-accept`, and a line carrying one fails before it reads
anything. **That command's own stdout was not captured to a file, so it is not quoted here** — the `0.7.0`
entry above is the one that quotes it from the terminal. What it read and what it wrote were both read
back afterwards. It read five egress entries, one per option, each naming that option and ports 80 and
4048 from the process — the manifest's `egress` block is those five lines — and two checks this release
adds, `configure_resource` and `operate_resource`, which are what its write routes ask the host about the
person in the request:

```json
"module": { "asked": { "permissions": ["observe"],
                       "checks": ["configure_resource", "operate_resource"],
                       "memory_mib": 32, "data": true },
            "title": "WLED Printer Status", "version": "0.9.0",
            "options": [ { "key": "light1_address", "type": "url", … }, … five ] },
"config": { "light1_address": "http://10.0.0.136", "light2_address": "http://10.0.0.253",
            "light3_address": "", "light4_address": "", "light5_address": "" },
"enabled": true, "runtime": "service", "generation": 31
```

**One restart, and it was the core's**: it was asked to stop at `18:10:43.750Z`, the container answered
`StartedAt=2026-11-23T18:10:44.294Z`, and the module was serving `0.9.0` 675 ms after that:

```console
msg="wled-printer-status was asked to stop"
msg="wled-printer-status: gave segment 2 \"Front 1\" back to http://10.0.0.253: pixels 14-24, colour
     8,255,0 0,0,0 0,0,0, effect 102, brightness 255"
msg="wled-printer-status 0.9.0 is serving on stdio as pid 23"
msg="wled-printer-status: the set this start runs is the one in this module's own store at
     /config/config.d/module-data/wled-printer-status/config.json, schema version 10 (2 bindings);
     the settings are a migration source and are not applied again"
msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at brightness 128"
msg="wled-printer-status: watching printer 07e893bb-… and driving segment 2 of http://10.0.0.253,
     leaving its other segments and its brightness and power alone"
msg="the child process is serving" … plugin_version=0.9.0 contract=1.1.0
     mount=/api/v1/modules/com.github.aux.nothingmn.wled-printer-status
msg=readiness ready=true serving=6 declared=6 …
```

**There is no upgrade line, and its absence is the record.** `grep -c "was upgraded"` over the log since
that start answers 0, and the store is byte-identical to the copy archived before the install — schema
`10`, 2,259 B, `sha256 c80b4238…`, the same hash the rollback document carries. So the settings document
was a migration source for a store that already had everything in it, which is exactly what the start line
says.

**The proofs, each with its answer**, read at `18:19Z` with a print running:

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.9.0","contract":1,"store_schema":10,"repository":"https://github.com/nothingmn/wled-printer-status"}`, **two** bindings, `last_send.ok: true` on both, panel frame `progress` at `5%` of 16,384 pixels and strip frame `progress` at `5%` of 48 |
| `GET …/lights` | `200`, `slot_count: 5` — slots 1 and 2 filled (`http://10.0.0.136` `morpheus`, `14.7.0-mdev`, 16,384 pixels, panel; `http://10.0.0.253` `CyberDesk`, `16.0.1`, 48 pixels, strip), slots 3, 4 and 5 empty with the sentence saying where an address is filled in |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 6 declared 6`, `blocked: []`, this module `ready` |
| the store | `version 10`, 2,259 B, `c80b4238…` — unchanged from before the install |

**A settings change restarts the module process and not the core, and that was tested rather than assumed.**
The instance's record for this module was written twice, the way a settings save writes it: first with
`light3_address` filled with `http://127.0.0.1`, then back to `""`. Each write made the host restart the
child, and neither touched the container:

```console
fill    record generation 32, child stopped 18:12:02.154, "0.9.0 is serving on stdio as pid 152" 18:12:02.668,
        readiness serving=6 declared=6 at 18:12:03.494
empty   record generation 33, child stopped 18:12:16.122, "0.9.0 is serving on stdio as pid 166" 18:12:18.232,
        readiness serving=6 declared=6 at 18:12:18.494
        and, in the gap: msg="a module refused a request" path=/frames
        error="core.internal/RESOURCE_NOT_READY: sink:wled-printer-status is stopping"
        (the same for /pause and /printers, at 18:12:17.228Z)
```

The container's `StartedAt` stayed `18:10:44.294Z` across both, so the core never restarted; the module
child was serving again 0.5 s after the first stop and 2.1 s after the second, readiness was back at 6
half a second later still, and a page open through either saw one `RESOURCE_NOT_READY` per route in flight. Filling a slot that names no
light changed nothing else: the two bindings, the three known lights, the layout row and the moments all
survived both restarts unchanged.

**`egress` is not persisted in the instance's `resources.json` on this build.** `grep -c egress` over that
file answers `0` on an install whose manifest declares five entries and whose prompt read all five. The
declaration keeps the `config`, the permissions, the checks and the memory budget; the network reach lives
in the release's manifest and nowhere else, so the record cannot be read as evidence for it.

The way back is `/home/robchartier/wled-rollback/0.9.0-987fb81/ROLLBACK-987fb81.md`: the `0.7.0` release is
still on the volume as `wled-release-8e61d04`, its binary is `a162b7ca…` and its bundle `3ecc202a…`, and
**that document has two halves because going back is two acts** — the schema-10 store copy and the
`module add` line — followed by one restart. `0.9.0` does not step the schema, so the store half is there
because a write made during this deploy would otherwise survive a rollback, not because the number moved.

## 14. `0.9.1`: read as the caller, and a light on plain http only

Everything since `0.9.0` is one fix under the same declaration. Every read route now asks the core which
printers the person making the request may see and answers with that person's own printers, so a viewer who
could open the extension no longer reads the whole fleet; the driver, the bindings and the five declared
addresses are untouched. A light address is accepted only as plain `http` on port 80 — `https://`, a port of
its own or a path is refused in words that name the two ports the manifest declares — so nothing this
release dials sits outside what the core approved. **The store does not step**: `storeVersion` is `10`
before and after, the number `0.7.0` wrote, and no upgrade line appears in the log.

**Both halves of the version moved together.** The tag is annotated and points at this commit:

```console
$ grep -n '^version:' module.yaml
17:version: 0.9.1
$ grep -n 'release = extension.Version' main.go
129:	release = extension.Version("0.9.1")
$ git log --oneline -1
5de8f74 0.9.1: read as the caller, and accept only http on port 80
$ git for-each-ref refs/tags/v0.9.1 --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.9.1 tag 5de8f74
```

**The manifest is `0.9.0`'s shape, and the declaration this install wrote is that manifest read back.**
Five `options`, `light1_address` to `light5_address`, each a `url`; and five `egress` entries, one per
option, each `from: process` on ports 80 and 4048. The instance's `resources.json` holds the five options,
the two checks `configure_resource` and `operate_resource`, `permissions: [observe]`, `memory_mib: 32` and
the five slot values under `"version": "0.9.1"` and `"source": "/config/config.d/wled-release-5de8f74"`,
so the declaration is not a claim about the manifest — it is the manifest the host stored.

`/home/robchartier/prusa/build-5de8f74.log` carries step 2's gates for this commit — `build=0`, `vet=0`,
`gofmt=clean`, seven packages of tests, and the UI check at `0 errors and 0 warnings` — and it carries no
`-race` run, so none is claimed here.

**The release directory is the same ten files as `0.9.0`, and `sha256sum -c` reports OK for all ten as the
core's own uid.** `docker exec -u 10001` prints `10001` first, so the read is made as the account that
serves the module and not as root:

```console
$ docker exec -u 10001 prusa_connect sh -c 'id -u; cd /config/config.d/wled-release-5de8f74 && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**The linux binary is `2ca5f5b9…` at 12,103,805 B, against `0.9.0`'s `01db3056…` at 12,060,486 B**, and the
build log's step 6 carries the same `2ca5f5b966516e4b2e640a7eafa6e74790d2cd733b1555368feb39b484f92e02`
out of `wled-build-5de8f74/release/`, so the digest in the directory the core reads is the one that was
built. **The bundle did not change**: `800e3992…` at 305,175 B, byte-identical to `0.9.0`'s bundle and to
this build's `dist/ui/index.js`. This release moved routes and refusals, not screens; the one UI file that
moved is `ui/locales/en.json`, `19924148…` at 57,608 B against `e99a4ced…` at 57,406 B, which is where the
new refusal sentences live.

**Staged through the container, installed with `-settings`, one restart.** The settings document is on the
volume as `wled-settings-5de8f74.json`, 157 B, `sha256 67708f23…`, and it is the install's whole input:

```console
$ cat /config/config.d/wled-settings-5de8f74.json
{
  "light1_address": "http://10.0.0.136",
  "light2_address": "http://10.0.0.253",
  "light3_address": "",
  "light4_address": "",
  "light5_address": ""
}
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.9.1 \
    -from /config/config.d/wled-release-5de8f74 \
    -settings /config/config.d/wled-settings-5de8f74.json -approve
```

**That command's stdout was not kept on the host, so the lines it printed are not quoted here as freshly
read.** Nothing under `/config/config.d` holds a transcript and the container's log carries no install
line, so `checksums 10 files verified`, one `may check configure_resource` and one
`may check operate_resource` are part of the deploy's own record and cannot be re-read now. Each is
answered by the thing it named, and those were re-read: the ten checksums verify as uid `10001` above, and
the two checks are the `checks` array `resources.json` holds above. What the install wrote, the host's own
document shows — `"version": "0.9.1"`, five options, both checks.

The one restart was `docker restart prusa_connect`, and the container's own clock says so:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}}' prusa_connect
StartedAt=2026-11-27T17:11:25.001499506Z RestartCount=0
```

**The module was serving `0.9.1` two seconds after the container started**, and it borrowed the same
segment back that `0.9.0` had held. These are the container's log lines around that start, filtered by the
strings quoted:

```console
17:11:27.050Z msg="wled-printer-status 0.9.1 is serving on stdio as pid 49"
17:11:27.068Z msg="wled-printer-status: the set this start runs is the one in this module's own store at
              /config/config.d/module-data/wled-printer-status/config.json, schema version 10
              (2 bindings); the settings are a migration source and are not applied again"
17:11:27.068Z msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at
              brightness 128"
17:11:27.068Z msg="wled-printer-status: watching printer 07e893bb-… and driving segment 2 of
              http://10.0.0.253, leaving its other segments and its brightness and power alone"
17:11:27.071Z msg="the child process is serving" … plugin_version=0.9.1 contract=1.1.0
              mount=/api/v1/modules/com.github.aux.nothingmn.wled-printer-status
17:11:27.136Z msg="wled-printer-status: borrowed segment 2 \"Front 1\" from http://10.0.0.253: pixels
              14-24, colour 8,255,0 0,0,0 0,0,0, effect 102, brightness 255; its other segments and the
              controller's own brightness and power are not touched"
17:11:27.199Z msg=readiness ready=true serving=6 declared=6 …
17:11:28.086Z msg="wled-printer-status: the controller is a 256x64 panel, so a frame is drawn as a
              rectangle"
```

**There is no upgrade line, and its absence is the record.** `grep -c "was upgraded"` over the container's
log answers `0`, and the store is byte-identical to the copy archived before the install: schema `10`,
2,259 B, `sha256 c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979` on both, the live
document and the archive's `store/config.json`. The settings document was a migration source for a store
that already had everything in it, which is what the start line says.

**The proofs, each with its answer**, read at `17:13`–`17:14Z` with a print running:

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.9.1","contract":1,"store_schema":10,"repository":"https://github.com/nothingmn/wled-printer-status"}`, **two** bindings, `last_send.ok: true` on both; panel frame 1,146 of 16,384 (`7%`), strip frame 3 of 48 (`7%`), both at colour `0,170,0`, the strip on its own **segment 2** |
| `GET …/lights` | `200`, `slot_count: 5` — slot 1 `http://10.0.0.136` `morpheus` `14.7.0-mdev`, 16,384 pixels, `panel` `256`×`64`; slot 2 `http://10.0.0.253` `CyberDesk` `16.0.1`, 48 pixels, `strip`; slots 3, 4 and 5 empty, each with the sentence saying the address is filled in the extension's own settings |
| `GET …/printers` | `200`, `count: 1`, `total: 1`, `Hermes MK4`, `bound_count: 2` — **the operator's own view is not empty**, which is the check that reading as the caller did not filter the person who owns the printer out of it |
| `GET …/bindings` | `200`, `count: 2`, both rows `Hermes MK4`, one at `http://10.0.0.136` whole with `brightness 128`, one at `http://10.0.0.253` `segment 2` |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 6 declared 6`, `blocked: []`, this module `ready` |
| the store | `version 10`, 2,259 B, `c80b4238…a8979` — unchanged from before the install |

**One write was attempted and refused, and the refusal is this release's other half.** `POST /bindings`
naming `https://127.0.0.1` answered `409`, and both the code and the sentence name the two ports. The
store's hash was taken either side of it and did not move:

```console
$ docker exec prusa_connect sha256sum …/module-data/wled-printer-status/config.json
BEFORE c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
$ curl -s -X POST -H 'Content-Type: application/json' \
    -d '{"printer":"07e893bb-…","controller":"https://127.0.0.1"}' …/bindings
HTTP=409
{"code":"com.github.aux.nothingmn.wled-printer-status/BINDING_REFUSED",
 "title":"The set that change would make breaks a rule this module holds two bindings to",
 "detail":"\"https://127.0.0.1\" is not a light address this module may use: its scheme is \"https\",
  and a light answers plain http. A light address is plain http on port 80 — a bare host such as
  10.0.0.253, or the same address written 10.0.0.253:80. Those are the two ports this release declares:
  80 for the controller's own web interface, and 4048 for DDP, the path a picture takes. Nothing else is
  dialled — not https, not another port, and not a path — because the manifest's egress block approves
  those two ports and no others.", "retryable":false, "status":409, …}
AFTER  c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
```

`GET /bindings` still answered 2 and `GET /printers` still answered `Hermes MK4` with `bound_count 2`
after it, so nothing the operator can see moved. This probe was made when this record was written, not
during the install; what it proves is the refusal, and the same refusal is what the release's changelog
names for `light1_address` to `light5_address` as well as a binding's `controller`.

**The way back is `/home/robchartier/wled-rollback/0.9.1-5de8f74/`, and it holds `0.9.0`, not this
release**: `release/wled-release-987fb81/`, the `installed/` binary and bundle the host ran, the schema-10
store as `store/config.json`, both settings documents, the declaration's `config` block and
`ROLLBACK-987fb81.md`. Its `SHA256SUMS` lists 23 entries; `sha256sum -c SHA256SUMS` in that directory
answered OK for all 23 with exit `0`. `0.9.1` does not step the schema, so the store half is there because
a write made during this deploy would otherwise survive a rollback, not because the number moved — and the
way back is still two halves, the store put back first and then the release and declaration, followed by
one restart.

## 15. `0.9.2`: write as the caller, and say what a panel picture carries

Every write now resolves its printer as the person making the request, and the two answers that list
bindings — `GET /pause` and the `DELETE /bindings/{id}` answer — are narrowed to the printers that person
may see. `POST /bindings` resolves the printer as the caller too, and a change to a binding, a layout, a
pause or a moment of a printer outside that list is refused rather than applied, with nothing written. The
five light slots, the five egress entries and the two ports are unchanged; what moved in `module.yaml`
besides the version is the `sends` sentence, which now states everything a panel picture carries. **The
store does not step**: `storeVersion` is `10` before and after, the number `0.7.0` wrote, and no upgrade
line appears in the log.

**Both halves of the version moved together, and the tag is annotated.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.9.2
$ grep -n 'release = extension.Version' main.go
129:\trelease = extension.Version("0.9.2")
$ git log --oneline -1
6c5fab4 0.9.2: write as the caller, and say what a panel picture carries
$ git for-each-ref refs/tags/v0.9.2 --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.9.2 tag 6c5fab4
```

**The manifest is `0.9.1`'s shape with a new `sends`.** Five `options`, `light1_address` to
`light5_address`, each a `url`; and five `egress` entries, one per option, each `from: process` on ports 80
and 4048. All five carry the same sentence, and it is the whole of what this release changed in the
manifest:

```console
$ sed -n '116p' module.yaml
    sends: A panel picture of the printer's name, the job's name, the percentage, the time left, the finish time, temperatures, material and layer, drawn here and sent as pixels. Reads the controller over HTTP port 80; writes the state there and the pixels over DDP, UDP port 4048.
```

The declaration the host stored is that manifest read back: `resources.json` holds
`"version": "0.9.2"`, `"constraint": "0.9.2"`, `"source": "/config/config.d/wled-release-6c5fab4"`, the
five options, `permissions: [observe]`, the two checks `configure_resource` and `operate_resource`, and the
five slot values under `config`.

**The release directory is the same ten files as `0.9.1`, and `sha256sum -c` reports OK for all ten as the
core's own uid.** `docker exec -u 10001` prints `10001` first, so the read is made as the account that
serves the module and not as root:

```console
$ docker exec -u 10001 prusa_connect sh -c 'id -u; cd /config/config.d/wled-release-6c5fab4 && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
README.md: OK
module.yaml: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**The manifest in that directory is this commit's `module.yaml`, by hash and not by the directory's name**,
and the binary beside it is the binary the host installed:

```console
$ docker exec prusa_connect sha256sum /config/config.d/wled-release-6c5fab4/module.yaml
1dbae1c740107b732da60a48c683c8f855183bf74d9d7f8632bc9677dcc2172e  .../wled-release-6c5fab4/module.yaml
$ git show HEAD:module.yaml | sha256sum
1dbae1c740107b732da60a48c683c8f855183bf74d9d7f8632bc9677dcc2172e  -
$ docker exec prusa_connect sha256sum \
    /config/config.d/wled-release-6c5fab4/wled-printer-status_linux_amd64 \
    /config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64
e4894d321aa12105592bbe635a57abb251354906aed9b6685598a2fd24b5393d  .../wled-release-6c5fab4/wled-printer-status_linux_amd64
e4894d321aa12105592bbe635a57abb251354906aed9b6685598a2fd24b5393d  .../modules/wled-printer-status/bin/wled-printer-status_linux_amd64
```

**Staged through the container, installed with `-settings`, one restart.** The settings document is on the
volume as `wled-settings-6c5fab4.json`, 157 B, and it fills the two slots the operator uses and leaves the
other three empty:

```console
$ docker exec prusa_connect cat /config/config.d/wled-settings-6c5fab4.json
{
  "light1_address": "http://10.0.0.136",
  "light2_address": "http://10.0.0.253",
  "light3_address": "",
  "light4_address": "",
  "light5_address": ""
}
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.9.2 \
    -from /config/config.d/wled-release-6c5fab4 \
    -settings /config/config.d/wled-settings-6c5fab4.json -approve
```

**That command's stdout was not kept on the host, so its lines are not quoted here as freshly read.**
Nothing under `/config/config.d` holds a transcript and the container's log carries no install line. The
install printed `checksums 10 files verified`, one `may check configure_resource` and one `may check
operate_resource`; those three lines are part of the deploy's own record and cannot be re-read now. Each is
answered by the thing it named, and those were re-read: the ten checksums verify as uid `10001` above, and
the two checks are the `checks` array `resources.json` holds above.

**The one restart was the container's**, and the container's own clock is what says the core went round and
not only the module:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}}' prusa_connect
StartedAt=2026-11-28T21:30:51.217116752Z RestartCount=0
```

**The module was serving `0.9.2` two and a half seconds later**, and it borrowed the same segment back that
`0.9.1` had held:

```console
21:30:50.157Z msg="wled-printer-status was asked to stop"
21:30:53.128Z msg="wled-printer-status 0.9.2 is serving on stdio as pid 59"
21:30:53.145Z msg="wled-printer-status: the set this start runs is the one in this module's own store at
              /config/config.d/module-data/wled-printer-status/config.json, schema version 10
              (2 bindings); the settings are a migration source and are not applied again"
21:30:53.145Z msg="wled-printer-status: watching printer 07e893bb-… and driving http://10.0.0.136 at
              brightness 128"
21:30:53.145Z msg="wled-printer-status: watching printer 07e893bb-… and driving segment 2 of
              http://10.0.0.253, leaving its other segments and its brightness and power alone"
21:30:53.230Z msg="wled-printer-status: borrowed segment 2 \"Front 1\" from http://10.0.0.253: pixels
              14-24, colour 8,255,0 0,0,0 0,0,0, effect 102, brightness 255; its other segments and the
              controller's own brightness and power are not touched"
21:30:53.401Z msg=readiness ready=true serving=7 declared=7
21:30:54.163Z msg="wled-printer-status: the controller is a 256x64 panel, so a frame is drawn as a
              rectangle"
```

The restart command itself was not captured to a file. What proves one core restart rather than a
module-only restart is the `StartedAt` above: a settings save restarts the child and leaves that stamp
alone, and this one moved.

**There is no upgrade line, and its absence is the record.** `grep -c "was upgraded"` over the container's
log answers `0`, and the store is byte-identical to the copy archived before the install: schema `10`,
2,259 B, `sha256 c80b4238…a8979` on the live document and on the archive's `store/config.json`. The
settings document was a migration source for a store that already had everything in it, which is what the
start line says.

**The proofs, each with its answer**, read at `21:32`–`21:34Z`:

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.9.2","contract":1,"store_schema":10,"repository":"https://github.com/nothingmn/wled-printer-status"}`, **two** bindings, `last_send.ok: true` on both |
| `GET …/frames` | `200`, two pictures: the panel **256**×**64** at 16,384 pixels and the strip **10**×**1** at 48, both at colour `0,170,0` — the colour this module holds for `FINISHED` — and the strip's picture is **segment 2** |
| `GET …/lights` | `200`, `slot_count: 5` — slot 1 `http://10.0.0.136` `morpheus` `14.7.0-mdev`, 16,384 pixels, `panel` `256`×`64`; slot 2 `http://10.0.0.253` `CyberDesk` `16.0.1`, 48 pixels, `strip`; slots 3, 4 and 5 empty, each with the sentence saying the address is filled in the extension's own settings |
| `GET …/printers` | `200`, `count: 1`, `total: 1`, `Hermes MK4`, `bound_count: 2` — **the operator's own view is not empty** |
| `GET …/bindings` | `200`, `count: 2`, both rows `Hermes MK4`, one at `http://10.0.0.136` whole with `brightness 128`, one at `http://10.0.0.253` `segment 2` |
| `GET …/pause` | `200`, **2** bindings — `http://10.0.0.136` whole, effect `off`; `http://10.0.0.253` `segment 2`, borrowed, effect `hands-back` — the check that narrowing this answer to the caller's printers did not empty his own view |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 7 declared 7`, `blocked: []`, this module `ready` |
| the store | `version 10`, 2,259 B, `c80b4238…a8979` — unchanged from before the install |

**`declared` is 7 where the previous record read 6, and this release did not add the seventh.**
`telegram-printer-farm` is in the instance's `resources.json`, under `/config/config.d/modules`, and
answering in readiness beside the five that were there before: another module was added to the instance
between the records, and this module's declaration names no such sink.

**One idempotent write was made, and it answered `200` with the store where it was.** A `PUT` on the
whole-controller binding carrying the values it already held answered `applied: true` and `persisted:
true`, and the hash either side did not move:

```console
$ curl -s -X PUT -H 'Content-Type: application/json' \
    -d '{"printer":"07e893bb-…","controller":"http://10.0.0.136","segment":-1,"brightness":128}' \
    …/bindings/07e893bb-b922-4ff0-9ad3-061b957400c3
HTTP=200  applied=true  persisted=true
BEFORE c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
AFTER  c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
```

**Two writes were refused, both `409`, and the store did not move for either.** The first names a light
address in `https`; the second names a printer that does not exist, and its refusal is the sentence about
where the printers are listed:

```console
$ curl -s -X POST -H 'Content-Type: application/json' \
    -d '{"printer":"07e893bb-…","controller":"https://127.0.0.1"}' …/bindings
HTTP=409
detail: "https://127.0.0.1" is not a light address this module may use: its scheme is "https", and a light
        answers plain http. … Nothing else is dialled — not https, not another port, and not a path —
        because the manifest's egress block approves those two ports and no others.
$ curl -s -X POST -H 'Content-Type: application/json' \
    -d '{"printer":"no-such-printer-0000","controller":"http://10.0.0.253"}' …/bindings
HTTP=409
detail: no printer you may see is called "no-such-printer-0000". GET /printers lists the printers this
        module may act on for you: take the device id from there, or ask whoever administers this server
        to share the printer
BEFORE c80b4238…a8979   AFTER c80b4238…a8979
```

The printer refusal has to name one of the five declared addresses to reach the printer check at all: the
same body with `http://10.0.0.137` is refused earlier, about the address. `GET /bindings` still answered
`2` and `GET /printers` still answered `Hermes MK4` with `bound_count 2` after both, so nothing the operator
can see moved. These probes were made when this record was written, not during the install.

**The way back is `/home/robchartier/wled-rollback/0.9.2-6c5fab4/`, and it holds `0.9.1`, not this
release.** It carries `release/wled-release-5de8f74/`, the `installed/` binary and bundle the host ran, the
schema-10 store as `store/config.json`, the settings document the running install was made with, and
`ROLLBACK-5de8f74.md`. Its `SHA256SUMS` lists 21 entries; `sha256sum -c SHA256SUMS` in that directory
answered OK for all 21 with exit `0`. The rollback document names `0.9.1` at `5de8f74` and proves it by
hash rather than by name: the binary it archives is `2ca5f5b9…`, the digest `0.9.1`'s own release
directory carries, so the thing it restores is identified by its bytes. The way back is still two halves,
the store put back first and then the release and declaration, followed by one restart.

## 16. `0.9.4`: previews as the caller, and a suite that runs again

Everything since `0.9.2` is one fix under the same declaration. The three preview routes ask the host who is
calling before a light is chosen and act only on the caller's own printers, refusing a light that is somebody
else's exactly as a light this module does not drive; `POST` and `DELETE /lights/{name}/ignore` answer a light
that shows only other people's printers as a light this module does not know, `404 LIGHT_NOT_FOUND`, where it
used to answer `409` "it is shown by a binding" and so told a caller who else was on the module; a redirect
refusal still says the light answered a redirect and that nothing was sent there, and names only the address
the operator declared rather than repeating the string the device wrote; and the test fixtures no longer bind
a privileged port, which is the reason every release since `0.9.1` was built with a red suite. The five light
slots, the five egress entries and the two ports are unchanged, and no route is added, removed or renamed.
What moves in `module.yaml` besides `version:` is the `sends:` sentence of all five egress entries, which now
names the elapsed print time and the state as a word and a colour — so **re-add the module after upgrading**,
because an instance updated in place keeps the egress text it was installed with. **The store does not step**:
`storeVersion` is `10` before and after, the number `0.7.0` wrote, and no upgrade line appears in the log.

**Both halves of the version moved together, and the tag is annotated.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.9.4
$ grep -n 'release = extension.Version' main.go
129:	release = extension.Version("0.9.4")
$ git log --oneline -1
508a711 0.9.4: hand the release notes to the builder, so the release body can be empty
$ git for-each-ref refs/tags/v0.9.4 --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.9.4 tag 508a711
```

**The manifest is `0.9.2`'s shape, and the only lines it changed are the version and the `sends` sentence five
times.** Five `options`, `light1_address` to `light5_address`, each a `url`; five `egress` entries, one per
option, each `from: process` on ports `[80, 4048]`; twelve changed lines in the diff, and nothing else in the
file:

```console
$ grep -c '^  - option: light' module.yaml
5
$ grep -c '^    sends:' module.yaml
5
$ sed -n '111,114p' module.yaml
egress:
  - option: light1_address
    ports: [80, 4048]
    from: process
$ git diff 6c5fab4..508a711 -- module.yaml | grep -c '^[+-][^+-]'
12
$ sed -n '116p' module.yaml
    sends: A panel picture of the printer's name, the job's name, the percentage, the time left, the finish time, the elapsed print time, the state as a word and a colour, temperatures, material and layer, sent as pixels. Reads the controller over HTTP port 80; writes the state there and the pixels over DDP, UDP port 4048.
```

The declaration the host stored is that manifest read back: `resources.json` holds `"version": "0.9.4"`,
`"constraint": "0.9.4"`, `"source": "/config/config.d/wled-release-508a711"`, the five options,
`permissions: [observe]`, the two checks `configure_resource` and `operate_resource`, the service checksum
`sha256:fe602f0c…`, and the five slot values under `config`.

**CI had failed at `go test` on every commit from `0.9.1` to `0.9.3`, and `0.9.4` is the first green run
since.** The cause was a fixture, not the module: `controllerOnPort80` called `net.Listen` on `127.0.0.1:80`,
because the address rule admits a bare host on port 80 only, so the fixture had to *be* a light on 80 to be a
light this module could be configured with. Docker on this host grants that bind; a GitHub runner does not, so
the two tests that used it died on `bind: permission denied`, and every step after `go test` was skipped —
the bundle, the release directory, the throwaway signing key and `Check the release (dry run)`. The two tests
were `TestAFilledSlotIsDriven` and `TestASlotNotInTheOptionsIsRefusedAndNothingIsWritten`. The repair keeps
the address honest and moves the socket: `loopbackController` listens on `127.0.0.1:0` and the module reaches
it through the client seam the package already has, whose transport refuses any dial but `127.0.0.1:80` — so
the test still proves the module aimed at port 80 and not at the fixture's own port. These are the repository's
runs, read from `api.github.com` because the host has no `gh`:

| commit | run | `go test` | what followed |
|---|---|---|---|
| `5de8f74` 0.9.1 | 97 | failed | all four skipped |
| `47cf62f` | 98 | failed | all four skipped |
| `6c5fab4` 0.9.2 | 99 | failed | all four skipped |
| `c443797` the 0.9.2 record | 100 | failed | all four skipped |
| `e95295f` 0.9.3 | 101 | failed | all four skipped |
| `5123b2a` 0.9.4's code | 102 | passed | ran, `Check the release (dry run)` passed |
| `508a711` 0.9.4 | 103 | passed | ran, `Check the release (dry run)` passed |

**`Check the release (dry run)` had last run at `0.9.0`**, on `987fb81` (run 95, `success`) and on the commit
after it; from run 97 it was skipped five times in a row, and runs 102 and 103 are the first to reach it in
three releases. `0.9.4` is also the first release since `0.9.0` whose release body could be left empty: the
workflow in `508a711` carries the changelog to the builder, which is what its commit message names.

**The release directory is the same ten files as `0.9.2`, and `sha256sum -c` reports OK for all ten as the
core's own uid.** `docker exec -u 10001` prints `10001` first, so the read is made as the account that serves
the module and not as root:

```console
$ docker exec -u 10001 prusa_connect sh -c 'id -u; cd /config/config.d/wled-release-508a711 && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**The manifest in that directory is this commit's `module.yaml`, by hash and not by the directory's name, and
the binary beside it is the binary the host installed:**

```console
$ docker exec prusa_connect sha256sum /config/config.d/wled-release-508a711/module.yaml
06a3a38f6cac61fd55e9916683d32c533897823f20a30df908495af338b71584  .../wled-release-508a711/module.yaml
$ git show HEAD:module.yaml | sha256sum
06a3a38f6cac61fd55e9916683d32c533897823f20a30df908495af338b71584  -
$ docker exec prusa_connect sha256sum \
    /config/config.d/wled-release-508a711/wled-printer-status_linux_amd64 \
    /config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64
fe602f0c63b5e1ee776c330eb4d9fcb4e9f39950d5660657d4948835fbf944c9  .../wled-release-508a711/wled-printer-status_linux_amd64
fe602f0c63b5e1ee776c330eb4d9fcb4e9f39950d5660657d4948835fbf944c9  .../modules/wled-printer-status/bin/wled-printer-status_linux_amd64
```

**The linux binary is `fe602f0c…` at 12,141,933 B, against `0.9.2`'s `e4894d32…` at 12,118,940 B, and the
digest above is the one `resources.json` declares as the service's checksum** — the file the core launches,
the file the release holds and the declaration's own record of it are one hash. **The screens did not
change**: `ui/index.js` is `800e3992…` at 305,175 B and `ui/locales/en.json` is `19924148…` at 57,608 B,
both byte-identical to `0.9.2`'s copies of the same two files. This release moved routes, refusals and tests,
not a screen; the bundle's checksum in `resources.json` is `sha256:23908a1a…`.

**Staged through the container, installed with `-settings`, one restart.** The settings document is on the
volume as `wled-settings-508a711.json`, 157 B, `sha256 67708f23…`, and it fills the two slots the operator
uses and leaves the other three empty:

```console
$ docker exec prusa_connect cat /config/config.d/wled-settings-508a711.json
{
  "light1_address": "http://10.0.0.136",
  "light2_address": "http://10.0.0.253",
  "light3_address": "",
  "light4_address": "",
  "light5_address": ""
}
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.9.4 \
    -from /config/config.d/wled-release-508a711 \
    -settings /config/config.d/wled-settings-508a711.json -approve
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  checksums   10 files verified against checksums.txt
```

**Those two lines are the deploy's own record, not a transcript this host kept, and they are labelled that
way rather than quoted as freshly read.** Nothing under `/config/config.d` holds a transcript, and the
container's log carries no install line at all — `docker logs prusa_connect` is 13,225 lines and none of them
is this install. The wording is the core's own: its report prints `installed %s as %s` and
`checksums   %d files verified against %s`, which is why the second line has three spaces in it. Each line is
answered by the thing it named, and those were re-read here: the type and instance are the `type` and `name`
in `resources.json` above, and ten files verify as uid `10001` in the block before it.

**The one restart was the container's**, and the container's own clock is what says the core went round and
not only the module:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}}' prusa_connect
StartedAt=2026-11-29T23:09:55.939007807Z RestartCount=0
```

**The module was serving `0.9.4` a second and a quarter later**, and it borrowed the same segment back that
`0.9.2` had held:

```console
23:09:57.215Z msg="wled-printer-status 0.9.4 is serving on stdio as pid 33"
23:09:57.242Z msg="wled-printer-status: the set this start runs is the one in this module's own store at
              /config/config.d/module-data/wled-printer-status/config.json, schema version 10
              (2 bindings); the settings are a migration source and are not applied again"
23:09:57.316Z msg="wled-printer-status: borrowed segment 2 \"Front 1\" from http://10.0.0.253: pixels
              14-24, colour 8,255,0 0,0,0 0,0,0, effect 102, brightness 255; its other segments and the
              controller's own brightness and power are not touched"
23:09:58.118Z msg=readiness ready=true serving=7 declared=7
23:09:58.259Z msg="wled-printer-status: the controller is a 256x64 panel, so a frame is drawn as a
              rectangle"
```

**There is no upgrade line, and its absence is the record.** `grep -c "was upgraded"` over the container's
log answers `0`, and the store is byte-identical to the copy archived before the install: schema `10`,
2,259 B, `sha256 c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979` on the live document and
on the archive's `store/config.json`. The settings document was a migration source for a store that already
had everything in it, which is what the start line says.

**The proofs, each with its answer**, read at `23:16Z` with a print running:

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.9.4","contract":1,"store_schema":10,"repository":"https://github.com/nothingmn/wled-printer-status"}`, **two** bindings, `last_send.ok: true` on both |
| `GET …/frames` | `200`, two pictures: the panel **256**×**64**, 641 B of PNG, 655 lit of 16,384 (`4%`); the strip **10**×**1**, 86 B, 1 lit of 48; both at colour `0,170,0` — the colour this module holds for a running print — and the strip's picture is **segment 2** |
| `GET …/lights` | `200`, `slot_count: 5` — slot 1 `http://10.0.0.136` `morpheus` `14.7.0-mdev`, 16,384 pixels, `panel` `256`×`64`; slot 2 `http://10.0.0.253` `CyberDesk` `16.0.1`, 48 pixels, `strip`; slots 3, 4 and 5 `filled: false`, each with the sentence saying the address is filled in the extension's own settings |
| `GET …/printers` | `200`, `count: 1`, `total: 1`, `Hermes MK4`, `bound_count: 2` — **the operator's own view is not empty** |
| `GET …/bindings` | `200`, `count: 2`, both rows `Hermes MK4`, one at `http://10.0.0.136` whole with `brightness 128`, one at `http://10.0.0.253` `segment 2` |
| `GET …/pause` | `200`, **2** bindings — `http://10.0.0.136` whole, effect `off`; `http://10.0.0.253` `segment 2`, borrowed, effect `hands-back`; `paused: false`, `pauses: []` |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 7 declared 7`, `blocked: []`, this module `ready` |
| the store | `version 10`, 2,259 B, `c80b4238…a8979` — unchanged from before the install |

**One preview was refused before anything was dialled, and that is this release's point.** The request named a
slot this instance does not fill — `light3_address`, empty in the settings document above — and the refusal
came back before a light was chosen, so no controller was contacted:

```console
$ curl -s -w 'HTTP=%{http_code}\n' -X POST \
    '…/preview-finished?light=http%3A%2F%2F10.0.0.137'
HTTP=404
{"code":"com.github.aux.nothingmn.wled-printer-status/CONTROLLER_NOT_FOUND",
 "title":"This module drives no controller of that name",
 "detail":"This module drives no light called \"http://10.0.0.137\" that you may see. It drives 10.0.0.136, 10.0.0.253.",
 "params":{"controller":"http://10.0.0.137"},"retryable":false,"status":404,"instance":"/preview-finished"}
```

**Both lights' `last_send` timestamps were taken either side of that attempt and did not move**, and the
store's hash did not move either:

```console
BEFORE http://10.0.0.136 {"at":"2026-11-29T23:16:34.243214492Z","ok":true}
BEFORE http://10.0.0.253 {"at":"2026-11-29T23:16:10.506348527Z","ok":true}
AFTER  http://10.0.0.136 {"at":"2026-11-29T23:16:34.243214492Z","ok":true}
AFTER  http://10.0.0.253 {"at":"2026-11-29T23:16:10.506348527Z","ok":true}
BEFORE c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
AFTER  c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
```

`GET /bindings` still answered 2 after it. This probe was made when this record was written, not during the
install; what it proves is the refusal and the untouched lights, and the sentence it quotes is the one the
route answers for any light the caller may not see — a light of somebody else's is refused as a light this
module does not drive, so the route is never an oracle about who else is on the instance.

**The class of test that had missed the previews is now swept from the registrations.** The test that walks
every mutating route as a caller who may not see the printer carried a hand-written list of eight paths. A
list says what eight routes do and says nothing about the ninth, so the three preview routes were never in
that class and the sweep read green over a surface it had not looked at. `invisibleWrites` now reads the
routes the module registers and fails on any mutating route that has no verdict, and each verdict whose
subject is not a printer's row says so in a sentence and names the test that holds the scope it does have:
`TestEveryWriteOnAnInvisiblePrintersRowIsRefusedAndWritesNothing` is the sweep, and
`TestAPreviewNamingAnInvisiblePrintersLightIsRefusedAndDialsNothing` is the previews' own.

**`0.9.3` was released and never deployed.** The instance went from `0.9.2` at `6c5fab4` straight to `0.9.4`:
`/config/config.d` holds `wled-release-5de8f74`, `wled-release-6c5fab4` and `wled-release-508a711`, and no
`wled-release-e95295f` — nor a `wled-settings-e95295f.json` beside the settings documents for `987fb81`,
`5de8f74`, `6c5fab4` and `508a711`. `e95295f` is `0.9.3` in this repository's history and its run (101) failed
at `go test`, so that tree was made and never staged on the host.

**The way back is `/home/robchartier/wled-rollback/0.9.4-508a711/`, and it holds `0.9.2`, not this release.**
It carries `release/wled-release-6c5fab4/`, the `installed/` binary and bundle the host ran, the schema-10
store as `store/config.json`, `resources.json`, `wled-settings-6c5fab4.json` and `ROLLBACK-0.9.2-6c5fab4.md`.
Its `SHA256SUMS` lists 24 entries; `sha256sum -c SHA256SUMS` in that directory answered OK for all 24 with
exit `0`. The rollback document names `0.9.2` at `6c5fab4` and proves it by hash rather than by name: the
binary it archives is `e4894d32…`, the digest `0.9.2`'s own release directory carries, and it is the digest
the running process held when the archive was taken. The way back is still two halves, the store put back
first and then the release and declaration, followed by one restart.

## 17. `0.10.0`: a dialog's code reaches the light

Everything since `0.9.4` is one change under the same declaration: while the machine is waiting on a person, the
frame is the ERROR row's colour rather than the colour of the state it happens to be in, and on a panel the
picture is the dialog's own words instead of the job's. The colour is not a literal in the writer — it goes
through the same door as every other colour, so the Colours screen's ERROR row recolours every dialog, and a
dialog outranks a moment, a transition and the ordinary picture. The words are read from the firmware's code:
`dialogWords` maps the last three digits of a five-digit Buddy code to a sentence written for this module, and a
code it has no words for shows `PRINTER NEEDS YOU` and `CODE <number>` rather than a guess. The five light slots,
the five egress entries and the two ports are unchanged and no route is added or removed. **What moves in
`module.yaml` besides `version:` is the `sends:` sentence of all five egress entries**, which now names *a
dialog's code and wording* — so **re-add the module after upgrading**. **The store does not step**: `storeVersion`
is `10` before and after, and no upgrade line appears in the log.

**Both halves of the version moved together, and the tag is annotated.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.10.0
$ grep -n 'release = extension.Version' main.go
129:	release = extension.Version("0.10.0")
$ git for-each-ref refs/tags/v0.10.0 --format='%(refname:short) %(objecttype) %(*objectname:short)'
v0.10.0 tag 9394c3f
```

**The release is sixteen files in the tree and 1,861 lines added**, of which the two that decide the behaviour are
`dialog.go` (new, 390 lines) and `drive.go` (the colour, through `dialogColourState`):

```console
$ git diff --stat 4c03950..9394c3f | tail -1
 16 files changed, 1861 insertions(+), 27 deletions(-)
$ git diff --stat 4c03950..9394c3f -- module.yaml
 module.yaml | 12 ++++++------
$ git diff 4c03950..9394c3f -- module.yaml | grep -c '^[+-][^+-]'
12
$ grep -c '^  - option: light' module.yaml
5
$ sed -n '116p' module.yaml
    sends: A panel picture of the printer's name, the job's name, the percentage, the time left, finish time and elapsed time, the state as a word and a colour, temperatures, material and layer, and a dialog's code and wording, sent as pixels. Reads HTTP port 80; state writes there, pixels over DDP, UDP 4048.
```

**The gates were clean on the tagged commit, from `git archive 9394c3f` and not from a working tree.** The tree
had no uncommitted tracked change when the export was made (`git status --porcelain --untracked-files=no` printed
nothing), the export was 180 files, and each gate ran in `golang:1.26.11` as uid `1000`:

```console
$ gofmt -l .                      # printed nothing
$ go build ./...                  BUILD_OK
$ go vet ./...                    VET_OK
$ go test ./... -count=1
ok  github.com/nothingmn/wled-printer-status            7.079s
ok  github.com/nothingmn/wled-printer-status/internal/ddp     0.007s
ok  github.com/nothingmn/wled-printer-status/internal/matrix  0.004s
ok  github.com/nothingmn/wled-printer-status/internal/printer 0.005s
ok  github.com/nothingmn/wled-printer-status/internal/render  0.006s
ok  github.com/nothingmn/wled-printer-status/internal/text    0.004s
ok  github.com/nothingmn/wled-printer-status/internal/wled    0.250s
```

**The browser half was built, and it is byte-identical to the bundle `0.9.4` serves** — `svelte-check` found 0
errors and 0 warnings and `vite` built `dist/ui/index.js` at 305.17 kB. `0.10.0` changed no file under `ui/`
(`git diff --stat 4c03950..9394c3f -- ui/` is empty), so the two are the same bytes by construction and by
measurement both:

```console
$ sha256sum release/ui/index.js release/ui/locales/en.json
800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a  release/ui/index.js
19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96  release/ui/locales/en.json
$ docker exec prusa_connect sha256sum \
    /config/config.d/wled-release-508a711/ui/index.js \
    /config/config.d/wled-release-508a711/ui/locales/en.json
800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a  .../wled-release-508a711/ui/index.js
19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96  .../wled-release-508a711/ui/locales/en.json
```

**The release directory is the same ten files as `0.9.4`, and the manifest in it is the commit's `module.yaml` by
hash and not by the directory's name.** The manifest is `c5ececc4…`, byte-identical to `git show 9394c3f:module.yaml`,
and it says `version: 0.10.0`:

| file | sha256 |
|---|---|
| `CHANGELOG.md` | `ec37777b812f61a0be4d2930ed0317d1bf622aca114961421023f675f356d94d` |
| `LICENSE` | `5922decdb71cc6bd930fe689cb1e2d55fd8b7d9ceb198245ce67d9eec4474c8e` |
| `module.yaml` | `c5ececc4988dd604006c1990b9bca172d357fdf96dcf4b4ea30d04d55ef8d37e` |
| `README.md` | `524f13f107d2bea2f1b4fc08a3910fb8f6af0c09de40e9fd43673103dc804064` |
| `ui/index.js` | `800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a` |
| `ui/locales/en.json` | `19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96` |
| `wled-printer-status_darwin_arm64` | `4eb6449d33ce4a6b4a6c3c91fd7c7908264ecb691b04ac8aa8755511dcad63f5` |
| `wled-printer-status_linux_amd64` | `edc50bf44649fd76bc8b98d3654b855de090af97a1fd83c613cee419832276ed` |
| `wled-printer-status_linux_arm64` | `7828f685800b016a78e77a614a1b123032dbe52ef1804cc065b0d8c0e8e21444` |
| `wled-printer-status_windows_amd64.exe` | `293db306419bed2b3bd95b706bb3579424f8fb4939c7070b3ebd8efe0203b597` |

```console
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-9394c3f && id -u && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**The linux binary is `edc50bf4…` at 12,165,300 B, against `0.9.4`'s `fe602f0c…` at 12,141,933 B, and it is the
digest `resources.json` records as the service checksum**: the file the core launches, the file the release holds
and the declaration's own record of it are one hash.

```console
$ docker exec prusa_connect sha256sum \
    /config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64 \
    /config/config.d/wled-release-9394c3f/wled-printer-status_linux_amd64
edc50bf44649fd76bc8b98d3654b855de090af97a1fd83c613cee419832276ed  .../modules/wled-printer-status/bin/wled-printer-status_linux_amd64
edc50bf44649fd76bc8b98d3654b855de090af97a1fd83c613cee419832276ed  .../wled-release-9394c3f/wled-printer-status_linux_amd64
```

**Staged through the container, installed with `-settings`, one restart.** The settings document is
`/config/config.d/wled-settings-9394c3f.json`, 157 B, `67708f23…` — the same document as `0.9.4`'s to the byte,
because the five options did not change and this is not a new approval:

```console
$ docker exec prusa_connect sha256sum /config/config.d/wled-settings-508a711.json /config/config.d/wled-settings-9394c3f.json
67708f2378b298a69573b1159644b63a7814b4e00acdef69dadbe5c5add25a61  /config/config.d/wled-settings-508a711.json
67708f2378b298a69573b1159644b63a7814b4e00acdef69dadbe5c5add25a61  /config/config.d/wled-settings-9394c3f.json
```

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.10.0 \
    -from /config/config.d/wled-release-9394c3f \
    -approve -settings /config/config.d/wled-settings-9394c3f.json
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  setting     light1_address (url, no default). The address of a WLED controller on plain http, port 80 — …
  …  (the five settings, and the five egress entries, each now ending:)
  connects to the host in the setting light1_address port 80,4048 from the process: … Sends: A panel picture of
  the printer's name, the job's name, the percentage, the time left, finish time and elapsed time, the state as a
  word and a colour, temperatures, material and layer, and a dialog's code and wording, sent as pixels. Reads HTTP
  port 80; state writes there, pixels over DDP, UDP 4048.
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries view_resource, read_storage
  may check   whether a person may configure_resource (checks)
  may check   whether a person may operate_resource (checks)
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
```

The install command exited `0`. The declaration it wrote reads back as `"version": "0.10.0"`,
`"constraint": "0.10.0"`, `"source": "/config/config.d/wled-release-9394c3f"`, `memory_mib: 32`, `enabled: true`.
**Exactly one `docker restart prusa_connect`** followed, and the module was serving `0.10.0` two seconds later:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}}' prusa_connect
StartedAt=2026-12-10T20:28:30.259076067Z RestartCount=0
$ docker logs prusa_connect | grep 'is serving on stdio'
time=2026-12-10T20:28:32.224Z level=INFO msg="wled-printer-status 0.10.0 is serving on stdio as pid 58"
```

### The proofs, each with its answer

The printer `Hermes MK4` was in `ATTENTION` with a real dialog open the whole time: `/dialog/code` `13805`,
buttons `Change`, `Ok`, `Abort`, the machine holding `FLEX` while the job's G-code says PETG.

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.10.0","contract":1,"store_schema":10,…}`, **two** bindings, `last_send.ok: true` on both, `Hermes MK4` `connected: true`, `state: ATTENTION` |
| `GET …/frames` | `200`, `count: 2`: the panel **256**×**64**, 244 B; the strip **10**×**1**, 87 B, and the strip's picture is **segment 2** |
| `GET …/lights` | `200`, `slot_count: 5`, slots 1 and 2 filled (`http://10.0.0.136` `morpheus` `14.7.0-mdev` 16,384 pixels `panel` 256×64; `http://10.0.0.253` `CyberDesk` `16.0.1` 48 pixels `strip`), slots 3, 4 and 5 `filled: false` |
| `GET …/bindings` | `200`, `count: 2`, both rows `Hermes MK4`, one at `http://10.0.0.136` whole with `brightness 128`, one at `http://10.0.0.253` `segment 2` |
| `GET …/pause` | `200`, **2** bindings — `http://10.0.0.136` whole, effect `off`; `http://10.0.0.253` `segment 2`, borrowed, effect `hands-back`; `paused: false`, `pauses: []` |
| `GET …/printers` | `200`, `count: 1`, `Hermes MK4`, `bound_count: 2` |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 7 declared 7`, `blocked: []` |
| the store | `version 10`, 2,259 B, `c80b4238…a8979` — unchanged from before the install |
| the module's errors | `docker logs prusa_connect \| grep wled-printer-status \| grep -c level=ERROR` → `0` |

### The before and the after, on the same dialog

**`0.9.4` painted `ATTENTION` amber and said nothing.** Both bindings' frames were `rgb(210,165,0)` with
`reason: progress-unknown`, read at `20:25:48Z` with the dialog already up:

```console
$ curl -s …/status | jq -c '.bindings[] | {controller, colour: .frame.colour, reason: .frame.reason}'
{"controller":"http://10.0.0.136","colour":{"r":210,"g":165,"b":0},"reason":"progress-unknown"}
{"controller":"http://10.0.0.253","colour":{"r":210,"g":165,"b":0},"reason":"progress-unknown"}
```

**`0.10.0` paints the ERROR row's `rgb(200,0,0)` and the frame's reason is the dialog itself.** Read at
`20:28:51Z`, same printer, same dialog:

```console
$ curl -s …/status | jq -c '.bindings[] | {controller, colour: .frame.colour, reason: .frame.reason, lit: .frame.lit, percent: .frame.percent}'
{"controller":"http://10.0.0.136","colour":{"r":200,"g":0,"b":0},"reason":"dialog","lit":0,"percent":-1}
{"controller":"http://10.0.0.253","colour":{"r":200,"g":0,"b":0},"reason":"dialog","lit":0,"percent":-1}
```

**The strip followed, at the controller and not only in the module's own record.** Segment 2 — the bound one of
six — carried `[210,165,0]` before the install and `[200,0,0]` after it, with the other five segments untouched:

```console
$ curl -s http://10.0.0.253/json/state | jq -c '.seg[2]'
# before, 20:25:48Z
{"id":2,"start":14,"stop":24,"col":[[210,165,0],[0,0,0],[0,0,0]],"len":10,"on":true}
# after, 20:28:52Z
{"id":2,"start":14,"stop":24,"col":[[200,0,0],[0,0,0],[0,0,0]],"len":10,"on":true}
```

The strip's own picture on the frames route is ten pixels of `(200,0,0)`, which is the same fact from the other
side: the picture this module would draw and the colour the controller holds are one colour.

**The panel shows the colour in the module's frame and nothing on its pixels, and that is what this release did
not deliver.** The panel binding's frame says `rgb(200,0,0)` with `reason: dialog`, but the 256×64 picture the
module composes for that binding is **16,384 pixels of black**: two reads a second apart returned the identical
PNG, and its histogram is one row.

```console
$ curl -s …/frames | jq -r '.frames[0].image.base64' | base64 -d > /tmp/panel.png
$ identify /tmp/panel.png && convert /tmp/panel.png -format %c histogram:info:-
PNG 256x64 256x64+0+0 8-bit sRGB 244B
         16384: (0,0,0) #000000 black
# the strip's picture, decoded the same way and for comparison:
$ convert /tmp/strip.png -format %c histogram:info:-
            10: (200,0,0) #C80000 srgb(200,0,0)
```

The controller agrees that nothing of the module's is on it — `GET http://10.0.0.136/json/state` answers
`on: true`, `bri: 128`, and its own segment `0` at `col: [[0,0,0],[0,0,0],[0,0,0]]` — and the module's own log
says so in the same breath as the push:

```console
time=2026-12-10T20:28:33.363Z msg="wled-printer-status: the \"composed\" picture's pixels were pushed to
  http://10.0.0.136 and the controller reports live=false: the panel is drawing its own segments and not the picture"
```

**That line is not new to this release** — the same complaint is in the log at `19:23:31Z`, before the install,
against `0.9.4` — so the panel was not being driven into live mode before this deploy either. What is new, and
what this record does not claim, is the wording: the test suite says a dialog with a code it has no words for
draws `PRINTER NEEDS YOU` and `CODE 13805` on a panel (`TestAnUnknownCodeIsTheNumberAndNoGuess`,
`TestAMappedCodeIsTheErrorColourAndItsSentence`), and the live picture carries neither those words nor any other
pixel. **The panel's wording was not observed at the panel, and the empty picture is the reason.** Neither
`/status` nor `/frames` carries the code or the sentence as a field either: the JSON says
`"reason": "dialog"` and `"name": ""`, so the words exist only in pixels, and on this panel the pixels are black.

**The store came back byte-identical, and its absence of a migration is the record.** `grep -c "was upgraded"`
over the container's log answers `0`, the store is 2,259 B on both sides, and the start line says the set it runs
is the store's own:

```console
$ docker exec prusa_connect sha256sum /config/config.d/module-data/wled-printer-status/config.json
c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979  .../module-data/wled-printer-status/config.json
$ docker exec prusa_connect head -c 20 /config/config.d/module-data/wled-printer-status/config.json
{
  "version": 10,
```

**Memory is inside the declaration with room.** The manifest declares 32 MiB, and this is the first release that
can animate text — a marquee moves one glyph cell a second, so it allocates per frame and not once per job. The
module's process, measured after the restart with the dialog open and the frame being redrawn:

```console
$ grep -E 'VmRSS|VmHWM' /proc/58/status
VmSize:  1268060 kB
VmHWM:     14828 kB
VmRSS:     14088 kB
```

14,088 kB is **13.8 MiB against the 32 MiB cap**, and the high-water mark the process ever reached is 14,828 kB,
**14.5 MiB**. `VmSize` is 1,238 MiB and is not consumed memory: it is the reserve the Go runtime maps and never
touches, which is why RSS and the high-water mark are the numbers that answer the cap.

**One preview was refused before anything was dialled**, naming a controller this instance does not drive, and
both lights' `last_send` stamps and the store's hash were taken either side of it:

```console
$ curl -s -w 'HTTP=%{http_code}' -X POST '…/preview-finished?light=http%3A%2F%2F10.0.0.199'
HTTP=404
{"code":"com.github.aux.nothingmn.wled-printer-status/CONTROLLER_NOT_FOUND",
 "title":"This module drives no controller of that name",
 "detail":"This module drives no light called \"http://10.0.0.199\" that you may see. It drives 10.0.0.136, 10.0.0.253.",
 "params":{"controller":"http://10.0.0.199"},"retryable":false,"status":404,"instance":"/preview-finished"}

BEFORE http://10.0.0.136 {"at":"2026-12-10T20:29:28.243237919Z","ok":true}
BEFORE http://10.0.0.253 {"at":"2026-12-10T20:28:33.356521157Z","ok":true}
AFTER  http://10.0.0.136 {"at":"2026-12-10T20:29:28.243237919Z","ok":true}
AFTER  http://10.0.0.253 {"at":"2026-12-10T20:28:33.356521157Z","ok":true}
BEFORE c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
AFTER  c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
```

**The way back is `/home/robchartier/wled-rollback/0.10.0-9394c3f/`, and it holds `0.9.4`.** It carries
`release/wled-release-508a711/` (the ten files, `sha256sum -c` OK ten times), the `installed/` binary and bundle
the host ran, the schema-10 store as `store/config.json`, `resources.json`, `wled-settings-508a711.json` and
`ROLLBACK-0.9.4-508a711.md`. Its `SHA256SUMS` lists 24 entries and `sha256sum -c SHA256SUMS` answered OK for all
24 with exit `0`. The store it archives is `c80b4238…a8979` and the binary is `fe602f0c…`, both the digests the
running instance held when the archive was taken, so the document proves the way back by hash rather than by
name. The way back is two halves — the store put back first, then the release re-staged with
`module add -approve -settings` and **one** restart.

## 18. `0.10.1`: one colour on the panel and the frame that decided it

Everything since `0.10.0` is one change under the same declaration, in two halves. **A panel was being written a
colour the frame never decided**: during a dialog the frame and the strip were red while the panel's own segment
sat on black, and the 256×64 picture the module composed for that panel was 16,384 pixels of black. `0.10.1`
composes one colour and hands that same colour to the controller, so the picture, the segment and the frame are
one fact. **`13805` was unmapped**, so a machine
holding FLEX while the job says PETG showed `PRINTER NEEDS YOU` where it had words. `dialogWords` now maps it, and
the panel draws the sentence it maps to. The five light slots, the five egress entries and the two ports are
unchanged and no route is added or removed. **What moves in `module.yaml` besides `version:` is nothing** — unlike
`0.10.0`, the `sends:` sentences do not change — but the release still replaces the whole module directory, so
re-add it rather than swapping the binary. **The store does not step**: `storeVersion` is `10` before and after,
and no upgrade line appears in the log.

**Both halves of the version moved together, and no tag exists yet.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.10.1
$ grep -n 'release = extension.Version' main.go
129:	release = extension.Version("0.10.1")
$ git for-each-ref refs/tags/v0.10.1 --format='%(refname:short) %(objecttype) %(*objectname:short)'
                                        # nothing: the tag has not been made
```

**The release is nine files changed and 510 lines added**, of which the one that decides the behaviour is
`panelcolour_test.go` (new, 169 lines) pinning the colour agreement:

```console
$ git diff --stat 2a9fdaf..1c4323e | tail -1
 9 files changed, 510 insertions(+), 38 deletions(-)
$ git diff --name-status 2a9fdaf..1c4323e
M	CHANGELOG.md
M	README.md
M	dialog.go
M	dialog_test.go
M	event.go
M	layout_test.go
M	main.go
M	module.yaml
A	panelcolour_test.go
$ git diff 2a9fdaf..1c4323e -- module.yaml | grep '^[+-][^+-]'
-version: 0.10.0
+version: 0.10.1
$ grep -c '^  - option: light' module.yaml
5
```

**The gates were clean on the committed commit, from `git archive 1c4323e` and not from a working tree.** The
tree had no uncommitted tracked change (`git status --porcelain --untracked-files=no` printed nothing), the export
was 181 files, and each gate ran in `golang:1.26.11` as uid `1000`. `go.mod` replaces the SDK with `./.core/sdk`,
and `.core` is a gitignored symlink, so the export carries no SDK: it was supplied by mounting the core checkout
at `/prusa-connect` and recreating `.core -> ../prusa-connect` in the export, which is the same path the
repository resolves on the host.

```console
$ gofmt -l .                      # printed nothing
$ go build ./...                  BUILD_OK
$ go vet ./...                    VET_OK
$ go test ./... -count=1
ok  github.com/nothingmn/wled-printer-status            6.694s
ok  github.com/nothingmn/wled-printer-status/internal/ddp     0.007s
ok  github.com/nothingmn/wled-printer-status/internal/matrix    0.004s
ok  github.com/nothingmn/wled-printer-status/internal/printer    0.004s
ok  github.com/nothingmn/wled-printer-status/internal/render    0.005s
ok  github.com/nothingmn/wled-printer-status/internal/text    0.003s
ok  github.com/nothingmn/wled-printer-status/internal/wled    0.249s
```

**The browser half is unchanged for the third release running**, so it is the running bundle copied and proved by
digest rather than rebuilt. `git diff --stat 2a9fdaf..1c4323e -- ui/` is empty; the copy from
`/config/config.d/wled-release-9394c3f/ui/` carries the two digests `0.10.0` served, byte for byte:

```console
$ sha256sum ui_from_running/ui/index.js ui_from_running/ui/locales/en.json
800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a  ui_from_running/ui/index.js
19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96  ui_from_running/ui/locales/en.json
```

**The release directory is ten files and `checksums.txt`, and the manifest in it is the commit's `module.yaml` by
hash and not by the directory's name.** The manifest is `76fe8aed…`, byte-identical to
`git show 1c4323e:module.yaml`, and it says `version: 0.10.1`.

| file | sha256 |
|---|---|
| `CHANGELOG.md` | `be6bb672d5e1c7fda5ddca23111df9f94bc8945160c7ad06bd7bd1b027aa63dd` |
| `LICENSE` | `5922decdb71cc6bd930fe689cb1e2d55fd8b7d9ceb198245ce67d9eec4474c8e` |
| `module.yaml` | `76fe8aedc92f75f7d88e8a0520b06ca7b4617459de69e01c6a88ddae9f3e4b19` |
| `README.md` | `c2ed364eeda166ee7c01d979cad3bc2744ebdeb0b984ada9eee23e22e30dfa63` |
| `ui/index.js` | `800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a` |
| `ui/locales/en.json` | `19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96` |
| `wled-printer-status_darwin_arm64` | `bcac1ae74780879b115f8ecf58c0748358d926896350cfc9afaff4f29b337ee1` |
| `wled-printer-status_linux_amd64` | `3830d8eae3dd77106fab3ba235a5d5da15aa433d01155869da67c70dd9c71ba4` |
| `wled-printer-status_linux_arm64` | `9269c69386d305b881465575fcd5d1a0af49afb9778af886543899c2f5829323` |
| `wled-printer-status_windows_amd64.exe` | `57e7d22982cd2be67c6b7db8fca31a9cce9e55e6c8b6920308aea328320b3a2c` |

```console
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-1c4323e && id -u && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**The linux binary is `3830d8ea…` at 12,165,644 B, against `0.10.0`'s `edc50bf4…` at 12,165,300 B, and it is the
digest `resources.json` records as the service checksum**: the file the release holds, the file the core copied
into `modules/`, and the declaration's own record of it are one hash.

```console
$ docker exec prusa_connect sha256sum \
    /config/config.d/wled-release-1c4323e/wled-printer-status_linux_amd64 \
    /config/config.d/modules/wled-printer-status/bin/wled-printer-status_linux_amd64
3830d8eae3dd77106fab3ba235a5d5da15aa433d01155869da67c70dd9c71ba4  .../wled-release-1c4323e/wled-printer-status_linux_amd64
3830d8eae3dd77106fab3ba235a5d5da15aa433d01155869da67c70dd9c71ba4  .../modules/wled-printer-status/bin/wled-printer-status_linux_amd64
```

**Staged through the container, installed with `-settings`, one restart.** The settings document is
`/config/config.d/wled-settings-1c4323e.json`, 157 B, `67708f23…` — the same document as `0.10.0`'s to the byte,
because the five options did not change and this is not a new approval:

```console
$ docker exec prusa_connect sha256sum /config/config.d/wled-settings-9394c3f.json /config/config.d/wled-settings-1c4323e.json
67708f2378b298a69573b1159644b63a7814b4e00acdef69dadbe5c5add25a61  /config/config.d/wled-settings-9394c3f.json
67708f2378b298a69573b1159644b63a7814b4e00acdef69dadbe5c5add25a61  /config/config.d/wled-settings-1c4323e.json
```

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.10.1 \
    -from /config/config.d/wled-release-1c4323e \
    -approve -settings /config/config.d/wled-settings-1c4323e.json
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  setting     light1_address (url, no default). The address of a WLED controller on plain http, port 80 — …
  …  (the five settings, and the five egress entries)
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries view_resource, read_storage
  may check   whether a person may configure_resource (checks)
  may check   whether a person may operate_resource (checks)
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
```

The install command exited `0`. The declaration it wrote reads back as `"version": "0.10.1"`,
`"constraint": "0.10.1"`, `"source": "/config/config.d/wled-release-1c4323e"`, `memory_mib: 32`,
`enabled: true`, service checksum `sha256:3830d8ea…`. **Exactly one `docker restart prusa_connect`** followed, and
the module was serving `0.10.1` one second later:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}} Health={{.State.Health.Status}}' prusa_connect
StartedAt=2026-12-10T20:57:06.253538986Z RestartCount=0 Health=healthy
$ docker logs prusa_connect | grep 'wled-printer-status 0.10.1 is serving on stdio'
time=2026-12-10T20:57:07.341Z level=INFO msg="wled-printer-status 0.10.1 is serving on stdio as pid 23"
```

### The proofs, each with its answer

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.10.1","contract":1,"store_schema":10,…}`, **two** bindings, `last_send.ok: true` on both, `Hermes MK4` `connected: true` |
| `GET …/frames` | `200`, `count: 2`: the panel **256**×**64**, 262 B; the strip **10**×**1**, 88 B, and the strip's picture is **segment 2** |
| `GET …/lights` | `200`, `slot_count: 5`, slots 1 and 2 `filled: true` (`http://10.0.0.136`, `http://10.0.0.253`), slots 3, 4 and 5 `filled: false` |
| `GET …/bindings` | `200`, `count: 2`, one at `http://10.0.0.136` `whole: true`, one at `http://10.0.0.253` `segment 2` |
| `GET …/pause` | `200`, **2** bindings — `http://10.0.0.136` whole, effect `off`; `http://10.0.0.253` `segment 2`, `borrowed: true`, effect `hands-back`; `paused: false`, `pauses: []` |
| `GET …/printers` | `200`, `count: 1`, `Hermes MK4`, `bound_count: 2` |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 7 declared 7`, `blocked: []` |
| the store | `version 10`, 2,259 B, `c80b4238…a8979` — unchanged from before the install |
| the module's errors | `docker logs prusa_connect \| grep wled-printer-status \| grep -c level=ERROR` → `0` |

### The colour the panel carries, and the one thing not seen

**The printer was no longer in the dialog when this deploy began, so there is no before-and-after on `13805`.**
`Hermes MK4` had gone `ATTENTION` → `IDLE` at `20:48:06Z`, six minutes before the first reading here at
`20:54:41Z`, and the panel and the strip were already back on their own segments. Every reading below is
`IDLE` — first `not-a-live-job`, then `stale` — and **the dialog state itself was not observed on `0.10.1`**. The
wording fix is therefore unobserved at the panel: in both states below the panel picture is one solid colour with
no glyphs to read, so `PRINTER NEEDS YOU` versus the mapped sentence could not be compared. The test suite covers
it (`panelcolour_test.go` plus `dialog_test.go`'s mapped and unmapped code tests); the panel does not.

**What was observed is the colour half, in two states, and it is the half that was broken.** On `0.10.0` — the
record in §17 — the panel's own segment `0` was `[[0,0,0],…]` while the frame said `rgb(200,0,0)`, and the
256×64 picture the module composed for it was **16,384 pixels of black**. On `0.10.1` the picture and the
controller carry the frame's colour exactly, in both states, and the strip agrees:

| state, read at | frame colour (module) | panel `10.0.0.136` segment 0 | strip `10.0.0.253` segment 2 | panel picture, 256×64 |
|---|---|---|---|---|
| `IDLE` / `not-a-live-job`, `20:57:29Z` | `rgb(210,165,0)` | `[210,165,0]` | `[210,165,0]` | **16,384** pixels of `(210,165,0)`, 0 black |
| `IDLE` / `stale`, `21:01:43Z` | `rgb(70,0,0)` | `[70,0,0]` | `[70,0,0]` | **16,384** pixels of `(70,0,0)`, 0 black |

```console
$ curl -s …/status | jq -c '.bindings[] | {controller, colour: .frame.colour, reason: .frame.reason}'
{"controller":"http://10.0.0.136","colour":{"r":210,"g":165,"b":0},"reason":"not-a-live-job"}
{"controller":"http://10.0.0.253","colour":{"r":210,"g":165,"b":0},"reason":"not-a-live-job"}
$ curl -s http://10.0.0.136/json/state | jq -c '.seg[0].col[0]'
[210,165,0]
$ curl -s http://10.0.0.253/json/state | jq -c '.seg[] | select(.id==2) | .col[0]'
[210,165,0]
# the same three, after the reading went stale at 21:01:43Z
$ curl -s …/status | jq -c '.bindings[] | .frame.colour'
{"r":70,"g":0,"b":0}
{"r":70,"g":0,"b":0}
$ curl -s http://10.0.0.136/json/state | jq -c '.seg[0].col[0]'   # [70,0,0]
$ curl -s http://10.0.0.253/json/state | jq -c '.seg[] | select(.id==2) | .col[0]'   # [70,0,0]
```

**The panel picture is no longer a black rectangle.** Decoded and counted rather than eyeballed — 256×64, colour
type 2 (truecolour), one distinct colour, and every one of the 16,384 pixels lit:

```console
$ curl -s …/frames | jq -r '.frames[0].image.base64' | base64 -d > /tmp/panel.png
$ # stdlib PNG decode (no ImageMagick or PIL on this host), then count pixels != (0,0,0)
panel picture 256x64 colortype=2 png=262B
   total=16384 non_black=16384 (100.0%) distinct=1 top=[((210, 165, 0), 16384)]
   # stale state, same reading: total=16384 non_black=16384 (100.0%) top=[((70, 0, 0), 16384)]
```

**The panel is now drawing the module's picture and not its own segments, which is the mechanism behind the
colour agreement.** On `0.10.0` every push logged *"the controller reports live=false: the panel is drawing its
own segments and not the picture"*. Since the restart that line has not been written once:

```console
$ docker logs --since 2026-12-10T20:57:00Z prusa_connect | grep wled | grep -c "live=false"
0
```

**The store came back byte-identical, and its absence of a migration is the record.** `grep -c "was upgraded"`
over the container's log answers `0`, the store is 2,259 B on both sides, and the start line says the set it runs
is the store's own:

```console
$ docker exec prusa_connect sha256sum /config/config.d/module-data/wled-printer-status/config.json
c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979  .../module-data/wled-printer-status/config.json
$ docker exec prusa_connect head -c 20 /config/config.d/module-data/wled-printer-status/config.json
{
  "version": 10,
```

**Memory is inside the declaration with room.** The manifest declares 32 MiB; measured after the restart with two
bindings pushing, the process is 15.8 MiB, and the high-water mark it ever reached is 16.3 MiB.

```console
$ docker exec prusa_connect grep -E 'VmRSS|VmHWM|VmSize' /proc/23/status
VmSize:  1268308 kB
VmHWM:      16716 kB
VmRSS:      16156 kB
```

16,156 kB is **15.8 MiB against the 32 MiB cap**, and the high-water mark is 16,716 kB, **16.3 MiB**. `VmSize` is
1,238 MiB and is not consumed memory: it is the reserve the Go runtime maps and never touches.

**One preview was refused before anything was dialled**, naming a controller this instance does not drive, and
both lights' `last_send` stamps and the store's hash were taken either side of it. No preview was run against a
real light and neither light's configuration was written.

```console
$ curl -s -w 'HTTP=%{http_code}' -X POST '…/preview-finished?light=http%3A%2F%2F10.0.0.199'
HTTP=404
{"code":"com.github.aux.nothingmn.wled-printer-status/CONTROLLER_NOT_FOUND",
 "title":"This module drives no controller of that name",
 "detail":"This module drives no light called \"http://10.0.0.199\" that you may see. It drives 10.0.0.136, 10.0.0.253.",
 "params":{"controller":"http://10.0.0.199"},"retryable":false,"status":404,"instance":"/preview-finished"}

BEFORE http://10.0.0.136 {"at":"2026-12-10T20:57:08.397888366Z","ok":true}
BEFORE http://10.0.0.253 {"at":"2026-12-10T20:57:08.429271878Z","ok":true}
AFTER  http://10.0.0.136 {"at":"2026-12-10T20:57:08.397888366Z","ok":true}
AFTER  http://10.0.0.253 {"at":"2026-12-10T20:57:08.429271878Z","ok":true}
BEFORE c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
AFTER  c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
```

**The way back is `/home/robchartier/wled-rollback/0.10.1-1c4323e/`, and it holds `0.10.0`.** It carries
`release/wled-release-9394c3f/` (the eleven files including `checksums.txt`, which answers OK ten times),
`installed/` with the binary and the bundle the host ran, the schema-10 store as `store/config.json` with
`.owner` and its one snapshot, `resources.json`, `wled-settings-9394c3f.json` and
`ROLLBACK-0.10.0-9394c3f.md`. Its `SHA256SUMS` lists 24 entries and `sha256sum -c SHA256SUMS` answered OK for all
24 with exit `0`; a canonical `tar` of those 24 files hashes to
`a2a3034f9cc1c098f03507aa22c95514e1a2c7257fd7e666a53f5e456acbb5eb`. The store it archives is `c80b4238…a8979`
and the binary is `edc50bf4…`, both the digests the running instance held when the archive was taken, so the
document proves the way back by hash rather than by name. The way back is two halves — the store put back first,
then the release re-staged with `module add -approve -settings` and **one** restart.

## 19. `0.10.2`: a dialog read from the stream, and a picture that ends in a second

**The release exists to meet one sentence the operator said: "max 10 seconds to change the state to be
correct after an event."** Four changes are under that sentence and they are one declaration, not four:
a **dialog is read from the printer's telemetry stream**, a window a second, instead of waiting on the
fifteen-second periodic read; **a dialog outranks a job-starting phase**, so a machine that begins to heat
while its screen is waiting on a person shows the question and not the progress; **the panel's own segment
takes the frame's colour**, so the colour the segment falls back to when realtime ends is the colour the
frame decided; and **a picture that ends ends the controller's realtime mode** instead of waiting out the
controller's own hold. That last one was the 25-second tail: both of the operator's controllers answer
`if.live.timeout: 25` — twenty-five thousand milliseconds, not the twenty-five hundred the code assumed — so
a finished picture sat on the panel while the strip beside it had already moved on. The five light slots,
the five egress entries and the two ports are unchanged, and no route is added or removed: the manifest's only
changed line is the version, and `openapi.json` is untouched.

**Both halves of the version moved together, and no tag exists.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.10.2
$ grep -n 'release = extension.Version' main.go
129:	release = extension.Version("0.10.2")
$ git tag --list 'v0.10*'
v0.10.0                                    # v0.10.1 and v0.10.2 are both untagged
$ git diff c4dd557..8a59b44 -- module.yaml | grep '^[+-][^+-]'
-version: 0.10.1
+version: 0.10.2
$ git diff --name-only c4dd557..8a59b44 -- openapi.json | wc -l
0                                          # no route added or removed
$ grep -c '^  - option: light' module.yaml
5
```

**The release is nineteen files changed and 1,699 lines added**, of which the ones that decide the behaviour
are `internal/printer/device.go` (the dialog read out of the stream), `internal/wled/live.go` (leaving
realtime), `pixels.go` (the body under a picture, rewritten when the frame's colour moves) and
`internal/ddp/ddp.go`:

```console
$ git diff --stat c4dd557..8a59b44 | tail -1
 19 files changed, 1699 insertions(+), 99 deletions(-)
```

**The gates were clean on the committed commit, from `git archive 8a59b44`.** The tree had no uncommitted
tracked change, the export was 187 files, and each gate ran in `golang:1.26.11` as uid `1000`. `go.mod`
replaces the SDK with `./.core/sdk`, and `.core` is a gitignored symlink, so the export carries no SDK: it was
supplied by mounting the core checkout at `/work/prusa-connect` and creating `.core -> /work/prusa-connect` in
the export.

```console
$ gofmt -l .                      # printed nothing
$ go build ./...                  BUILD_OK
$ go vet ./...                    VET_OK
$ go test ./... -count=1
ok  github.com/nothingmn/wled-printer-status            7.359s
ok  github.com/nothingmn/wled-printer-status/internal/ddp     0.006s
ok  github.com/nothingmn/wled-printer-status/internal/matrix    0.004s
ok  github.com/nothingmn/wled-printer-status/internal/printer    0.005s
ok  github.com/nothingmn/wled-printer-status/internal/render    0.005s
ok  github.com/nothingmn/wled-printer-status/internal/text    0.004s
ok  github.com/nothingmn/wled-printer-status/internal/wled    0.253s
```

**The browser half is unchanged for the fourth release running**, so it is the running bundle copied and
proved by digest rather than rebuilt. `git diff --stat c4dd557..8a59b44 -- ui/` is empty, and the copy out of
`/config/config.d/wled-release-1c4323e/ui/` carries the two digests `0.10.1` served, byte for byte:

```console
$ git diff --stat c4dd557..8a59b44 -- ui/          # printed nothing
$ sha256sum release/ui/index.js release/ui/locales/en.json
800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a  release/ui/index.js
19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96  release/ui/locales/en.json
```

**The release directory is ten files and `checksums.txt`, and the manifest in it is the commit's
`module.yaml` by hash and not by the directory's name.** It is `264a116c…`, byte-identical to
`git show 8a59b44:module.yaml`, and it says `version: 0.10.2`.

| file | bytes | sha256 |
|---|---|---|
| `CHANGELOG.md` | 93,163 | `76665811851240b7063dff39d7c3e6ceda3f1d2704c4be0d62422db998c420d9` |
| `LICENSE` | 1,069 | `5922decdb71cc6bd930fe689cb1e2d55fd8b7d9ceb198245ce67d9eec4474c8e` |
| `module.yaml` | 16,842 | `264a116c15be9e8ccaf9fd7c3383883b5696dd8eb85ea81f0f8c59868355bd7a` |
| `README.md` | 67,274 | `c32cb3db5798c332fb60e5be07a507d147936b5f65cde2cb5fabc06b8d775dba` |
| `ui/index.js` | 305,175 | `800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a` |
| `ui/locales/en.json` | 57,608 | `19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96` |
| `wled-printer-status_darwin_arm64` | 11,641,698 | `8647121eaf6760e86c714bb4d7bd9d3e10ca1b7a209f7c567b3030611109fe46` |
| `wled-printer-status_linux_amd64` | 12,182,333 | `cb7b6142e9c3e2feb40faefd77718871ca953edeed853b0f4822e8c776c3c96c` |
| `wled-printer-status_linux_arm64` | 11,336,441 | `ee83331f1db98c6679ec9712dae9c9d0f5a099c02b445e954ff51da8b8cbc4d0` |
| `wled-printer-status_windows_amd64.exe` | 12,362,752 | `32110fb9cb3fde47747a12df0e917b7d7115017defa8247315ef09b7cada86f3` |

```console
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-8a59b44 && id -u && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**The linux binary is `cb7b6142…` at 12,182,333 B, and it is the digest `resources.json` records as the
service checksum**: the file the release holds, the file the core copied into `modules/`, and the
declaration's own record of it are one hash.

```console
$ python3 -c '…'   # the declaration, read out of config/config.d/resources.json
version: 0.10.2  constraint: 0.10.2  source: /config/config.d/wled-release-8a59b44
service checksum: sha256:cb7b6142e9c3e2feb40faefd77718871ca953edeed853b0f4822e8c776c3c96c
config: {"light1_address": "http://10.0.0.136", "light2_address": "http://10.0.0.253", "light3_address": "", "light4_address": "", "light5_address": ""}
```

**Staged as uid 10001, installed with `-settings`, one restart.** The settings document is
`/config/config.d/wled-settings-8a59b44.json`, 157 B, `67708f23…` — the same document `0.10.1` was installed
with, because the five options did not change and this is not a new approval:

```console
$ docker exec prusa_connect sha256sum /config/config.d/wled-settings-8a59b44.json
67708f2378b298a69573b1159644b63a7814b4e00acdef69dadbe5c5add25a61  /config/config.d/wled-settings-8a59b44.json
```

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.10.2 \
    -from /config/config.d/wled-release-8a59b44 \
    -approve -settings /config/config.d/wled-settings-8a59b44.json
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  setting     light1_address (url, no default). The address of a WLED controller on plain http, port 80 — …
  …  (the five settings, and the five egress entries)
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries view_resource, read_storage
  may check   whether a person may configure_resource (checks)
  may check   whether a person may operate_resource (checks)
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
```

The install command exited `0`. **Exactly one `docker restart prusa_connect`** followed, and the module was
serving `0.10.2` one and a half seconds later:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}} Health={{.State.Health.Status}}' prusa_connect
StartedAt=2026-12-10T21:45:36.82020302Z RestartCount=0 Health=healthy
$ docker logs prusa_connect | grep 'wled-printer-status 0.10.2 is serving on stdio'
time=2026-12-10T21:45:38.934Z level=INFO msg="wled-printer-status 0.10.2 is serving on stdio as pid 58"
time=2026-12-10T21:45:39.065Z level=INFO msg=readiness ready=true serving=7 declared=7 instances="[storage:local=ready/required sink:bedmesh=ready/optional …]"
```

### The proofs, each with its answer

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.10.2","contract":1,"store_schema":10,…}`, **two** bindings, `last_send.ok: true` on both, `Hermes MK4` `connected: true` |
| `GET …/frames` | `200`, `count: 2`: the panel **256**×**64**, 244 B; the strip **10**×**1**, 87 B, and the strip's picture is **segment 2** |
| `GET …/lights` | `200`, `slot_count: 5`, slots 1 and 2 `filled: true` (`http://10.0.0.136`, `http://10.0.0.253`), slots 3, 4 and 5 empty |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 7 declared 7`, `blocked: []` |
| the store | `version 10`, 2,259 B, `c80b4238…a8979` — unchanged from before the install |
| the module's errors | `docker logs prusa_connect \| grep wled-printer-status \| grep -c level=ERROR` → `0` |

### The three minutes, and the one thing that was not there

**No event occurred inside the sample, so the operator's bound was not measured.** The printer was already
in a dialog when the restart happened — `Hermes MK4` went `ATTENTION` at `21:41:20Z` and did not leave it — so
the state was already correct when the sample opened and stayed correct: there was no transition to time.
**The bound is unverified until a dialog opens or closes while somebody is watching.** What the window does
prove is that the state was steady and that all three surfaces agreed on it, which is a different claim from
becoming correct quickly, and it is the claim made below.

**The dialog's own code was not readable from this host.** No route on the module or the core serves the
printer's state tree, so `/dialog/code` — the value the module reads out of the telemetry stream through
`PathDialogCode` — is visible here only as its effect: the module's frame carries `reason: dialog`, which is
the decision that code produced. The last code the farm named was **`13805`**, the filament question, in
`telegram-printer-farm`'s log at `21:40:29Z` when it answered an earlier instance of it; whether the dialog up
during this sample was the same code is **unverified**, because the dialog was not answered and no log line
names it again.

180 readings, one a second, from `21:45:37Z` to `21:48:36Z`, recording the printer state, each binding's frame
colour and the reason behind it, the panel's own segment 0, the panel's `/json/info` `live`, and the strip's
segment 2:

| what changed | when | reading |
|---|---|---|
| module not yet serving | `21:45:37Z`–`21:45:39Z` | `/status` answers `RESOURCE_NOT_READY` (3 readings); the panel's segment 0 is already `[200,0,0]`, left there by `0.10.1`; the strip is still on its own `[8,255,0]` |
| serving, dialog held | `21:45:40Z` | `ATTENTION`, `reason: dialog`, frame `rgb(200,0,0)`, panel segment 0 `[200,0,0]`, panel `live=true` |
| strip borrowed its segment | `21:45:43Z` | both bindings `reason: dialog`; strip segment 2 `[200,0,0]`, the frame's colour |
| nothing | `21:45:43Z` → `21:48:36Z` | **174 readings, all five surfaces identical in every one**: `ATTENTION`, `dialog`, `200,0,0` on frame, panel and strip, `live=true` |

```console
$ python3 … # the transition scan over the 180 rows: every distinct combination, in order
2026-12-10T14:45:37.059-07:00 state=ERR:HTTPError  s136=200,0,0  s253=8,255,0
2026-12-10T14:45:40.985-07:00 state=ATTENTION  r136=dialog  f=200,0,0  s136=200,0,0  s253=ERR:timeout  live=True
2026-12-10T14:45:43.278-07:00 state=ATTENTION  r136=dialog  r253=dialog  f=200,0,0  s136=200,0,0  s253=200,0,0  live=True
```

**The three surfaces agreed at every reading after the module came up — 174 of 174 — and this is the half of
the release that can be checked without an event.** The module's frame, the panel's own segment and the strip's segment carry the same
`rgb(200,0,0)` while the dialog is up — which is the `0.10.2` fix, because the panel's segment is now rewritten
the moment the frame's colour moves rather than resting in the colour of the frame before it. The three rows
where the strip answered nothing are the strip's own web server failing to answer a `GET /json/state` inside
two seconds at `21:45:41Z`, `21:46:31Z` and `21:47:09Z`; the module's `last_send.ok` for that controller is
`true` throughout, and every neighbouring reading is `200,0,0`.

**A longer window changed nothing, which is the honest answer to the operator's sentence.** A second sample
of **900 readings over fifteen minutes**, from `21:49:02Z` to `22:04:01Z`, recorded the same five surfaces:
**899 of 900** agree on `ATTENTION`, `dialog`, `rgb(200,0,0)` and `live=true`, and the one that does not is a
single strip read timing out at `21:53:34Z`. The printer never left the dialog, so **neither direction of the
bound has a measured number**: into a dialog, and out of one, are both still untimed.

**What can be timed is the module's own leg, and it is under a millisecond.** Each binding stamps the moment it
took the reading and the moment it pushed the frame, so the two are comparable inside one process: over the 177
readings of the three-minute window where the module was serving, the push follows the reading by **0.0001 s
typical and 0.0009 s at worst**. That is the module's half only — it does not include the printer's telemetry
reaching this host, nor the controller applying what it is sent — so it says the release is not the slow part,
not that ten seconds was met.

**The one transition the deploy did produce was its own start, and it beat the bound.** From the first serving
line at `21:45:38.934Z` the panel carried the dialog picture at `21:45:40.112Z` and the strip its segment at
`21:45:41.850Z` — **1.2 s and 2.9 s**, both inside ten. That is a start-up and not a printer event, so it is
evidence that the path is short, not evidence that an event is caught in ten seconds.

**The panel is being sent red words on black, not a black rectangle, and the picture route says otherwise.**
Assembled out of the datagrams the module actually pushed — 490 DDP packets over eleven seconds, all to
`10.0.0.136` — one frame is **748 pixels of `(200,0,0)` on a black body**, pushed again every second:
the dialog's words in the frame's own colour. `GET …/frames` renders the same frame as **16,384 pixels of
black**, so a reader who checks the panel through `/frames` during a dialog would conclude the panel is dark
when it is not. The route is a rendering of the frame and not the bytes pushed, and that difference is recorded
here rather than fixed in a release nobody asked for.

```console
$ python3 … /tmp/ddp0102/ddp.pcap
udp packets 490
by destination {'10.0.0.136': 490}
=== 10.0.0.136 : 11 frame windows
  t=…373.0 distinct=2 top=[((0, 0, 0), 15636), ((200, 0, 0), 748)]
  t=…374.0 distinct=2 top=[((0, 0, 0), 15636), ((200, 0, 0), 748)]
```

**Memory is inside the declaration with room.** The manifest declares 32 MiB; measured with two bindings
holding a dialog, the process is 15,352 kB, and that is also its high-water mark.

```console
$ docker exec prusa_connect grep -E 'VmRSS|VmHWM|VmSize' /proc/58/status
VmSize:  1268328 kB
VmHWM:      15352 kB
VmRSS:      15352 kB
```

15,352 kB is **15.0 MiB against the 32 MiB cap**. `VmSize` is 1,238 MiB and is not consumed memory: it is the
reserve the Go runtime maps and never touches.

**The store came back byte-identical and did not step.** `grep -c "was upgraded"` over the container's log
answers `0`, the store is 2,259 B on both sides, and the start line says the set it runs is the store's own:

```console
$ docker exec prusa_connect sha256sum /config/config.d/module-data/wled-printer-status/config.json
c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979  …/config.json
$ docker logs prusa_connect | grep 'wled-printer-status: the set this start runs'
… level=INFO msg="wled-printer-status: the set this start runs is the one in this module's own store at /config/config.d/module-data/wled-printer-status/config.json, schema version 10 (2 bindings); the settings are a migration source and are not applied again"
```

**One preview was refused before anything was dialled**, naming a controller this instance does not drive, and
both lights' `last_send` stamps and the store's hash were taken either side of it. No preview was run against a
real light and neither light's configuration was written.

```console
$ curl -s -w 'HTTP=%{http_code}' -X POST '…/preview-finished?light=http%3A%2F%2F10.0.0.199'
HTTP=404
{"code":"com.github.aux.nothingmn.wled-printer-status/CONTROLLER_NOT_FOUND",
 "title":"This module drives no controller of that name",
 "detail":"This module drives no light called \"http://10.0.0.199\" that you may see. It drives 10.0.0.136, 10.0.0.253.",
 "params":{"controller":"http://10.0.0.199"},"retryable":false,"status":404,"instance":"/preview-finished"}

BEFORE http://10.0.0.136 {"at":"2026-12-10T21:49:01.951691033Z","ok":true}
BEFORE http://10.0.0.253 {"at":"2026-12-10T21:48:43.341110485Z","ok":true}
AFTER  http://10.0.0.136 {"at":"2026-12-10T21:49:01.951691033Z","ok":true}
AFTER  http://10.0.0.253 {"at":"2026-12-10T21:48:43.341110485Z","ok":true}
BEFORE c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
AFTER  c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979
```

**The way back is `/home/robchartier/wled-rollback/0.10.2-8a59b44/`, and it holds `0.10.1`.** It carries
`release/wled-release-1c4323e/` (the eleven files including `checksums.txt`, which answers OK ten times),
`installed/` with the binary and the bundle the host ran, the schema-10 store as `store/config.json` with
`.owner` and its one snapshot, `resources.json`, `wled-settings-1c4323e.json` and
`ROLLBACK-0.10.1-1c4323e.md`. Its `SHA256SUMS` lists 24 entries and `sha256sum -c SHA256SUMS` answered OK for
all 24 with exit `0`; a canonical `tar` of those 24 files hashes to
`e0330f9b4daa365dfb48f7783298494ac1b6216b86b4c8f3da07bce1ab50fdc6`. The store it archives is `c80b4238…a8979`
and the binary is `3830d8ea…`, both the digests the running instance held when the archive was taken. The way
back is two halves — the store put back first, then the release re-staged with `module add -approve -settings`
and **one** restart.

## 20. `0.10.3`: a dialog that has cleared stays cleared

**The release exists to meet one sentence the operator said: a dialog comes back after it clears.** `0.10.2`
made the light follow the dialog off the telemetry stream, a window a second, and it followed the machine one
moment too far. The tree the module accumulates keeps every path it was ever given, so the paths a dialog was
raised with outlived it: while a dialog was up the tree was right, and the instant the machine said it was gone
the tree still held `/dialog/code`, so the next thing to arrive put it back. Measured on the operator's own
lights, once a second:

```console
15:15:04  printer IDLE, no code   frame 200,0,0 dialog   <- just cleared
15:15:05  printer IDLE, no code   frame amber, panel amber, strip amber   <- 1 s: correct
15:15:07  printer IDLE, no code   frame 200,0,0 dialog   <- WRONG: red again with no dialog
15:15:10  printer IDLE, no code   frame amber           <- settles
```

An earlier clear relapsed for ten seconds the same way (`15:14:29`–`15:14:39`).

**The change is an ordering, not a flag and not a counter.** A clear is now *dated*: the read that carries no
dialog is an observation made at the moment the host answered, and the window that publishes `/dialog/code`,
`/dialog/title` and `/dialog/text` as `null` is an observation made at the time its envelope carries. The state
remembers the newest clear, and an observation may raise a dialog again only if it is **strictly newer** than
that clear. A record read has no date of its own — the host's answer is its own cache of the tree and says
nothing about when the machine published it — so it cannot outrank a clear it may predate; it can still fill in
the heading and body for a dialog a window has already raised. A dialog the machine raises afterwards is a
later observation and raises the light immediately, as before. Nothing an operator configures moves: same
store, same schema 10, same routes, and `module.yaml`'s only changed line is its version.

**Both halves of the version moved together, and no tag exists.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.10.3
$ grep -n 'release = extension.Version' main.go
129:\trelease = extension.Version("0.10.3")
$ git tag --list 'v0.10*'
v0.10.0                                    # v0.10.1, v0.10.2 and v0.10.3 are all untagged
$ git diff 2814a83..41c9f1a -- module.yaml | grep '^[+-][^+-]'
-version: 0.10.2
+version: 0.10.3
$ git diff --name-only 2814a83..41c9f1a -- openapi.json | wc -l
0                                          # no route added or removed
```

**The release is seven files changed and 348 lines added**, and the ones that decide the behaviour are
`internal/printer/printer.go` (the dated clear, and the refusal of an observation that is not newer) and
`internal/printer/device.go` (the record's dialog no longer raising one over a clear):

```console
$ git diff --stat 2814a83..41c9f1a
 CHANGELOG.md                             |  20 ++++
 internal/printer/device.go               |  36 +++++-
 internal/printer/dialogfreshness_test.go | 182 +++++++++++++++++++++++++++++++
 internal/printer/printer.go              | 107 +++++++++++++++++-
 internal/printer/telemetry.go            |   9 +-
 main.go                                  |   2 +-
 module.yaml                              |   2 +-
 7 files changed, 348 insertions(+), 10 deletions(-)
```

**The three new tests fail on `2814a83`, and the dialog tests that already passed there still pass.** The rule
is what is absent on `2814a83` — and so is the *field* the rule needs, because `Update` had no observation time
at all — so the before tree is `2814a83` plus that one field and its envelope wiring, plumbing and no rule, and
the new test file copied in unchanged. What the run measures is then the defect rather than a compile error.

```console
$ # export 2814a83, add Update.Seen + the envelope's time, copy the new test file in
$ go test ./internal/printer/ -count=1 -run 'TestAReplayedWindow|TestADialogObservedAfterTheClear|TestAReadThatHasNotCaughtUp' -v
=== RUN   TestAReplayedWindowDoesNotRaiseAClearedDialogAgain
    dialogfreshness_test.go:242: 1 s after the clear, a replayed window raised &{Code:13805 Title: Text:} again: the dialog came back
--- FAIL: TestAReplayedWindowDoesNotRaiseAClearedDialogAgain (0.00s)
=== RUN   TestADialogObservedAfterTheClearRaisesItImmediately
    dialogfreshness_test.go:271: an observation at the instant of the clear raised &{Code:13813 Title: Text:}: not newer is not newer
--- FAIL: TestADialogObservedAfterTheClearRaisesItImmediately (0.00s)
=== RUN   TestAReadThatHasNotCaughtUpDoesNotBringTheClearedDialogBack
    dialogfreshness_test.go:311: a read that had not caught up brought &{Code:13805 Title: Text:} back
--- FAIL: TestAReadThatHasNotCaughtUpDoesNotBringTheClearedDialogBack (0.00s)
```

**What each one pins.** `TestAReplayedWindowDoesNotRaiseAClearedDialogAgain` replays the window that raised the
dialog once a second for twelve seconds after the clear — the ten the operator counted and two more — and fails
on the first replay if the dialog comes back, or if the code reappears in the accumulated tree.
`TestADialogObservedAfterTheClearRaisesItImmediately` checks both sides of the ordering: an observation at the
very instant of the clear is not newer and is refused (this is the half that fails on `0.10.2`), and one a
microsecond later raises the dialog in the same fold. `TestAReadThatHasNotCaughtUpDoesNotBringTheClearedDialogBack`
is the live mechanism, in both places a record carries a dialog — the tree it holds and its typed `Dialog`
field — and then shows that a window newer than the clear still raises it, so the suppression is about age and
not about the source. The five `dialogfreshness_test.go` tests that shipped with `0.10.2` — arrival on the
stream, precedence over a read that has not caught up, clearing on a read with no dialog, a window not
forgetting the dialog it just brought, and the path-root guard — pass on both trees.

**Test counts, same command on both trees, `-count=1` with no cache:**

```console
$ go test ./... -count=1 -v | grep -c '^--- PASS'
2814a83 (as committed)   546 passing   0 failing   2 skipped
0.10.3 (41c9f1a)         549 passing   0 failing   2 skipped
```

The two skips are the same on both: `TestDialogWordingIsNotThePublishedTable` (it needs
`PRUSA_ERROR_CODES_TABLE`, a copy of a GPL-3.0 table that may not be committed here) and
`TestTheInstalledStoreMigratesToThisBuild` (it needs the installed store in place).

**The gates were clean on the working tree and again on the committed commit, from `git archive 41c9f1a`.**
The export was 187 files; each gate ran in `golang:1.26.11`. The export carries no SDK, so the core checkout
was mounted at `/work/prusa-connect` and `.core` recreated as `/work/prusa-connect` inside it.

```console
$ gofmt -l .                      # printed nothing
$ go build ./...                  BUILD_OK
$ go vet ./...                    VET_OK
$ go test ./... -count=1
ok  github.com/nothingmn/wled-printer-status            7.430s
ok  github.com/nothingmn/wled-printer-status/internal/ddp     0.006s
ok  github.com/nothingmn/wled-printer-status/internal/matrix    0.004s
ok  github.com/nothingmn/wled-printer-status/internal/printer    0.005s
ok  github.com/nothingmn/wled-printer-status/internal/render    0.005s
ok  github.com/nothingmn/wled-printer-status/internal/text    0.004s
ok  github.com/nothingmn/wled-printer-status/internal/wled    0.251s
$ CGO_ENABLED=1 go test -race ./...
ok  …/internal/printer    1.024s      # and the other six packages, all ok
```

**The browser half is unchanged for the fifth release running**, so it is the running bundle copied and proved
by digest rather than rebuilt:

```console
$ git diff --stat 2814a83..41c9f1a -- ui/          # printed nothing
$ sha256sum release/ui/index.js release/ui/locales/en.json
800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a  release/ui/index.js
19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96  release/ui/locales/en.json
```

**The release directory is ten files and `checksums.txt`, and the manifest in it is the commit's
`module.yaml` by hash.** It is `e9a8dc37…`, byte-identical to `git show 41c9f1a:module.yaml`, and it says
`version: 0.10.3`.

| file | bytes | sha256 |
|---|---|---|
| `CHANGELOG.md` | 94,723 | `0bad22e97ab3f596749587059d6fd42469a86d6f8c8d5f546cc28ba31dc2e20f` |
| `LICENSE` | 1,069 | `5922decdb71cc6bd930fe689cb1e2d55fd8b7d9ceb198245ce67d9eec4474c8e` |
| `module.yaml` | 16,842 | `e9a8dc37d1f259bb8b18068981865df37647f9779401de37cbb4f9eaeb2d016d` |
| `README.md` | 67,274 | `c32cb3db5798c332fb60e5be07a507d147936b5f65cde2cb5fabc06b8d775dba` |
| `ui/index.js` | 305,175 | `800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a` |
| `ui/locales/en.json` | 57,608 | `19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96` |
| `wled-printer-status_darwin_arm64` | 11,658,434 | `d9aae778acec17454cfaedfc5567530d94845e4bfd74d8b1b31b4af57b7571e1` |
| `wled-printer-status_linux_amd64` | 12,187,933 | `27fcb543e8b60d836c1a655d0170a0693a904cebccc34a9a3a2718f3fd9249ac` |
| `wled-printer-status_linux_arm64` | 11,337,721 | `d0157f1fa5cfa7b48fc308b48e71bbec23b7d9fddaeb48ac010e168dfda1f1e1` |
| `wled-printer-status_windows_amd64.exe` | 12,370,432 | `4a8d5d9e396dfb98685ab5bc502cb839eb748f6205367eef8dea2dade5f379c2` |

```console
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-41c9f1a && id -u && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**Staging this release needed one correction the last release did not**, and it is worth recording because it
will happen again: `docker cp` writes the files as the host's own uid, and this container drops
`CAP_DAC_OVERRIDE`, so neither `docker exec -u 0 chown` nor the module's own user can change them afterwards.
The ownership was corrected from a second container with the config volume mounted as its root:

```console
$ docker run --rm -v prusa-connect_prusa_connect_config:/c golang:1.26.11 \
    sh -c 'chown -R 10001:10001 /c/wled-release-41c9f1a && chmod 755 /c/wled-release-41c9f1a'
$ docker run --rm -v prusa-connect_prusa_connect_config:/c golang:1.26.11 \
    sh -c 'chown 10001:10001 /c/wled-settings-41c9f1a.json && chmod 644 /c/wled-settings-41c9f1a.json'
```

**Installed with `-settings`, one restart.** The settings document is
`/config/config.d/wled-settings-41c9f1a.json`, 157 B, `67708f23…` — the same document `0.10.1` and `0.10.2`
were installed with, because the five options did not change and this is not a new approval:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.10.3 \
    -from /config/config.d/wled-release-41c9f1a \
    -approve -settings /config/config.d/wled-settings-41c9f1a.json
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  setting     light1_address … light5_address   (the five settings, unchanged from 0.10.2)
  connects to the host in the setting light1_address port 80,4048 from the process: …
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries view_resource, read_storage
  may check   whether a person may configure_resource (checks)
  may check   whether a person may operate_resource (checks)
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
```

The install exited `0`. **Exactly one `docker restart prusa_connect`** followed, and the module was serving
`0.10.3` two seconds later:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}} Health={{.State.Health.Status}}' prusa_connect
StartedAt=2026-12-10T22:24:58.67074195Z RestartCount=0 Health=healthy
$ docker logs prusa_connect | grep 'wled-printer-status 0.10.3 is serving on stdio'
time=2026-12-10T22:25:00.347Z level=INFO msg="wled-printer-status 0.10.3 is serving on stdio as pid 49"
time=2026-12-10T22:25:00.367Z level=INFO msg="wled-printer-status: the set this start runs is the one in this module's own store at /config/config.d/module-data/wled-printer-status/config.json, schema version 10 (2 bindings); the settings are a migration source and are not applied again"
```

**The linux binary is `27fcb543…` at 12,187,933 B, and it is the digest `resources.json` records as the
service checksum**: the file the release holds, the file the core copied into `modules/`, and the declaration's
own record of it are one hash.

```console
$ python3 …   # the declaration, read out of config/config.d/resources.json
version: 0.10.3  constraint: 0.10.3  source: /config/config.d/wled-release-41c9f1a
service checksum: sha256:27fcb543e8b60d836c1a655d0170a0693a904cebccc34a9a3a2718f3fd9249ac
assets  checksum: sha256:3af5ba427d870abcc0c1a26e75bf0953a6f34daeb18f3e60d7e696be0a8c225a
```

### The proofs, each with its answer

| read | answer |
|---|---|
| `GET …/status` | `200`, `build` `{"version":"0.10.3","contract":1,"store_schema":10,…}`, **two** bindings, `last_send.ok: true` on both, `Hermes MK4` `connected: true` |
| `GET /api/v1/readiness` | `200`, `ready: true`, `serving 7 declared 7`, `blocked: []` |
| the store | `version 10`, 2,259 B, `c80b4238…a8979` — unchanged from before the install |
| the module's errors | `docker logs prusa_connect \| grep -c level=ERROR` → `0` (after the install and again after the sample) |
| memory | `VmRSS` and `VmHWM` **17,448 kB** = **17.0 MiB against the 32 MiB cap**; `VmSize` 1,238,332 kB is the Go runtime's untouched reserve |

**One preview was refused before anything was dialled**, naming a controller this instance does not drive, and
both lights' `last_send` stamps were taken either side of it. No preview was run against a real light and
neither light's configuration was written.

```console
$ curl -s -w 'HTTP=%{http_code}' -X POST '…/preview-finished?light=http://10.0.0.199'
HTTP=404
{"code":"com.github.aux.nothingmn.wled-printer-status/CONTROLLER_NOT_FOUND",
 "title":"This module drives no controller of that name",
 "detail":"This module drives no light called \"http://10.0.0.199\" that you may see. It drives 10.0.0.136, 10.0.0.253.",
 "params":{"controller":"http://10.0.0.199"},"retryable":false,"status":404,"instance":"/preview-finished"}

BEFORE http://10.0.0.136 {"at":"2026-12-10T22:25:01.386277158Z","ok":true}
BEFORE http://10.0.0.253 {"at":"2026-12-10T22:25:01.455722753Z","ok":true}
AFTER  http://10.0.0.136 {"at":"2026-12-10T22:25:01.386277158Z","ok":true}
AFTER  http://10.0.0.253 {"at":"2026-12-10T22:25:01.455722753Z","ok":true}
```

### The three minutes, and the one thing that was not there

**No dialog appeared or cleared inside the sample, so the relapse was not observed live.** The printer was
`IDLE` with no code at every one of the **180 readings**, from `15:25:46` to `15:28:46` MST — the machine raised
nothing, so there was no clear for the fix to hold. **The relapse is proved by the tests and not yet by the
lights**: it can only be shown by a dialog clearing, and that needs one to be raised and answered.

What the window does prove is that the released binary holds a steady state and that every surface agrees on
it. Reading, once a second: the printer state, the module's frame colour and reason, the panel's own segment 2
on `10.0.0.253`, that controller's `/json/info` `live`, and the strip `10.0.0.136`'s segment 0.

```console
$ python3 /tmp/sample.py 180
15:25:46 state=IDLE code=- frame=210,165,0 reason=not-a-live-job panel=210,165,0 panellive=False live=False strip=210,165,0
…
15:28:46 state=IDLE code=- frame=210,165,0 reason=not-a-live-job panel=210,165,0 panellive=False live=False strip=210,165,0
---- transitions ----
15:25:46  first: {'state': 'IDLE', 'code': '-', 'frame': '210,165,0', 'reason': 'not-a-live-job',
                  'panel': '210,165,0', 'panellive': False, 'live': False, 'strip': '210,165,0'}
samples: 180
```

**180 readings, zero transitions, all five surfaces identical in every one.** No `live=true` anywhere, which is
the right resting state for a printer with no job: the panel is not being pushed pixels, so it holds its own
configuration's colour, and that colour is the frame's amber because both controllers were left in the frame's
colour by the release before this one.

**The way back is `/home/robchartier/wled-rollback/0.10.3-41c9f1a/`, and it holds `0.10.2`.** It carries
`release/wled-release-8a59b44/` (the eleven files including `checksums.txt`, which answers OK ten times),
`installed/` with the binary `cb7b6142…` and the bundle the host ran, the schema-10 store as
`store/config.json` (`c80b4238…a8979`, 2,259 B) with `.owner` and its one snapshot, `resources.json`
(`2b504d56…`), `wled-settings-8a59b44.json` (`67708f23…`, 157 B) and `ROLLBACK-0.10.2-8a59b44.md`. Its
`SHA256SUMS` lists 24 entries and `sha256sum -c SHA256SUMS` answered OK for all 24 with exit `0`; a canonical
`tar` of those 24 files hashes to `dbfccbc836a74f1f02e3911564f593834ec5bf320bfc1acae10f628396a2f942`. The
store it archives is `c80b4238…a8979` and the binary is `cb7b6142…`, both the digests the running instance held
when the archive was taken. The way back is two halves — the store put back first, then the release re-staged
with `module add -approve -settings` and **one** restart.

## 21. `0.11.0`: the panel says what the printer is waiting for

**The release exists to meet a thing the operator said while he was changing filament: the panel was amber
and it carried the print's name, which told him nothing.** The machine knew three things the panel did not
say — the material loaded in head 0 (`FLEX`), the temperature it was driving the nozzle to (`177.3 -> 240`),
and the material the file asked for (`…_0.2mm_PETG_…`) — and the last of those is the one worth catching: a
print started on the wrong filament fails an hour in, and the panel is the only screen in the room.

```
/state = BUSY                      (no dialog, no /dialog/code at all)
/job/display = L50_sealFlashlight_1_0.4n_0.2mm_PETG_MK4IS_8m.gcode
/job/progress = 0
/tools/0/material_package_instance/package/material/abbreviation = FLEX
/tools/0/nozzle_temp = 177.3   /tools/0/nozzle_target_temp = 240
```

**What the panel now says, in this order, while the printer has taken a job and is not printing it** — the
frame's own `starting` reason, which is `BUSY` at 0 %:

| case | the two lines |
|---|---|
| the loaded material and the file's disagree | `FLEX LOADED` / `FILE SAYS PETG` |
| otherwise, the nozzle below its target | `HEATING TO 240` / `FOR FLEX` |
| otherwise | today's picture, unchanged |

Two lines at most, 42 characters a line — the panel's own width at the scale the dialog's text is set in —
refused rather than clipped, and the band is shortened to one line rather than one line being cut. The
statement stands where the digits and the name stand, so a layout with `name` off is not given it. A dialog
still outranks all of it, and a printing job keeps the picture it had.

**The parse, and its limits.** PrusaSlicer writes the material into the file name after the layer height.
This build reads **the part immediately after the layer height**, and only when it is a material on a finite
list — `PLA`, `PETG`, `ABS`, `ASA`, `TPU`, `FLEX`, `PA`, `PC`, `PVA`, `PVB`, `HIPS`, `CPE`, `PP`, `PEEK`,
`PEI`, `POM`, `TPE`, `BVOH`, `PVP`, `PCTG`, `PET`. A `-CF` or `CF` suffix is part of the material
(`PETG-CF`) and is taken off before the two sides are compared, so a PETG-CF spool on a PETG file is not a
mismatch. A name with no recognised token claims nothing at all — not a mismatch and not a material — and a
mismatch is claimed only when both sides are known and differ. The words are two statements of fact rather
than a verdict, because the parse is a heuristic and a false positive must not read as an accusation.

**Both halves moved together, and no tag exists.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.11.0
$ grep -n 'release = extension.Version' main.go
129:\trelease = extension.Version("0.11.0")
$ git tag --list 'v0.11*'
                                           # v0.11.0 is untagged, as v0.10.1 to v0.10.3 are
$ git diff 99c6f1a..e9eb2ba -- module.yaml | grep '^[+-][^+-]'
-version: 0.10.3
+version: 0.11.0
$ git diff --stat 99c6f1a..e9eb2ba | tail -1
 8 files changed, 747 insertions(+), 2 deletions(-)
```

**`module.yaml`'s only changed line is its version**, so `sends`, the five options, the ports and the five
egress entries are byte for byte what `0.10.3` shipped, there is no new route (`openapi.json` is untouched)
and the store schema is unchanged at 10.

**The gates, on the committed commit, in `golang:1.26.11` as uid `1000`.** The SDK is a gitignored symlink,
so the export carries none: the core checkout was mounted and `.core` recreated inside it.

```console
$ gofmt -l .                      # printed nothing
$ go build ./...                  BUILD_OK
$ go vet ./...                    VET_OK
$ go test ./... -count=1
ok  github.com/nothingmn/wled-printer-status                   6.938s
ok  github.com/nothingmn/wled-printer-status/internal/ddp      0.007s
ok  github.com/nothingmn/wled-printer-status/internal/matrix   0.005s
ok  github.com/nothingmn/wled-printer-status/internal/printer  0.006s
ok  github.com/nothingmn/wled-printer-status/internal/render   0.006s
ok  github.com/nothingmn/wled-printer-status/internal/text     0.004s
ok  github.com/nothingmn/wled-printer-status/internal/wled     0.252s
$ CGO_ENABLED=1 go test -race ./...
ok  … all seven packages, 1.0 to 8.6 s each
```

**The four tests this release is judged by.**

```console
$ go test ./internal/render -run Waiting -v
--- PASS: TestTheWaitingStatementFitsThePanel
$ go test . -run 'Mismatched|Matching|DialogOutranks' -v
--- PASS: TestAMismatchedSpoolIsDrawnOnThePanel
--- PASS: TestAMatchingSpoolKeepsThePictureItHad
--- PASS: TestADialogOutranksWhatThePrinterIsWaitingOn
```

`TestThePanelNamesTheMismatchWhileThePrinterWaits` and `TestTheFilesMaterialIsReadOutOfTheSlicersOwnParts`
in `internal/render/waiting_test.go` are the words and the parse — the live case, a matching spool, a
lower-case name, `PETG-CF`, `PACF`, `ASA-CF`, a name with no layer height, and a layer height with
something that is not a material after it. `TestAMismatchedSpoolIsDrawnOnThePanel` draws the two lines on
the operator's 256x64 geometry and compares the lit pixels to those two lines stamped directly, so a blank
or re-wrapped panel fails. `TestTheWaitingStatementFitsThePanel` walks every phrase against the 42-column
budget, so a longer sentence fails here rather than on the wall.

**The release is ten files and `checksums.txt`, the manifest the commit's own `module.yaml`:**

| file | bytes | sha256 |
|---|---|---|
| `CHANGELOG.md` | 96,088 | `839acf46c1dcd9060fe0fc6ad5766e3008754b11d5ed30a19d6cae9f4261fa86` |
| `LICENSE` | 1,069 | `5922decdb71cc6bd930fe689cb1e2d55fd8b7d9ceb198245ce67d9eec4474c8e` |
| `module.yaml` | 16,842 | `6489ec6b6881950eaaf7a6b2ea6a367f28e811dca35c759e393630e54b482ec3` |
| `README.md` | 67,608 | `e669cbef05385ba735641bf70c3ee1b03af2d5adf8b12d899fa9aebf218a28cf` |
| `ui/index.js` | 305,175 | `800e3992eae578f978e15bb701a92c35ca88eab154c2785b3890fdcd44455f6a` |
| `ui/locales/en.json` | 57,608 | `19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96` |
| `wled-printer-status_darwin_arm64` | 11,675,922 | `505add8c68fbab1996131da300e5208b4a8185f1bf3b9c870312f74f37bec75b` |
| `wled-printer-status_linux_amd64` | 12,200,036 | `e07eb1f179bd52233bb4b38dccaeb28f93b9db53093b6aab2376e3b60d9f1e37` |
| `wled-printer-status_linux_arm64` | 11,341,504 | `9c7366ef4dbcac821adb340831f61596ee0e0a8b059729797c9337094df6c2a9` |
| `wled-printer-status_windows_amd64.exe` | 12,381,184 | `db2d30463cf8bb5172fb25c92a0c6a2ae14bdd42fc341cffe91be842abf82af6` |

**The browser half is unchanged for the sixth release running** — `git diff HEAD~1 -- ui/` is empty — so the
running bundle is the `0.10.1` one copied out of `/config/config.d/wled-release-41c9f1a/ui/`, and its two
digests are the two above.

```console
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-e9eb2ba && id -u && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**Installed with `-settings`, one restart.** The settings document is
`/config/config.d/wled-settings-e9eb2ba.json`, 157 B, a copy of the `67708f23…` document every release since
`0.10.1` was approved with, because the five options did not change and this is not a new approval:

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.11.0 \
    -from /config/config.d/wled-release-e9eb2ba \
    -approve -settings /config/config.d/wled-settings-e9eb2ba.json
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  setting     light1_address … light5_address   (the five settings, unchanged from 0.10.3)
  connects to the host in the setting light1_address port 80,4048 from the process: …
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries view_resource, read_storage
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
EXIT=0
```

**Exactly one `docker restart prusa_connect`**, and the module was serving `0.11.0` two seconds later:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}} Health={{.State.Health.Status}}' prusa_connect
StartedAt=2026-12-10T22:42:04.249504912Z RestartCount=0 Health=healthy
$ docker logs prusa_connect | grep 'wled-printer-status 0.11.0 is serving'
time=2026-12-10T22:42:06.083Z level=INFO msg="wled-printer-status 0.11.0 is serving on stdio as pid 41"
```

**The declaration's service checksum is the release's linux binary**, `e07eb1f1…`, and the assets checksum
is `80eaeed8…`.

### The proofs, each with its answer

| read | answer |
|---|---|
| `GET …/status` | `build` `{"version":"0.11.0",…}`, two bindings, `last_send.ok: true` on both, `Hermes MK4` `connected: true` |
| `GET /api/v1/readiness` | `ready: true`, `serving 7 declared 7`, `blocked: []` |
| the store | `version 10`, 2,259 B, `c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979` — unchanged from before the install |
| the module's errors | `docker logs prusa_connect \| grep level=ERROR \| grep -c 2026-12-10` → `0`; the thirteen in the log are the core's own dashboard faults from 2026-11-24 to 11-30 |
| memory | `VmRSS` and `VmHWM` **17,500 kB = 17.1 MiB against the 32 MiB cap** |

### The three minutes, and what the panel actually said

**The printer had moved past the filament change before the install**, so the mismatch and heating lines
were not seen on the wall. What it was doing instead is the honest answer to "what did the panel say":
`BUSY`, with **no `/job/progress` at all** and **no material reported** on head 0, the nozzle at its 240
target, and the frame amber with no percentage and no name — `progress-unknown`, which is the picture this
release deliberately leaves alone. Every sample below is that same picture, once a second for three
minutes, on both lights:

```console
$ python3 /tmp/sample3.py 180
15:42:45 10.0.0.136  state=BUSY pct=-1 reason=progress-unknown mat=None noz=240/240 frame=210,165,0 seg=210,165,0 stop=256
15:42:45 10.0.0.253  state=BUSY pct=-1 reason=progress-unknown mat=None noz=240/240 frame=210,165,0 seg=210,165,0 stop=24
…
15:46:10 10.0.0.253  state=BUSY pct=-1 reason=progress-unknown mat=None noz=239.8/240 frame=210,165,0 seg=210,165,0 stop=24
---- transitions ----
10.0.0.136 samples=180   first ('BUSY','progress-unknown',-1,None,240,'210,165,0','210,165,0')
10.0.0.253 samples=180   first ('BUSY','progress-unknown',-1,None,240,'210,165,0','210,165,0')
```

**360 readings, no transition of state, reason or colour on either light**: the only thing that moved was
the nozzle, between 239.8 and 240.1, exactly the half-degree slack the heating line holds so that a panel
does not twitch. Both segments held the frame's amber, `210,165,0`, in every reading — the strip on segment
0 of `10.0.0.136` and the panel on segment 2 of `10.0.0.253` — and neither configuration was written.

**So the feature is proved by the tests and not yet by the lights**, and the reason is worth recording:
during a filament change the machine publishes `/job/progress = 0` and `BUSY`, which is the frame's
`starting` reason and where the statement fires; once the job has been taken but the firmware publishes no
progress path at all, the frame is `progress-unknown` and this release says nothing new. When the operator
next changes filament on a job the machine has taken at 0 %, the two lines are what the panel will show.

**The way back is `/home/robchartier/wled-rollback/0.11.0-e9eb2ba/`, and it holds `0.10.3`.** It carries
`release/wled-release-41c9f1a/` (the eleven files including `checksums.txt`), `installed/module/` with the
binary and the bundle the host ran, the schema-10 store as `store/config.json`
(`c80b4238…a8979`, 2,259 B) with `.owner` and its one snapshot, `resources.json`,
`wled-settings-41c9f1a.json` (`67708f23…`, 157 B) and `ROLLBACK-0.10.3-41c9f1a.md`. Its `SHA256SUMS` lists
24 entries and `sha256sum -c SHA256SUMS` answered 24 times OK. The way back is two halves — the store put
back first, then the release re-staged with `module add -approve -settings` and **one** restart.
## 22. `0.12.0`: as much as the module truthfully knows, while it knows it

**The release exists to meet one sentence of the operator's: a light and a screen should show as much as they
truthfully know during the in-between stages, rather than nothing or something stale.** It is three changes and
none of them adds a setting, a route, a port or an egress entry.

**One live line on the Overview.** Under the printer's name the row now reads the machine's state and then each
fact the module actually knows, in a fixed order, built by one function on the server:

| measured now | the line |
|---|---|
| `BUSY`, no spool reported, nozzle 239.9 → 240, bed 24.2 → 0 | `BUSY · nozzle 240/240 °C · bed 24/0 °C · no filament loaded` |
| the same machine with `PETG` in head 0 | `BUSY · nozzle 240/240 °C · bed 24/0 °C` |
| a printer whose bed it has not reported | `BUSY · nozzle 240/240 °C` |
| an idle machine, which reports no spool because it reports none unless a job runs | `IDLE` — nothing about filament |

A temperature is `current/target` in whole degrees, one spelling; a value the printer has not reported drops its
clause rather than printing a dash or a zero; and `no filament loaded` is said only while the machine is `BUSY` or
`PRINTING`, because that is the only time the printer would have reported a spool. The line travels as `frame.line`
on `GET /status` and `GET /frames`, so it updates on the row's own poll and costs no request of its own, and both
the Overview and Diagnostics print what the module built instead of each spelling the facts its own way.

**The panel says `NO FILAMENT`.** A machine that has taken a job and reports no material in head 0 says
`NO FILAMENT`, and `LOAD IT TO START` under it when a job is waiting:

| case, in this order | the two lines |
|---|---|
| a dialog is open | the dialog's own words (unchanged) |
| a spool this build can name against a file that names another | `FLEX LOADED` / `FILE SAYS PETG` |
| no material reported at all, and a job on the bed | `NO FILAMENT` / `LOAD IT TO START` |
| otherwise, the nozzle below its target | `HEATING TO 240` / `FOR FLEX` |
| otherwise | today's picture, unchanged |

The state that produced it is the one the operator hit: `BUSY`, **no `/job/progress` path at all**, no material,
nozzle at target — the `progress-unknown` frame 0.11.0 deliberately left alone. It answers there as well as on the
`starting` frame, and an idle or finished machine says nothing about filament at all.

**`GET /frames` reports the picture that was actually pushed.** It had lied twice on this panel: 16,384 black
pixels while a dialog was up, and one flat colour while the panel was lit amber. Both had one cause — the route
reconstructed the picture from a frame that had lost a fact the painter still had — so it no longer reconstructs
anything it can read off the write. The writer publishes the array it hands the light, on the pixel path and on the
segment-body path, and the route serves those bytes: `image.source` is `pushed` for that, and `frame` for the
reconstruction a binding that has published nothing still gets, which now carries a sentence saying it is an
approximation rather than passing itself off as what is on the wall. The route's shape is otherwise unchanged.

**Both halves moved together, and no tag exists.**

```console
$ grep -n '^version:' module.yaml
17:version: 0.12.0
$ grep -n 'release = extension.Version' main.go
129:	release = extension.Version("0.12.0")
$ git tag --list 'v0.12*'
                                           # v0.12.0 is untagged, as v0.10.1 to v0.11.0 are
$ git diff b82ea40..4e93d67 -- module.yaml | grep '^[+-][^+-]'
-version: 0.11.0
+version: 0.12.0
$ git diff --stat b82ea40..4e93d67 | tail -1
 19 files changed, 1180 insertions(+), 45 deletions(-)
```

**`module.yaml`'s only changed line is its version**, so `sends`, the five options, the ports and the five egress
entries are byte for byte what `0.11.0` shipped, `openapi.json` is untouched, and the store schema is unchanged at
10.

**The gates, on the committed commit.** Go in `golang:1.26.11` as uid `1000`, with the tree and the SDK checkout
mounted and `.core` recreated as the relative symlink `../prusa-connect` the manifest's `replace` names:

```console
$ gofmt -l .                      # printed nothing
$ go build ./...                  BUILD_OK
$ go vet ./...                    VET_OK
$ go test ./... -count=1
ok  github.com/nothingmn/wled-printer-status                   8.643s
ok  github.com/nothingmn/wled-printer-status/internal/ddp      0.007s
ok  github.com/nothingmn/wled-printer-status/internal/matrix   0.004s
ok  github.com/nothingmn/wled-printer-status/internal/printer  0.005s
ok  github.com/nothingmn/wled-printer-status/internal/render   0.006s
ok  github.com/nothingmn/wled-printer-status/internal/text     0.003s
ok  github.com/nothingmn/wled-printer-status/internal/wled     0.252s
$ CGO_ENABLED=1 go test -race ./...
ok  … all seven packages, 1.0 to 10.0 s each
```

The UI half in `node:22-bookworm`, as uid `1000`, with `pnpm@11.3.0` on a store under `/tmp`:

```console
$ pnpm install --frozen-lockfile --store-dir /tmp/pnpm-store && pnpm run check && pnpm run build
svelte-check found 0 errors and 0 warnings
vite v8.3.4 building client environment for production...
dist/ui/index.js  305.41 kB │ gzip: 59.00 kB
✓ built in 711ms
```

The catalogue is still flat — one `key: "sentence"` per line, 628 keys, no nested object — which is the shape the
host's `t()` reads.

**The tests this release is judged by.**

```console
$ go test ./internal/render -run 'LiveLine|NoFilament|PanelSays|PanelStays|MismatchOutranks|HeatingIsNot' -v
--- PASS: TestTheLiveLineSaysEveryClauseItKnows
--- PASS: TestTheLiveLineDropsAClauseItDoesNotKnow
--- PASS: TestTheLiveLineSaysNothingAboutFilamentWhenItCannotKnow
--- PASS: TestTheLiveLineIsTheLineTheOperatorAskedFor
--- PASS: TestTheLiveLineNeedsAState
--- PASS: TestThePanelSaysNoFilamentOnABusyMachine
--- PASS: TestThePanelSaysOnlyTheFactWhenNoJobIsWaiting
--- PASS: TestThePanelStaysQuietAboutFilamentOnAnIdleMachine
--- PASS: TestAMismatchOutranksNoFilament
--- PASS: TestHeatingIsNotSaidOverAnEmptyHead
$ go test . -run 'ThePictureIsTheOneTheWriterPushed|APictureThatWasNeverPushed|APictureThatCannotBeDrawn' -v
--- PASS: TestThePictureIsTheOneTheWriterPushed
--- PASS: TestAPictureThatWasNeverPushedIsLabelled
--- PASS: TestAPictureThatCannotBeDrawnIsSaidNotBlanked
```

`TestTheLiveLineSaysEveryClauseItKnows` and `TestTheLiveLineDropsAClauseItDoesNotKnow` are the line as a pure
function: every clause when the values are known, and each clause dropped — not blanked, not zeroed — when its
value is missing. `TestTheLiveLineSaysNothingAboutFilamentWhenItCannotKnow` is the trap: an empty `material` on an
`IDLE`, `FINISHED`, `STOPPED` or unreachable machine is silence, and only `BUSY` and `PRINTING` earn the sentence.
`TestTheLiveLineIsTheLineTheOperatorAskedFor` pins today's measured numbers to the exact string.
`TestThePictureIsTheOneTheWriterPushed` publishes an array no renderer would draw — a diagonal across a panel —
and reads it back out of the route pixel for pixel, so a route that recomposed the picture fails it.

Two 0.11.0 assertions moved with the behaviour and are named here rather than quietly edited:
`TestAMatchingSpoolKeepsThePictureItHad` keeps the spool on its comparison frame and drops only the readings
around it, because a frame with no facts at all is now a `NO FILAMENT` frame; and the "a printer that reported no
material and no heater said nothing" line in `TestTheFilesMaterialIsReadOutOfTheSlicersOwnParts` now expects the
no-filament pair, which is the case this release exists for.

**The release is ten files and `checksums.txt`, every one of them out of commit `4e93d67`:**

| file | bytes | sha256 |
|---|---|---|
| `CHANGELOG.md` | 98,539 | `8b3d2508b6b15cc257129a19bedd420857cdc34fa177eb05e07f1ce0978c9785` |
| `LICENSE` | 1,069 | `5922decdb71cc6bd930fe689cb1e2d55fd8b7d9ceb198245ce67d9eec4474c8e` |
| `module.yaml` | 16,842 | `f21c107335512e8746765c4c196c1abd435f7e17f4e585e996b645fe050f2608` |
| `README.md` | 67,608 | `e669cbef05385ba735641bf70c3ee1b03af2d5adf8b12d899fa9aebf218a28cf` |
| `ui/index.js` | 305,418 | `ca7b5f4b01b15ef862d154e0bf46d7615be85b69fcc90866c659610247ac4dee` |
| `ui/locales/en.json` | 57,608 | `19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96` |
| `wled-printer-status_darwin_arm64` | 11,693,346 | `9001a94c67fd8f31181edea6a44b45dfcda76b8eec6922c5ea78098f4a0e720f` |
| `wled-printer-status_linux_amd64` | 12,216,698 | `10bcf2915b054f35cba4eb2d13fabd985c4a97fc0f18c378f3fa65663291ad5b` |
| `wled-printer-status_linux_arm64` | 11,345,086 | `97d1ecbf352716ac080b5feb4dcb683dc918709bfd546e28bbf5bb247d6cc3e8` |
| `wled-printer-status_windows_amd64.exe` | 12,398,080 | `6a2e1984711ba518730e307c794e70d811bb4a4336e89a8e5448c3e09a809557` |

**The browser half changed this release** — `ui/src/overview.svelte`, `ui/src/diagnostics.svelte`,
`ui/src/format.ts` and `ui/src/api.ts` all moved — so the release carries a bundle built in the same act, and its
digest is the installed one rather than 0.11.0's `800e3992…`:

```console
$ docker exec prusa_connect sh -c 'cd /config/config.d && sha256sum wled-release-4e93d67/ui/index.js modules/wled-printer-status/bundle/ui/index.js'
ca7b5f4b01b15ef862d154e0bf46d7615be85b69fcc90866c659610247ac4dee  wled-release-4e93d67/ui/index.js
ca7b5f4b01b15ef862d154e0bf46d7615be85b69fcc90866c659610247ac4dee  modules/wled-printer-status/bundle/ui/index.js
```

```console
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-4e93d67 && id -u && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

The ten files are owned `10001:10001` on the volume. The config volume is root-owned on the host, so the staging
copy is chowned from a throwaway root container over the volume and the verification is run **as 10001** from
inside the module's own container, which is the identity the host installs it as.

**Installed with `-settings`, one restart.** The settings document is
`/config/config.d/wled-settings-4e93d67.json`, 157 B, `67708f23…`, a copy of the document every release since
`0.10.1` was approved with: the five options did not change, so this is not a new approval.

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.12.0 \
    -from /config/config.d/wled-release-4e93d67 \
    -approve -settings /config/config.d/wled-settings-4e93d67.json
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  setting     light1_address … light5_address   (the five settings, unchanged from 0.11.0)
  connects to the host in the setting light1_address port 80,4048 from the process: …
  granted     org:local#viewer@sink:wled-printer-status for observe. The viewer role also carries view_resource, read_storage
  may check   whether a person may configure_resource (checks)
  may check   whether a person may operate_resource (checks)
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0
```

**Exactly one `docker restart prusa_connect`**, and the module was serving `0.12.0` under a second later:

```console
$ docker inspect -f 'StartedAt={{.State.StartedAt}} RestartCount={{.RestartCount}} Health={{.State.Health.Status}}' prusa_connect
StartedAt=2026-12-10T23:01:59.078381138Z RestartCount=0 Health=healthy
$ docker logs prusa_connect --since 3m | grep 'wled-printer-status 0.12.0 is serving'
time=2026-12-10T23:01:59.789Z level=INFO msg="wled-printer-status 0.12.0 is serving on stdio as pid 24" kind=sink resource=wled-printer-status instance=sink:wled-printer-status module_stderr=true
```

### The proofs, each with its answer

| read | answer |
|---|---|
| `GET …/status` | `lines` on both bindings, `reason` `progress-unknown`, `last_send.ok: true` on both, `Hermes MK4` `connected: true` |
| the line it renders | `BUSY · nozzle 240/240 °C · bed 24/0 °C · no filament loaded` — from `nozzle_now` 239.9, `nozzle_target` 240, `bed_now` 24.2, `bed_target` 0, no material |
| `GET /api/v1/readiness` | `ready: true`, `serving 7 declared 7`, `blocked: []` |
| the store | `c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979`, 2,259 B — unchanged from before the install |
| the module's errors | `docker logs prusa_connect --since 5m \| grep level=ERROR \| wc -l` → `0` |
| memory | `VmRSS` 16,236 kB and `VmHWM` 16,700 kB — 15.9 and 16.3 MiB against the 32 MiB cap |
| the served bundle | `GET …/ui/ui/index.js` → HTTP 200, 305,418 bytes, digest `ca7b5f4b…` |

### `GET /frames` now, and whether it matches

```console
$ curl -s …/frames
10.0.0.136  panel 256x64 source=pushed bytes=424
10.0.0.253  strip  48x1  source=pushed bytes=88
```

The panel's picture decodes to 16,384 pixels in **two colours**: the black background and the frame's own amber
`210,165,0`, in 154 pixels occupying **65 columns by 7 rows, centred** (x 95-159, y 27-33) — eleven glyph cells at
scale one, which is exactly the 65 columns `NO FILAMENT` is: 11 x 5 columns plus 10 of gap. **So the picture
carries text, and that text is `NO FILAMENT`** — the panel on the wall is saying it, from the `progress-unknown`
frame this release adds the case for, once a second over DDP. Only one line, and that is the rule: `LOAD IT TO
START` is drawn when a job is waiting by name, and this frame has no name. The panel's own segment on `10.0.0.253`
reports `[210,165,0]` for its 24 LEDs and the strip on `10.0.0.136` the same amber across all 256, so the picture
agrees with both lights. What the route no longer does is draw a second picture from the frame — the
reconstruction that produced 16,384 black pixels under a dialog and one flat colour under an amber panel — and
`source: pushed` is the statement that this is the array that was sent.

### The two minutes, and what the lights did

**The printer has been sitting in the same state all evening** — `BUSY`, no `/job/progress` path, no material,
nozzle at its 240 target — so the samples below are that one picture, once a second for two minutes, on both
bindings:

```console
$ python3 /tmp/sample2.py
16:02:36 10.0.0.136  ('BUSY','progress-unknown',-1,None,240.1,240,24.3,0,'BUSY · nozzle 240/240 °C · bed 24/0 °C · no filament loaded',(210,165,0))  light=(True,[[0,[210,165,0],256,True]])
16:02:36 10.0.0.253  (…same…)  light=(True,[[0,[255,255,255],4,True],…,[2,[210,165,0],24,True],…])
16:04:35 10.0.0.136  (…same…)  16:04:35 10.0.0.253  (…same…)
---- transitions ----
10.0.0.136 samples 108  distinct (state, reason, percent, material, line): 1
10.0.0.253 samples 108  distinct (state, reason, percent, material, line): 1
total readings 216
```

**216 readings, no transition** of state, reason, percentage, material or line on either binding: the nozzle
moved inside the half-degree the heating line holds (239.9 → 240.1) and the bed between 24.2 and 24.3, and
neither crossed a whole degree in the line. Both segments held the frame's amber in every reading. **Neither
light's configuration was written, and `POST /json/cfg` was not called.**

**So `NO FILAMENT` is on the panel right now**, not only in the tests: the machine has been publishing `BUSY` with
no progress path at all since before the install, which is the `progress-unknown` frame this release adds the case
for, and the panel's picture decodes to one line of that text. `LOAD IT TO START` is not on it because this frame
names no job — the rule the tests pin as `TestThePanelSaysOnlyTheFactWhenNoJobIsWaiting` — so the one line the
panel draws is the first of the pair.

**The way back is `/home/robchartier/wled-rollback/0.12.0-4e93d67/`, and it holds `0.11.0`.** It carries
`release/wled-release-e9eb2ba/` (the directory the running version executed from, ten files plus `checksums.txt`,
all ten OK), `installed/` with the module directory the host had, the schema-10 store as `store/config.json`
(`c80b4238…a8979`, 2,259 B) with its snapshots, `resources.json`, `wled-settings-e9eb2ba.json` (`67708f23…`,
157 B) and `ROLLBACK-0.11.0-e9eb2ba.md`. Its `SHA256SUMS` lists 24 entries and `sha256sum -c SHA256SUMS` answered
24 times OK. The way back is two halves — the store put back first, then the release re-staged with
`module add -approve -settings` and **one** restart.

## 23. `0.12.1`: a paused printer says so on the panel

**The release answers one sentence of the operator's: everything on the matrix was amber and nothing said
paused.** He had loaded filament — which `NO FILAMENT` reported correctly — and then paused the print. The
machine was `PAUSED`, the frame's reason was `paused-frozen`, and the wall was the same amber as an idle
printer's. The state table explains why: **every state's default word is empty**, and amber is shared by
`IDLE`, `BUSY`, `PAUSED` and `ATTENTION`. Measured while he was paused, the panel pushed three pictures on a
fifteen-second turn — 428, 283 and 279 non-black pixels, two inks, amber and a dim green — and no slide in
that cycle carried the state.

So this release adds a statement on the same path `NO FILAMENT` already uses, one rung higher:

| case, in this order | what the panel says |
|---|---|
| a dialog is open | the dialog's own words (unchanged) |
| the machine is `PAUSED` | `PAUSED 34%`, or `PAUSED` when there is no percentage it may present |
| the machine is `STOPPED` | `STOPPED`, the same way |
| a spool this build can name against a file that names another | `FLEX LOADED` / `FILE SAYS PETG` |
| no material reported at all, and a job on the bed | `NO FILAMENT` / `LOAD IT TO START` |
| otherwise, the nozzle below its target | `HEATING TO 240` / `FOR FLEX` |
| otherwise | today's picture, unchanged |

`PRINTING`, `IDLE`, `BUSY`, `READY` and `FINISHED` are given **no** word: on each of those the picture — a
green bar filling, or a wall of the colour he chose — says more than a word would. The state table's `word`
defaults are untouched, and the per-state word feature is untouched: this is not that setting, and if the right
answer had been a default word it would have been said rather than done.

**The statement holds; it is not a slide of the rotation.** He watched the panel for forty-five seconds and saw
the picture change every few seconds, so a word that appeared one turn in three would read as a fault. The
statement is drawn where the print's name is drawn and it replaces the rotation — one line, centred, held for as
long as the machine stays in that state, on the once-a-second repeat that keeps the controller in realtime.

**`STOPPED` could not fire before this release, and the machine is why.** It publishes a stop in `/job/state`
and leaves `/state` at `IDLE` — measured on his device after he stopped the print as `/state` `IDLE` with
`/job/state` `STOPPED`, job id 2134, running false — so a state read off `/state` alone could not tell a stopped
print from one that never started, and the state table's `STOPPED` row (`rgb(80,80,80)`) was dead code. The
module's state is now decided from both words, on narrow terms: a `STOPPED` job beside an `IDLE` or `READY`
machine reads `STOPPED`; a live machine is never overruled (`PRINTING`, `BUSY`, `PAUSED` and `ATTENTION` keep
their own word whatever the job record still says); an `ERROR` keeps its own; and an idle machine holding no job
is still idle. `standingState` in `internal/printer` is the one place that decides it, and `Snapshot.State` —
which the state table, `/status` and the panel's own word already read — is where it lands.

**The panel's word travels only while it may be trusted.** A paused machine whose readings have gone quiet says
nothing rather than repeating `PAUSED` from a reading minutes old — the rule the heaters, the material and the
percentage already keep. A terminal word survives silence, as its colour does: nothing a printer could say next
would change that it was stopped.

### The tests this release is judged by

```console
$ go test ./internal/render ./internal/printer ./ -run 'Paused|Stopped|Word|WordAndTheNumber|Silent|Dialog|Printing|NoWord|Idle|Live|Terminal' -v
--- PASS: TestAPausedMachineSaysPausedWithItsPercentage
--- PASS: TestAPausedMachineWithNoPercentageSaysOnlyTheWord
--- PASS: TestAStoppedMachineSaysStopped
--- PASS: TestPausedOutranksTheFilamentLines
--- PASS: TestADialogOutranksThePausedWord
--- PASS: TestNoWordForTheStatesThePictureAnswers
--- PASS: TestASilentPrinterDoesNotSayPaused
--- PASS: TestStoppedIsReadFromTheJobWhenTheMachineGoesIdle
--- PASS: TestTheWordAndTheNumberSplitWhenTheyDoNotFitTogether
--- PASS: TestAPausedPanelDrawsTheWordAndHoldsIt
--- PASS: TestAStoppedPanelDrawsItsWord
--- PASS: TestAPrintingPanelStillRotates
--- PASS: TestAPausedPanelIsComposedOnlyWhereTheWordIsDrawn
--- PASS: TestAStoppedJobIsTheMachinesState
--- PASS: TestAnIdleMachineWithNoJobIsStillIdle
--- PASS: TestALiveMachineIsNeverOverruledByItsJob
--- PASS: TestAMachineWithSomethingMoreSpecificToSayKeepsIt
```

Each of the six the brief named, and where it lives: **paused with a known percentage** is
`TestAPausedMachineSaysPausedWithItsPercentage`, decided through `Decide` from a paused snapshot at 34 % rather
than assembled by hand; **paused with none** is `TestAPausedMachineWithNoPercentageSaysOnlyTheWord`, on the
`progress-unknown` frame 0.11.0 deliberately left alone; **stopped** is `TestAStoppedMachineSaysStopped`, plus
`TestStoppedIsReadFromTheJobWhenTheMachineGoesIdle`, which is his own sequence — a paused print, then a stopped
one, with the machine's word back at `IDLE`; **a dialog still outranks it** is `TestADialogOutranksThePausedWord`
(the dialog frame offers no statement at all, and the same reading without the dialog says `PAUSED 34%`); **a
paused machine with no filament says `PAUSED`** is `TestPausedOutranksTheFilamentLines`, and the brief's own
reason is the one taken — the pause is the fact about the machine in front of him and the one he just caused,
and the filament line returns the moment he resumes; **the ordinary printing picture is unchanged** is
`TestAPrintingPanelStillRotates`, which finds a moment on the other half of the rotation by asking the rotation,
and `TestNoWordForTheStatesThePictureAnswers` for the five states that get no word.

`TestAPausedPanelDrawsTheWordAndHoldsIt` compares the composed picture pixel for pixel against `PAUSED 34%`
stamped by the test itself — not against the painter's own output — and then draws **every second of two whole
turns** and requires one identical picture. `TestASilentPrinterDoesNotSayPaused` is the trap the state word
opened: a reading 31 s old, an hour old and a printer the host holds no session for all carry no word.

### The gates, on the committed commit

```console
$ gofmt -l .                      # printed nothing
$ go build ./...                  BUILD_EXIT=0
$ go vet ./...                    VET_EXIT=0
$ go test ./... -count=1
ok  github.com/nothingmn/wled-printer-status                   6.718s
ok  github.com/nothingmn/wled-printer-status/internal/ddp      0.006s
ok  github.com/nothingmn/wled-printer-status/internal/matrix   0.005s
ok  github.com/nothingmn/wled-printer-status/internal/printer  0.005s
ok  github.com/nothingmn/wled-printer-status/internal/render   0.006s
ok  github.com/nothingmn/wled-printer-status/internal/text     0.003s
ok  github.com/nothingmn/wled-printer-status/internal/wled     0.252s
$ TEST_EXIT=0
$ CGO_ENABLED=1 go test -race ./...
ok  … all seven packages, 1.0 to 9.1 s each    RACE_EXIT=0
```

Go in `golang:1.26.11` as uid `1000`, the tree and the SDK checkout mounted, `.core` recreated as the relative
symlink `../prusa-connect`. **The UI was not touched and was not built**: `git diff --stat ff82fc8 HEAD -- ui/`
is empty, so the release carries the running release's own bundle, copied out of the container and proved by
digest — `ca7b5f4b…` for `ui/index.js` and `19924148…` for `ui/locales/en.json`, the same two 0.12.0 shipped.

**`module.yaml` differs from HEAD in its version line alone:**

```console
$ git diff ff82fc8 HEAD -- module.yaml | grep '^[+-][^+-]'
-version: 0.12.0
+version: 0.12.1
$ git diff --stat ff82fc8 HEAD
 CHANGELOG.md                     |  35 ++++++
 drive.go                         |  40 +++++--
 internal/printer/printer.go      |  39 ++++++
 internal/render/render.go        |  24 +++-
 internal/render/waiting.go       | 109 +++++++++++++++---
 layout.go                        |  29 +++--
 main.go                          |   2 +-
 module.yaml                      |   2 +-
 11 files changed, …
```

**The release is ten files and `checksums.txt`, every one of them out of commit `42394bd`:**

| file | sha256 |
|---|---|
| `CHANGELOG.md` | `72359adf5f0b47dd00635537ba7eed55fed5a7c8ae1fca92ad71a460312f7f10` |
| `LICENSE` | `5922decdb71cc6bd930fe689cb1e2d55fd8b7d9ceb198245ce67d9eec4474c8e` |
| `module.yaml` | `f2dbde817fcd3381de5cb9b7c0ca431e1085e9f826a639331c36b45fdce9f7db` |
| `README.md` | `e669cbef05385ba735641bf70c3ee1b03af2d5adf8b12d899fa9aebf218a28cf` |
| `ui/index.js` | `ca7b5f4b01b15ef862d154e0bf46d7615be85b69fcc90866c659610247ac4dee` |
| `ui/locales/en.json` | `19924148a6f00bd6ecf5689ae62eccaf788e09858c93150816bc5d2fdf9c8e96` |
| `wled-printer-status_darwin_arm64` | `f2220b28fd9f17bd1817a5b9b6b6fe72dc7d7d882eb5ade585b60feaad4ffc3f` |
| `wled-printer-status_linux_amd64` | `3df7e457a040e38e2325f53764a83fcebf5b2004bccf26e93602eda0c1116410` |
| `wled-printer-status_linux_arm64` | `be1648abcf61b097dd668ed673934625b188328906a547c74859267304cad3db` |
| `wled-printer-status_windows_amd64.exe` | `91faeebf88788988a3ad48d4eadf9281dd365ed2f336564a6c3e36418926e749` |

The config volume is root-owned on the host, so the staged copy is chowned from a throwaway `alpine` container
over the volume with `--security-opt label=disable` — `docker cp` lands the files as uid 1000 and the module's
own container drops `CAP_CHOWN`, so the `chown` from inside it is refused. Verified as the identity the host
installs it as:

```console
$ docker exec -u 10001 prusa_connect sh -c 'cd /config/config.d/wled-release-42394bd && id -u && sha256sum -c checksums.txt; echo EXIT=$?'
10001
CHANGELOG.md: OK
LICENSE: OK
module.yaml: OK
README.md: OK
ui/index.js: OK
ui/locales/en.json: OK
wled-printer-status_darwin_arm64: OK
wled-printer-status_linux_amd64: OK
wled-printer-status_linux_arm64: OK
wled-printer-status_windows_amd64.exe: OK
EXIT=0
```

**Installed with `-settings`, one restart.** The settings document is
`/config/config.d/wled-settings-4e93d67.json`, 157 B, `67708f23…` — a copy of the document every release since
`0.10.1` was approved with, because the five options did not change.

```console
$ docker exec prusa_connect /prusa_connect module add \
    github.com/nothingmn/wled-printer-status@0.12.1 \
    -from /config/config.d/wled-release-42394bd \
    -approve -settings /config/config.d/wled-settings-4e93d67.json
installed com.github.aux.nothingmn.wled-printer-status/wled-printer-status as sink:wled-printer-status
  files       config/config.d/modules/wled-printer-status
  namespace   com.github.aux.nothingmn.wled-printer-status
  checksums   10 files verified against checksums.txt
  setting     light1_address … light5_address   (the five settings, unchanged from 0.12.0)
  granted     org:local#viewer@sink:wled-printer-status for observe
  memory      32 MiB, set by the author (memory_mib)
  enabled     yes
MODULE_ADD_EXIT=0

$ docker restart prusa_connect           # exactly one
StartedAt=2026-12-10T23:17:08.1775069Z RestartCount=0 Health=healthy
time=2026-12-10T23:17:09.626Z level=INFO msg="wled-printer-status 0.12.1 is serving on stdio as pid 32"
```

### The proofs, each with its answer

| read | answer |
|---|---|
| `GET …/status` → `build` | `version 0.12.1`, `contract 1`, `store_schema 10` |
| `GET /api/v1/readiness` | `ready: true`, `serving 7 declared 7`, `blocked: []` |
| the store | `c80b42384b37a230ff56a2e06971cf623e25af2f9c21ea9c8a465356872a8979`, 2,259 B — unchanged from before the install |
| the module's errors | `docker logs prusa_connect --since 8m \| grep -c 'level=ERROR'` → `0` |
| memory | `VmRSS` 17,884 kB and `VmHWM` 17,884 kB — 17.5 MiB against the 32 MiB cap |
| both lights | `last_send.ok: true` on both bindings, the frame composed once a second |

### The panel, decoded — and what it does not show

The machine was **no longer paused, and no longer holding a stopped job, by the time the install landed.** His
sequence ran ahead of the release: he paused it, then stopped it, and the job record then went with it — `/status`
reports `state: IDLE`, `name: ""`, `percent: -1`, `reason: not-a-live-job`, and the live line reads `IDLE ·
nozzle 62/0 °C · bed 45/0 °C` while the bed and the nozzle cool. So the picture on the panel right now is the
resting one, and that is the correct picture: there is no pause to report and no stop to report.

`GET …/frames` draws the panel from the frame and returns it as a PNG. Decoded with `zlib`, 8-bit truecolour,
256 x 64: **16,383 pixels black `0,0,0` and 1 pixel amber `210,165,0` — no ink anywhere, no text.** One amber
pixel is the reconstruction's whole of a frame whose colour fills a panel nothing is composed onto, and it is the
proof that the module is *not* composing: an idle machine keeps the controller's own segments.

```console
$ python3 /tmp/verify.py
FRAME 10.0.0.136 panel 256 x 64 bytes 262   reason not-a-live-job
  colours [((0, 0, 0), 16383), ((210, 165, 0), 1)]
FRAME 10.0.0.253 strip  48 x 1  bytes 88    reason not-a-live-job
```

**So `PAUSED` is not on the wall, and this section does not claim it is.** What is proved is the picture the
module draws for that frame, pixel for pixel, at every moment of two rotation turns
(`TestAPausedPanelDrawsTheWordAndHoldsIt`), and the whole path from his measured snapshot to `PAUSED 34%`
through `Decide` (`TestAPausedMachineSaysPausedWithItsPercentage`). The live observation is **unproven on
hardware for 0.12.1**, because the machine left the state before the release arrived. The next time he pauses a
print, the panel should say `PAUSED` within a second and stay saying it; if it does not, the frame's `reason` and
`state` on `GET /status` are where to look first.

### The minute, and what the lights did

```console
$ python3 /tmp/sample.py
samples 120 distinct 20
```

**120 readings across both bindings in sixty seconds, no transition of state, reason, percentage or colour**: the
machine stayed `IDLE` in the amber `210,165,0` throughout and the only thing that moved was the cooling nozzle in
the live line, 68 → 61 °C, crossing degrees the way the line is meant to. Neither light's configuration was
written, and `POST /json/cfg` was not called.

**The way back is `/home/robchartier/wled-rollback/0.12.1-42394bd/`, and it holds `0.12.0`.** It carries
`release/wled-release-4e93d67/` (the directory the running version executed from, ten files plus `checksums.txt`,
all ten OK), `installed/` with the module directory the host had, the schema-10 store as `store/config.json`
(`c80b4238…a8979`, 2,259 B) with its snapshots, `resources.json`, `wled-settings-4e93d67.json` (`67708f23…`,
157 B) and `ROLLBACK-0.12.0-4e93d67.md`. Its `SHA256SUMS` lists 24 entries and `sha256sum -c SHA256SUMS`
answered 24 times OK. The way back is two halves — the store put back first, then the release re-staged with
`module add -approve -settings` and **one** restart.

## 24. What the operator saw on the wall

**On 2026-12-10, after the 0.12.1 install, the operator said of the panel, in his own words: "stop, pause,
wrong filament all confirmed working".** He was reading the wall, not this document and not the module's pages,
and a report by eye is what it is; it is also the first reading on hardware of the three statements §23 could
only prove in tests.

**The paused word held.** §23 left that one unproven on hardware because the machine had left `PAUSED` before
the release arrived. What he saw is the word standing where the print's name is drawn, not appearing once in a
rotation — the thing `TestAPausedPanelDrawsTheWordAndHoldsIt` asserted pixel for pixel across two whole turns.

**The stopped word appeared, and that one needed the job record.** The machine publishes a stop in `/job/state`
and leaves `/state` at `IDLE`, so a panel reading the machine's state alone could not have said `STOPPED`. That
he saw it is the new reading in `standingState` doing its work on the wall, not only in a test frame.

**The material line fired against a real file and a real spool** — a PETG file with FLEX loaded — where §23 had
only the decision and the drawing under test: `FLEX LOADED` / `FILE SAYS PETG`.

**One thing he asked about could not be shown from the wall, and it is the stopped word's window.** The machine
dropped its stopped job record within a couple of minutes, so `STOPPED` sat on the panel only briefly. That
follows from where the word comes from: it is decided from the job record, and once the record is gone the
machine is idle and the word goes with it. Anyone who wants to watch it has a short window after a stop, and
`GET /status` is where to see whether the record is still there.

## 25. The ten-second bound, measured

**The bound has a number now: two seconds into a dialog and one second out of one, on the operator's own
lights.** §19 recorded both directions as unmeasured — truly, because the printer held its dialog through that
whole window — and the measurement that answers it was taken afterwards and never written down, so a reader
met a claim the file denied. It was taken on the day §24 records, and it is the same window §20 already
prints a clear from.

**What was sampled, and how often.** One reading a second of every surface, run by hand from the operator's
seat — his own loop against the same pages a person would open, not a number the module reports about itself.
Each tick read the printer's `/state` and its `/dialog/code`, the module's frame colour and the reason it gives
for it, the panel's own segment in `/json/state`, `/json/info`'s `live`, and the strip's segment in its own
`/json/state`. At one reading a second every figure below is whole seconds and no finer, and a change is caught
on the tick after it happened, not at the moment it happened.

**Four figures, with their times.**

| what happened | the machine did it | the lights said so | how long |
|---|---|---|---|
| a dialog was raised | `15:14:44` | `15:14:46`, both lights the error colour | **2 s** |
| the dialog cleared | `15:15:04` | `15:15:05`, both lights correct | **1 s** |
| a dialog was raised, before the fixes | `14:34:48` | `14:35:03`, the module red | **15 s** |

**The clear in the second row is the one §20 prints, and its transcript says more than the row does.** §20
has the lights correct at `15:15:05`, red again at `15:15:07` and settled at `15:15:10`; the one second is how
long the light took to be right, not how long it stayed right, and that relapse is the defect `0.10.3` fixed.
The direction into a dialog has no such caveat in the window that was sampled.

**The fifteen is the defect §19 was written about, to the second.** It is the period of the old fifteen-second
device read, caught with the event at the start of one; the telemetry-stream read that release added is what
turned the same event into two. A reader who wants both directions in one line has them: **two seconds in, one
second out**, against **fifteen seconds in** before the stream.

**The surfaces agreed at the change, not only at rest.** With the dialog open, the panel's own segment, the
strip's segment and the frame colour the module reported all read `200,0,0`; the strip's `/json/state` segment
2 moved from `[[210,165,0]]` to `[[200,0,0]]` and back when the dialog cleared. That is worth recording because
those are three different owners — the module decides the colour, the panel's segment is rewritten when the
colour moves, the strip is a device that was sent one — and a bound only one of them met would look the same
from a single sample.

**This supersedes §19, which was honest when it was written.** Nothing here contradicts that section's finding:
the printer did hold its dialog through the window it sampled, and a bound cannot be measured in a direction
the machine never travels. What changed is the evidence, not the record — so the correction is a section of
its own that names the one it corrects, which is the only way this file is allowed to change its mind.

**The paused and stopped statements got their own confirmation the same day, and it was the operator's eye**
(§24): he read `stop`, `pause` and the wrong filament off the wall after the `0.12.1` install. What is still
unmeasured is narrower than a bound and is not about time at all: **why a light shows what it shows once a
person is looking at a panel rather than at a sample.** A sample says the strip's segment holds `200,0,0`; it
cannot say that a person standing there reads a word rather than a colour, or that the word held across the
turn it was drawn on. That is the operator's report and the tests' pixel counts, and this measurement does not
stand in for either.

## Two facts a reader has to know

- **Installing restarts the core.** `module add` writes the record; a core that is already answering read
  its record at start and will not read it again. The install is not finished until the restart, and the
  readiness route is what says it came back.
- **Finding a light is a typed address, not a browse.** This module does not browse for lights, and the
  network a container sits on does not carry mDNS by default; a host can be told to carry it, and
  [`docs/mdns-in-docker.md`](mdns-in-docker.md) is that setting with the check and the undo. Until the
  module browses, `POST /lights` with an address is how a light is added.
- **Three failures in an hour switch the module off, and it stays off until a person switches it on.** The
  count covers a crash, a failed start and going over the memory budget — not a light that cannot be
  reached, which this module logs and survives. `core.modules_switch_off` sets other numbers for every
  module: `failures` 0–100 and `window` 1m–24h, and `failures: 0` never switches a module off. `service.
  switch_off` on the instance sets them for this module alone. A module that is off is not restarting
  itself: it waits for a person.
