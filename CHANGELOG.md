# Changelog

What an operator sees change when they upgrade this module, newest release
first. `version:` in `module.yaml` is the newest heading below.

Write the entry in the same change as the code. One bullet per behaviour a
person outside this repository can observe: a route, a setting, a screen, a
refusal. Name the route and the setting key, never a function or a file.

A change that has landed but has not been released sits under `Unreleased` at
the top, and `version:` in `module.yaml` is the newest released heading below it.

## 0.12.1 — 2026-12-10

**A paused printer says so on the panel.** No option is added, no route, no port and no egress entry:
`module.yaml` differs from 0.12.0 in its `version:` line alone, the store schema is unchanged, and the
browser bundle is the one 0.12.0 ships. What changes is what a panel draws with the facts it already had.

- **`PAUSED` and `STOPPED` are drawn on a matrix, held still.** The four states that share the amber —
  idle, busy, paused and attention — could not be told apart by colour, and the state table's own word for
  each of them is empty, so a paused machine looked exactly like an idle one. A paused printer now says
  `PAUSED` with its percentage on one line (`PAUSED 34%`), or `PAUSED` alone when the module has no
  percentage it may present; a stopped one says `STOPPED` the same way. The words stand where the print's
  name stands, so a layout with the name line switched off keeps the picture it has always drawn.
- **The rotation stops for those two words.** The statement is not one turn of the percentage-and-name
  rotation: it holds for as long as the machine stays paused or stopped, because a word that appeared one
  turn in three would read as a fault. Everything else about the panel is untouched — a printing panel
  still rotates its percentage and its job name, and the bar, the optional lines and the dialog behave
  exactly as they did.
- **No word for the states whose picture is the better answer.** `PRINTING`, `IDLE`, `BUSY`, `READY` and
  `FINISHED` are given no statement at all: a green bar filling, or a wall of the colour the operator
  chose, says more than the word would.
- **A paused machine with no spool says `PAUSED`, not `NO FILAMENT`.** The pause is the fact about the
  machine in front of him and the one he just caused; the filament line is still there the moment he
  resumes. A dialog still outranks both.
- **`STOPPED` is read from the job the machine is holding.** The machine publishes a stop in its job record
  and leaves its own state at `IDLE`, so a stopped print used to be indistinguishable from one that had never
  started — and the state table's own `STOPPED` row was never reached. The module's state is now decided from
  both words: an `IDLE` or `READY` machine whose job says `STOPPED` reads `STOPPED`, with its grey and its
  word. A live machine is never overruled — a `PRINTING`, `BUSY`, `PAUSED` or `ATTENTION` machine keeps its
  own word whatever its job record still says — an `ERROR` keeps its own too, and an idle machine holding no
  job is still idle.
- **The panel's word is carried only while it may be trusted.** A paused machine whose readings have gone
  quiet says nothing rather than repeating `PAUSED` from a reading minutes old, which is the same rule the
  heaters, the material and the percentage keep. A stopped word is the exception, as it is for the colour:
  silence cannot un-stop a job.

## 0.12.0 — 2026-12-10

**As much as the module truthfully knows, while it knows it.** No option is added, no route, no port and
no egress entry: `module.yaml`'s `sends`, options, ports and egress entries are byte for byte what 0.11.0
shipped, and the store schema is unchanged. What changes in the manifest is its `version:` — so **re-add
the module after upgrading**, as after every release whose manifest moves.

- **The Overview carries one live line per light.** Under the printer's name it now reads the machine's
  state followed by each fact the module truthfully knows, in a fixed order:
  `BUSY · nozzle 240/240 °C · bed 23/0 °C · no filament loaded`. A temperature is `current/target` in whole
  degrees; a value the printer has not reported drops its clause rather than printing a dash or a zero. It
  is built once, by the module, and arrives with the row's other facts — the screen does not fetch anything
  more for it — and the Diagnostics screen prints the same line (`frame.line` on `GET /status` and
  `GET /frames`).
- **The panel says `NO FILAMENT` when a busy machine has no spool.** A printer that has taken a job and
  reports no material in head 0 says `NO FILAMENT`, and `LOAD IT TO START` under it when a job is waiting.
  This is the state the operator hit: `BUSY`, no `/job/progress` path at all — the `progress-unknown` frame
  0.11.0 deliberately left alone — no material, nozzle at its target. The precedence is unchanged: a dialog
  wins, then a material mismatch, then this, then heating, then the ordinary picture.
- **Nothing is said about filament on a machine that cannot know it.** A printer reports a spool only while
  a job runs, so an idle, finished or unreachable machine reports none whatever is in the head. Both the
  line and the panel stay silent about filament there.
- **`GET /frames` reports the picture that was actually pushed.** The route serves the pixels this module
  handed the light, so a thumbnail can no longer disagree with the panel during a dialog, a word or a moment
  — the two times it did are the reason for the change (16,384 black pixels while a dialog was up, and one
  flat colour while the panel was lit amber). Each picture says where it came from: `pushed` for the array
  that was sent, `frame` for a reconstruction — which is now labelled as an approximation and carries the
  sentence saying so, instead of passing itself off as what is on the wall.

## 0.11.0 — 2026-12-10

**The panel says what the printer is waiting for while it waits.** No option is added, no route, no port
and no egress entry: `module.yaml`'s `sends`, options, ports and egress entries are byte for byte what
0.10.3 shipped, and the store schema is unchanged. What changes in the manifest is its `version:` — so
**re-add the module after upgrading**, as after every release whose manifest moves.

- **A filament change now has words on the panel.** While the printer has taken a job and has not begun
  printing it — `BUSY`, or the frame's own `starting` reason at 0 % — the panel says what it is waiting on
  in place of the print's name. If the material loaded in head 0 and the material in the file's name
  disagree it says `FLEX LOADED` and `FILE SAYS PETG`; otherwise, while the nozzle is below its target, it
  says `HEATING TO 240` and `FOR FLEX`; otherwise the picture is exactly the one it has always drawn.
  Two lines at most, 42 characters a line, shortened rather than clipped. The file's material is read from
  the slicer's own file name — the part immediately after the layer height, and only when it is a material
  this build knows, with a `-CF` suffix kept as part of the name and ignored when the two sides are
  compared — and a name it cannot read claims nothing at all. A dialog still outranks all of it.

## 0.10.3 — 2026-12-10

**A dialog no longer comes back after it clears.** No option is added, no route, no port and no egress
entry: `module.yaml`'s `sends`, options, ports and egress entries are byte for byte what 0.10.2 shipped.
What changes in the manifest is its `version:` — so **re-add the module after upgrading**, as after every
release whose manifest moves.

- **A dialog the machine has answered stays answered.** 0.10.2 made the light follow the dialog within a
  second, and it followed the machine one moment too far: the module keeps every path the machine ever
  published, so the paths a dialog was raised with were still there after it closed, and the next thing to
  arrive — a window delivered late, or the fifteen-second read whose cache had not caught up — put them
  back. On the operator's own lights on 2026-12-10, measured once a second: the dialog cleared at
  `15:15:04`, the light was amber at `15:15:05`, and it was the error red again at
  `15:15:07` with no dialog on the machine, until it settled at `15:15:10`. A clear twenty minutes earlier relapsed for ten seconds the same
  way. The clear is now dated, and an observation that is not *newer* than the clear cannot raise the
  dialog again — a replayed window and a read that has not caught up are both older than the instant the
  machine said it was done, however late they arrive here. A genuinely new dialog is a later observation
  and raises the light immediately, as before. Nothing an operator configures changes: same store, same
  schema, same routes.

## 0.10.2 — 2026-12-10

**A picture that ends leaves both lights on the new colour within about a second, and a dialog reaches them
within about a second of the machine raising it.** No option is added, no route, no port and no egress
entry: `module.yaml`'s `sends`, options, ports and egress entries are byte for byte what 0.10.1 shipped.
What changes in the manifest is its `version:` — so **re-add the module after upgrading**, as after every
release whose manifest moves.

- **The panel's stale picture is ended instead of waited out.** While a picture holds a panel the module
  pushes it as pixels, and it used to stop pushing and wait 2,500 ms for the controller to leave live mode.
  Both of this operator's controllers hold for **25 seconds** — `if.live.timeout: 25` in `/json/cfg`, on
  `10.0.0.136` and on `10.0.0.253` — so a panel stayed on the last pushed picture for twenty-five seconds
  while the strip beside it had already changed. The hand-back now asks the controller to leave realtime
  (one `{"live": false}` body) and writes the steady frame in the same pass, then reads `/json/info` to
  prove it. A controller that refuses or ignores the ask is waited out for **its own** hold, read from it,
  and the log says which path was taken. With the cause gone the panel is on the new colour about a second
  later, not twenty-five.
- **A dialog outranks a job that has not started, and it is known within a second.** The error colour and
  the dialog's reason already won over the job once the module knew about the dialog; the module learned it
  from the fifteen-second device read. On the operator's own panel, in a one-second capture on 2026-12-10,
  a `13805` dialog was open at 14:34:48 and the light was still `starting` in amber at 14:34:49, going red
  only at 14:35:03. The dialog now comes from the machine's own state tree as the telemetry stream moves it
  — a window a second — so the red is on both lights within about a second of the code appearing.
- **A dialog that has been answered stops holding the light within about a second.** The same capture had
  the dialog cleared at 14:35:26 and the light still red at 14:35:33, back to the job's amber at 14:35:34.
  The accumulated state tree now drops the dialog's paths when a device read carries none, and a window
  that publishes them as null clears them, so the light follows the machine rather than the host's reading
  of it.
- **A panel's own segment takes the frame's colour when the frame changes.** A composed picture wrote its
  establishing body once, when it took the panel, so a dialog opening on a running print left the panel's
  `/json/state` segment in the amber of the frame before it — measured at `210,165,0` on `10.0.0.136`
  through a whole dialog while the strip was `200,0,0` — and the colour the panel rests in when the stream
  ends was the stale one. The body is now rewritten when the frame's colour moves, and only then.

## 0.10.1 — 2026-12-10

**One frame reaches every light in one colour, and a dialog's code now says what is wrong instead of
`PRINTER NEEDS YOU`.** No option is added, no route, no port and no egress entry: `module.yaml`'s `sends`,
options, ports and egress entries are byte for byte what 0.10.0 shipped. What changes in the manifest is its
`version:` — so **re-add the module after upgrading**, as after every release whose manifest moves.

- **A panel is left in the colour the module reports for it.** A panel that draws a picture had its own
  segment left in the dark background, so one frame was two colours on two devices: a strip written the
  dialog's error red, and a panel whose controller answered `[0,0,0]` for the same frame while `/status`
  said red. The segment is now the frame's own colour — the dialog's red, a printing green, the amber of
  ATTENTION — and the picture over it is unchanged. What it costs: a panel whose stream is lost now rests in
  the state's colour instead of a dark panel, which is what a strip has always done.
- **The wrong-filament dialog is answered in words.** `13805` — the G-code asks for one material and the
  tool has another loaded — was deliberately unmapped, on a reading of the code that belonged to a different
  printer. It is the dialog an MK4 raises most often, and a panel now says what it is: the fault on one line
  and what to do about it on the next.
- **Two more codes that were dismissed are mapped.** `813`, a failed tool change, and `119`, something
  blocking the extruder: each says its own thing rather than borrowing the sentence of the fault that nearly
  resembles it.
- **A code with no row now says its family.** When the exact fault has no sentence, the family its digits
  name does: `1xx` mechanical, `2xx` temperature, `3xx` electrical, `4xx` connectivity, `5xx` system, `8xx`
  filament — `FILAMENT PROBLEM. CHECK WHAT IS LOADED AND THE SENSOR`, for instance. An exact row always wins
  over its family, so `816` stays the print fan. A code in a family this build does not know still says
  `PRINTER NEEDS YOU` and its number, which is the honest answer rather than a guess.

## 0.10.0 — 2026-12-10

**A dialog on the printer's own screen now reaches the light: it is red while it is open, and on a panel it
says what is wrong in two lines.** No option is added, no route, no port and no egress entry: the five light
slots and the five egress entries are the same five. What changes in `module.yaml` is its `version:` and the
`sends:` sentence on each slot, which now names the dialog as part of the picture — so **re-add the module
after upgrading**, as after every release whose manifest moves.

- **A printer waiting on a person colours the light the error red.** While a dialog is open — a steel sheet
  that is not on the bed, filament that has run out, a crash the machine stopped for — a strip and a panel
  are the error red, and nothing is filled, whatever the state says. It holds for as long as the dialog is
  open and it is not a transition: the machine is asking a question, and the light keeps saying so. When the
  dialog is answered the ordinary picture is back on the next frame the module draws.
- **That red is the error state's own colour, and it is red for every dialog there is.** It is the ERROR row
  of the state table, so recolouring ERROR on the Colours screen recolours the dialog too, and it is not the
  amber of ATTENTION — the state a printer is usually in while it waits. A filament-change prompt goes red
  exactly as a crash does: a picture on a light cannot tell a question from a fault, and this module would
  rather colour a harmless prompt red than leave a real fault looking like patience.
- **The code is read from the device record and, when that is empty, from the printer's state tree.** The
  typed dialog is the first source; `/dialog/code`, `/dialog/title` and `/dialog/text` are the second,
  because a device listing has been seen answering "no dialog" while the same reading's state tree held the
  code under a machine that was plainly waiting.
- **A panel says what the fault is, in two lines.** The dialog's code becomes a short sentence in this
  module's own words — the steel sheet, filament missing or the wrong type or run out, a crash, filament
  stuck, a stopped print or hotend fan, a heater that is not heating, and the MMU where the number says
  something certain — wrapped to two lines at the font's own size. A machine that sends its own title and
  text instead of, or as well as, a number has those shown in preference: they are its words about its own
  fault.
- **A code this build has no words for shows the number and nothing else.** The panel says
  `PRINTER NEEDS YOU` and `CODE 13805`: the light is still red, and the panel does not guess at what the
  number means. A sentence nobody measured is a worse answer than the number a person can look up.
- **The wording is this module's own, and always will be.** The published table of Prusa error codes is
  GPL-3.0 and this module is MIT, so no sentence from it is copied into this repository, not even close
  enough to be recognised as a copy. The numbers are facts; the words were written for this module. A test
  walks the table against a copy of the published one when `PRUSA_ERROR_CODES_TABLE` points at it, and
  fails on any sentence the two share.
- **A dialog outranks everything else the light could be showing.** Not a moment fired by a transition and
  not the word a state carries: while a dialog is open the light says the printer needs a person, because
  that is the one thing on it somebody has to act on. The buttons are not drawn anywhere — a panel is a
  light, it cannot answer a question, and a button on a wall that cannot be pressed is a lie.

## 0.9.4 — 2026-11-28

**The three preview routes are scoped to the caller's own printers, and the tests that kept CI red since
0.9.1 no longer need a privileged port.** This is a fix under the same declaration: the five light slots, the
five egress entries and the two ports are unchanged, and no route is added, removed or renamed. What changes
in `module.yaml` is its `version:` — so **re-add the module after upgrading**, as after every release whose
manifest moves, because an instance updated in place keeps the manifest it was installed with.

- **The previews act only on the lights showing a printer you may see.** `POST /preview-finished`,
  `POST /preview-frame` and `POST /preview-pattern` took no principal at all, so any caller could put a
  picture on another person's panel for as long as the hold runs — up to five minutes — and read back the
  controller it went to. All three now ask the host who is calling before a light is chosen, refuse a light
  that is somebody else's exactly as a light this module does not drive (`404 CONTROLLER_NOT_FOUND`, listing
  only the lights you may see), and answer a preview with no light named for your own printers and no
  others. A caller who may see none of them is told there is nothing to preview rather than handed somebody
  else's; nothing is written to the light and no controller is contacted for a light that was not chosen.
- **A redirect refusal no longer repeats the address the controller chose.** The refusal still says the
  light answered a redirect and that nothing was sent there, and it names only the address you declared.
  The address in the answer is a string the device wrote, and this sentence is drawn on a person's screen.
- **Ignoring a light that shows only other people's printers answers as a light this module does not know.**
  `POST` and `DELETE /lights/{name}/ignore` resolved the light from this module's own store, so such a light
  answered `409 LIGHT_REFUSED` — "it is shown by a binding" — where a name nobody knows answers
  `404 LIGHT_NOT_FOUND`. One guess at a time, that was a list of who else is on this module. The two answers
  are one answer now, and nothing is written.
- **Two refusals no longer read "It drives ." with nothing after it.** `GET /controllers/{name}` and the
  moment routes answered a name the caller may see no light of with a list that was empty; they now say
  there is nothing of that name for them to see, in the form the devices routes already used.
- **The test fixtures no longer bind port 80.** Not a change an operator sees, and it is the reason every
  release since 0.9.1 was built with a red suite: a GitHub runner refuses that bind, so `go test` failed and
  the bundle, release directory, signing key and dry-run publish after it were skipped. The fixtures keep the
  address honest — a light is `http://127.0.0.1`, which is a light on port 80 — and listen on a port the
  runner grants, reached through the client seam the module already has. The suite now runs under a
  runner's own rule, and that run is a gate.
- **Pause everything is not narrowed to one person, on purpose.** It is the operator's own button on this
  module's own screens; it pauses every light this module already drives, and it touches nothing else on a
  controller. A light the module does not drive was never in that set.

## 0.9.3 — 2026-11-28

**Every route that acts on a light now acts only on the lights showing a printer you may see, and a
controller that answers with a redirect is refused rather than followed.** This is a fix under the same
declaration: the five light slots, the five egress entries and the two ports are unchanged, and no route is
added, removed or renamed. Two things in `module.yaml` do change — its `version:` and the `sends:` sentence
of all five egress entries — so **re-add the module after upgrading**: an instance updated in place keeps
the egress text it was installed with, and the approval prompt would otherwise still describe what 0.9.2
sent.

- **`POST /refresh` sweeps and answers only the bindings whose printer you may see.** A light showing
  somebody else's printer is not swept and is not a row in the answer — not a row with its printer left
  blank — and `count`, `refreshed`, `skipped` and `failed` are counted off what is left. A person who may
  see none of them is answered the same "there is nothing to refresh" sentence a fresh install gets.
- **`POST /devices/{name}/restore` refuses a light that shows only other people's printers**, with
  `CONTROLLER_NOT_FOUND` — the same answer a light this module does not drive gets — and refuses before
  the snapshot is read, the light is contacted or anything is written. `POST /devices/{name}/snapshot`,
  `POST /devices/{name}/identify` and the three `/devices/{name}/…` reads refuse the same light the same
  way. A light with no printer on it at all is unchanged: it is still yours to snapshot, restore and flash.
- **`GET /lights` answers the caller's own lights.** A light that shows only other people's printers is not
  one of the cards, its slot is drawn empty, and `count` is the number of cards. `GET /controllers`,
  `GET /controllers/{name}` and the devices routes agree with it: one light, one answer about whether it is
  yours to see, whichever route asks.
- **`POST /lights/{name}/ignore` no longer names a binding you may not see.** The refusal still says the
  light is in use and still names the bindings that are yours; a light whose only bindings are somebody
  else's is refused without a list.
- **`DELETE /bindings/{id}`'s `driving` is about your own bindings.** It is `false` when the bindings that
  are left are not ones you may see, so the bit can no longer say a light is being driven on your behalf
  when the one driving it belongs to somebody else.
- **A controller that answers a redirect is refused, not followed.** A `302`, `301` or `307` from a light
  used to send this module to whatever address the answer named — a host that appears in no egress entry
  the operator approved. It is now refused in words that name both addresses and say why nothing was sent,
  and the light is reported as not answering that request.
- **The egress `sends` names the elapsed time and the state word and colour.** All five entries now say
  what a panel carries in full: the printer's name, the job's name, the percentage, the time left, the
  finish time, how long it has been printing, temperatures, material and layer, and the printer's state as
  a word and a colour, sent as pixels.

## 0.9.2 — 2026-11-28

**The writes now resolve the printer as the caller, and the two answers that listed bindings no longer name
one they cannot see.** This is a fix, under the same declaration: the five light slots, the five egress
entries and the two ports are unchanged, and what changes in `module.yaml` is the sentence saying what
crosses. 0.9.1 stopped the reads from answering another person's printer; these are the routes that still
did, one by reading it back and one by letting a caller configure a printer they could not see.

- **`GET /pause` answers the caller's own printers.** `bindings` is narrowed to the bindings whose printer
  this person may see, and `pauses` keeps the global pause — that one is about this module and every light on
  it — while a binding's own pause on a printer they may not see is not in the answer at all.
- **`DELETE /bindings/{id}` answers only the bindings the caller may see.** `remaining` is the set that is
  left, narrowed the same way, with a `count` beside it, and its rows now carry the printer's name.
- **`POST /bindings` resolves the printer as the caller.** A printer outside the caller's list is refused
  with a sentence naming the list to read, and nothing is written: binding a printer is not a way to find out
  that it exists, nor a way to watch one that was never shared.
- **A change to a binding, a layout, a pause or a moment of a printer the caller may not see is refused.** A
  `PUT` or `DELETE` on a binding or its layout or its pause, and on a moment of a light that serves only other
  people's printers, answers `BINDING_NOT_FOUND` or `CONTROLLER_NOT_FOUND` — the same answer a name this
  module does not drive gets — and leaves the store and the light exactly as they were.
- **`module.yaml`'s `sends` says what a panel picture carries.** Every one of the five entries now reads the
  same: the printer's name, the job's name, the percentage, the time left, the finish time, temperatures,
  material and layer, drawn here and sent as pixels, with the state write on port 80 and the pixels over DDP
  on 4048.
- **Re-add the module after upgrading, even though nothing else about it changed.** The `sends:` sentence is
  part of the declaration the operator approves, and the core does not keep a release's egress in the
  instance record: a module updated in place goes on describing the text it was installed with. Re-adding it
  is what makes the approval prompt and the running declaration agree.

## 0.9.1 — 2026-11-27

**Every read route now asks the server which printers the person making the request may see, and answers
only those.** This is a fix, under the same manifest and the same declared egress: a viewer could open the
extension and read every printer on the server — its state, its job, its progress — because the routes read
the fleet as the module itself. The driver is untouched, and a person who may see no printer is answered an
empty list rather than an error.

- **`GET /printers` asks for the caller.** The printer list is the server's answer to "which printers may
  this person see", and `count` and `total` are both that person's fleet. A printer somebody else owns is not
  in the list at all.
- **`GET /bindings`, `GET /bindings/{id}`, `GET /controllers` and `GET /controllers/{name}` omit a binding,
  a refused row, a taken segment or a controller whose printer the caller may not see.** A binding the
  server does not show them is answered as a name this module does not drive, and a light whose only
  printers are somebody else's is not listed. `GET /bindings/{id}/layout` and `GET /lights/{light}/layouts`
  answer the same way.
- **`GET /status` and `GET /frames` omit the reading, the frame and the thumbnail of a printer the caller
  may not see.** A caller who may see none of this module's printers is answered an empty `bindings` list or
  an empty `frames` list, with `build` still beside it, and not the "no reading yet" refusal: nothing is
  wrong with the module, there is simply nothing of theirs in it.
- **The moments routes are narrowed the same way.** `GET /lights/{light}/moments` and
  `GET /lights/{light}/moments/{moment}` carry a `printers` list and one entry per printer that the caller
  may see, and a light with no such printer answers as a light this module does not drive.
- **A server that cannot answer is a refusal.** A read the server does not answer for — or a request it did
  not attribute to anybody — answers `ACCESS_UNKNOWN`, and never the whole fleet. The answer is kept for
  thirty seconds per person, so one screenful of reads is one question.
- **A light address is plain http on port 80, and nothing else.** `https://`, a port of its own such as
  `:8080`, or a path reaches a connection the manifest does not declare, so `light1_address` to
  `light5_address` and a binding's `controller` refuse it in words that name the two ports this release
  declares: 80 for the controller's own web interface and 4048 for DDP, the pixel path. A bare host and the
  same address written `:80` are the same address and are accepted.

## 0.9.0 — 2026-11-23

**The manifest now declares the connections this module makes, and the five declared light addresses are
the only addresses it may contact.** The marketplace review refused 0.8.0 because the process connects to
WLED controllers and `module.yaml` declared no `egress`; the format cannot name a host the module learns
at run time, and the argument for a list-shaped declaration is upstream (prusa3d/prusa-connect#49 and #58).
So this release adopts the supported shape with a small cap, and makes it true rather than merely declared.

- **`module.yaml` gains `options`: `light1_address` to `light5_address`, each `url` and not required, and
  one `egress` entry per option with ports 80 and 4048.** The count is a limit and not a default: five empty
  slots permit nothing. This is a manifest change, so **the operator re-approves the install** — a module
  updated in place keeps the declaration it was installed with until it is added again.
- **Those five values are the whole address set.** The module reads them from its settings on every pass;
  a binding, a light row or a route naming any other address is not driven, not probed and never written to.
  `GET /bindings` reports such a row under `refused`, with the sentence saying what to do, and the log names
  it once. The store still holds bindings, segments, layouts, moments and ignore flags keyed by address.
- **The Lights screen no longer adds or removes a light.** It draws the five declared slots: a filled one
  with what the light calls itself, its firmware and its pixel count; an empty one saying plainly that it is
  filled in the extension's own settings. Binding, ignoring and the tests stay, and the lights-with-no-printer
  list stays. `POST /lights` and `DELETE /lights/{name}` are gone, and a viewer was already refused on both.
- **`GET /lights` answers `slots` and `slot_count`**, and `lights` carries only declared addresses.
- **Migrating from 0.8.0 is a one-time, manual step, and it is stated rather than silent.** Upgrading from
  0.8.0? This module can no longer read light addresses from its own store: copy each light's address into
  the extension's own settings — `light1_address` to `light5_address`, five slots — and the Lights screen
  will fill them in. Until you do, nothing is driven, nothing is probed and nothing is written to. The
  README and the Lights screen's empty state say the same words.

## 0.8.0 — 2026-11-20

**Every route that changes something now asks the server whether the person making the change may, and
refuses when it may not.** The marketplace review found this and it was a real defect: the routes decided
nothing about their caller, so whether a person could rewrite this module's configuration depended only on
whether they could reach the module at all. A viewer could add a light — which makes the server probe any
address typed — take one off the list, rebind it, pause the display or move the zone. **The manifest gains a
`checks` block**, and an instance upgraded from 0.7.0 keeps the declaration it was installed with until it is
added again; until then every write answers `ACCESS_UNKNOWN` and changes nothing.

- **Configuration is a manager's, acting on a light is an operator's.** `POST` and `DELETE /lights`,
  `POST /lights/{name}/ignore` and its `DELETE`, `POST`, `PUT` and `DELETE /bindings`, `PUT` and
  `DELETE /states/{state}`, the two moment routes, `PUT` and `DELETE /bindings/{id}/layout`, `POST`, `PUT`
  and `DELETE /windows`, and `PUT /timezone` ask the server for `configure_resource`. `PUT` and
  `DELETE /pause`, both binding pauses, `POST /refresh`, the three preview routes, and the snapshot, restore
  and identify on one controller ask for `operate_resource`. A viewer holds neither and is refused on all
  twenty-eight.
- **A refusal is a sentence about permission, not the server's error.** A person the server says no for is
  answered `403` with `NOT_PERMITTED`: what the change needs, which role holds it, and that nothing was
  changed. The light is not probed and the document is not written.
- **A question that failed is a refusal, never a pass.** When the module cannot get an answer out of the
  server — no session with it, a declaration installed without these two checks — the change is refused with
  `503 ACCESS_UNKNOWN` and the module's log names the question that failed. Nothing is allowed because nobody
  said no.
- **The answer is kept for thirty seconds**, so a screen's handful of writes is one question, and a role
  changed on the server takes effect within that.
- **The screens are unchanged.** A refusal arrives as the same problem document every other refusal does, and
  the sentence in it is what the screen shows.

## 0.7.0 — 2026-11-19

**A layout writes its wall time on a 12-hour or a 24-hour clock, and the toggle is per binding.** The
operator's words were *"Can we add a toggle, for 12 vs 24 hour clock, per layout"*, and it is the layout
row's own key — `clock` — beside the zone rather than a setting for the whole instance, because two panels
showing two machines are read by two people. **The store moves to schema 10**; the upgrade writes nothing on
any row, a document that names no clock reads as 24-hour, and an older build refuses a document this one
writes by number.

- **`clock` on `PUT /bindings/{id}/layout`, and `clock` with `clock_origin` on every layout answer.**
  `12-hour` writes `ENDS 6:10 PM`; `24-hour` writes `ENDS 18:10` and is the default. A third value is
  refused with `LAYOUT_REFUSED`, naming both accepted ones, and nothing is written. `DELETE` puts the
  binding back to 24-hour like every other value on the row.
- **The toggle changes the ends line and nothing else.** The remaining and elapsed lines are quantities, not
  times of day: `42M` and `1H12M` read exactly the same on either clock.
- **A panel too narrow for the 12-hour spelling refuses the picture rather than trimming the time.** The
  line is measured in the module's own font — `ENDS 18:10` is 59 columns of a 256-column panel and
  `ENDS 6:10 PM` is 71, or 77 for the longest time a 12-hour clock can write — and a clock that does not fit
  is refused with the width it needs and the panel it has, on the panel, in the thumbnail and in the
  Layout screen's own verdict. A time cut to the room that is left would read as a different time.
- **The Layout screen carries the control beside the lines under the picture**, with the value's origin and
  the live fit verdict: turning 12-hour on where the panel cannot hold it shows the same refusal an
  overfilled panel gets, and the write is not sent.

## 0.6.0 — 2026-11-19

**The zone lives in this module's own store, and the Overview screen sets it.** It was a manifest setting, and
the manifest has declared no `options` since 0.4.0 took them out — so no install could name a zone at all, and
both things that need one refused: a brightness window could not be saved, and a panel's ends line drew nothing.
**The store moves to schema 9**; the upgrade writes an empty zone and reads the `timezone` setting once, so an
instance that had one keeps it, and a 0.5.1 build refuses a document this one writes, by name.

**A light is now named the way a printer is, and the three screens that scoped a light with a dropdown now
scope it with tabs.** Both are the operator's report of 2026-11-19: Overview drew a light as its address with
no link beside a printer whose name and address were both links, and Events, Layout and Diagnostics hid whose
data was on screen behind a `<select>`.

### Added

- **`GET /timezone` and `PUT /timezone`: the zone, where it came from, and how it got there.** The answer
  carries `timezone`, `origin` (`store`, `settings` or `none`), `source` (`browser`, `operator` or `settings`),
  `stored` and `persisted`. A zone is an IANA name such as America/Denver; an empty one, an unloadable one, or
  `Local` — which inside the container is UTC — is refused with `TIMEZONE_REFUSED` and **nothing is stored**.
  This module never clears a zone once one is set.
- **One field on the Overview screen shows the zone and where it came from.** On the first page load that finds
  no zone stored, the browser's own zone (`Intl.DateTimeFormat().resolvedOptions().timeZone`) is written once
  and the field says so; after that no browser overwrites a stored value, and the operator can change it at any
  time. A browser that reports no zone writes nothing, and a refused save says so plainly and does not render
  as saved.
- **`POST /refresh` pushes the current picture to every light this module drives, now.** Every binding is
  composed again from the printer reading taken as the sweep runs — not from the frame painted last — and
  written whether or not the light already shows it, because the steady pass deliberately skips a write whose
  content has not changed and forcing that write is the whole of what the button does. The scope is every
  binding: the segment this module owns on each light, and nothing else on that controller, so the operator's
  own WLED zones are never touched. The answer is **per light and per segment** — `refreshed`, `skipped`,
  `failed` or `not-reached`, each with its reason — because the person pressing it is looking at a light that
  is showing something stale, and a controller that did not answer has to be named rather than counted. One
  light is written at a time with its own time limit, so a slow controller costs its own row and not the
  sweep. A light inside a moment, holding a state's word, being flashed by an identify or paused is **left
  alone and answered as such**: nothing is written under a picture that owns the light, and the answer says
  which picture. A second press while a sweep runs is refused with `REFRESH_BUSY` and nothing is written by
  it; an install driving nothing answers that there is nothing to refresh. The same sweep is proved by
  comparing the forced write against the one the light already took, by leaving a panel mid-moment untouched,
  and by naming a controller that took no write.
- **`Refresh everything` sits immediately to the right of `Pause everything` on every screen.** It is drawn in
  the shell beside the pause, not on a screen, so it is on all of them; while a sweep runs it reads
  `Refreshing…` and is disabled. The answer is a panel under the header with one row per light — its name and
  address, the segment, and what happened — and a sentence saying how many of how many took the picture. No
  screen has to carry it, and no screen can be the one where it is missing.

### Changed

- **A brightness window is judged in this module's zone, and a panel's ends line writes its clock in it.** Both
  read the store rather than the `timezone` setting, which is now a migration source read once by the upgrade.
- **The refusals that said "the timezone setting" now say where a zone is set: the Overview screen.** A window
  that cannot be judged and an ends line that cannot write a clock both name an IANA example and the screen.
- **A light's identity is the same shape as a printer's: `morpheus (http://10.0.0.136)`, both parts links.**
  The name is what the light calls itself, read from the module's own light record, and the address is the one
  the operator stored. Both open the light's own page in a new window — Connect has no page for a WLED
  controller, so that is the only page it has. One component draws it on Overview's binding rows, Bindings'
  cards, Events' header, Diagnostics' header, the lights-with-no-printer list and the Lights screen's cards. A
  light that has never answered has no name to show, so its address stands alone.
- **Events, Layout and Diagnostics scope a light by tabs instead of a dropdown.** One tab per light, in the
  place the `<select>` stood, titled with the name the light calls itself and its bare address —
  `morpheus (10.0.0.136)` — and the tab set is exactly what the dropdown listed. The title is text rather than
  links: an anchor inside a tab swallows the press. Diagnostics' selector used to list bindings; the unit is
  now the light, a light carrying more than one binding shows the binding chooser **inside** its tab, and
  everything below it — the four tiles, the picture, the reason, the timeline, the three situations — is keyed
  on the same binding it was keyed on before.
- **`GET /status` publishes the build it is answering from: `version`, `contract`, `store_schema` and
  `repository`.** It rides on both shapes of the answer — beside the single frame and beside the bindings
  list — and every number is the running process's own, so a screen never states a version belonging to a
  binary it is not running. `contract` is the wire major the host and this build must agree on, and
  `store_schema` is the document version this build writes and steps an older one up to.
- **Diagnostics prints one line naming the build, beside the tiles: `WLED Printer Status 0.6.0 · store
  schema 9`.** The version comes from `GET /status` and not from the bundle; the line is absent when the
  route has not answered, rather than guessed. The version number is a link to the project's repository in a
  new window, and the module's name is that link when the route reports no version — so a reader can always
  reach the source. Nothing is hardcoded in the browser half: the repository travels with the other build
  facts.
- **A module granted no data directory still runs on the `timezone` setting**, exactly as it did before the
  store existed; nothing else reads the setting any more.


**This release declares no outbound connections.** The manifest used to name two addresses, and they were the
author's own lights: every installer read them in the approval prompt, and an instance driving a different
controller described a connection nothing was making. The block is gone, and its absence means the release
declares nothing. The module still talks only to the WLED controllers the operator adds on its **Lights**
screen — their addresses live in the module's own store, which the manifest was never able to name. No route,
no screen and no stored document changes.

## 0.5.0 — 2026-11-19

The Lights screen is three levels deep — the screen, then **In-Use / Available / Ignored**, then one tab per
light — and a light can be **ignored**, which keeps it and takes it out of every other list. **The store moves
to schema 8**: an upgrade steps the document forward, and a 0.4.0 build refuses a document this
one writes, by name — so a way back needs the store restored beside the older binary, not the binary alone.

### Added

- **`POST /lights/{name}/ignore` puts a light out of the way, and `DELETE /lights/{name}/ignore` brings it
  back.** An ignored light stays in the store and stays on `GET /lights` — with its address, its facts and
  whether it answers — and it is left out of every list that offers a light to act on: the Overview's *lights
  with no printer*, the pickers on Bindings, and the Lights screen's own In-Use and Available tabs. Nothing is
  written to the light, and none of its facts are lost. Bringing one back is always allowed, on any light.
- **Ignoring a light a binding drives is refused, and the refusal names the bindings.** A binding is this
  module's promise to write to that light, so a light it is writing to is not one the module may hide. The
  screen's button is off in exactly that case and says why.
- **`GET /lights` carries `ignored` on every light.** The flag is the only thing that says a light has been
  pushed out of the way, and the Ignored list is drawn from this route rather than from a second source.

### Changed

- **Every screen is drawn from one design system, and the design system is the host's own.** The module
  reads its colours, spacing, corners and type from Connect's own variables, so its pages follow the
  instance's light or dark theme — a theme switched while a page is open is followed with no reload — and
  no screen can drift from the rest of the app. `docs/style-guide.md` is the guide this is checked against.
- **A printer is its name and its address, both links** — `Hermes MK4 (…/printers/07e893bb-…)`, the shape
  the Lights screen already gave a light — on every screen that names one: Overview, Bindings and its
  list of printers with no light, the Lights screen's segment column, Events, Layout and Diagnostics.
- **The Lights screen is three levels, not one long stack.** *Lights* is the screen; under it **In-Use** (a
  light with at least one binding), **Available** (known, nothing on it, not ignored) and **Ignored**; and
  inside a bucket, **one tab per light**. The screen opens on In-Use, and after adding a light or bringing one
  back it follows the light to the tab it landed on.
- **A light is a tab of its own, titled with the name it calls itself** — or, for a light that has never
  answered, with its address. The tab is keyed by the light's address, so renaming a light in WLED changes a
  word on a tab and never moves it. The card that used to be one of a stack is that tab's whole content:
  segments, presets, snapshots, the four proved tests, the disclosure and the remove control are all still
  there.
- **A tab strip that grows scrolls sideways and never wraps**, because a network can answer with nineteen
  WLED instances and a wrapped strip would rebuild the crowding the tabs exist to remove.
- **The Overview's gap list and the Bindings pickers leave ignored lights out**, so a light pushed out of the
  way is not offered anywhere else in the module.

### Fixed

- **A bucket's explanation and its strip can no longer disagree about which bucket is open**: the panel is
  drawn from the same bucket as the strip above it.

## 0.4.0 — 2026-11-19

Nothing about the store, the routes or the manifest's grants changed: this release is screens, copy and
links. The screen called *Right now* is called **Overview**, and the two gaps it can close — a printer on
no light, a light with no printer — are always drawn on it. A light is shown by the name it calls itself
with its address beside it, both parts links, and the lights with no printer come first. Every printer's
name opens that printer's page in Prusa Connect. Bindings says when it last wrote to each light. On
Layout a press lands where it is aimed, three explanatory blocks fold away, and every dropdown is
readable in dark mode. The store is still schema 7 and no permission was added.

### Changed

- **A light is shown by the name it calls itself, with its address beside it, and both are links.** The
  heading of a card on the Lights screen reads `CyberDesk (http://10.0.0.253)` — the name the light
  reported when it was read, never the address and never anything typed — and each part opens that
  light's own web interface in a new window, with an accessible name that says so. A light that has not
  answered yet has no name to show, so its address stands alone, still a link, and the card says it has
  not answered.
- **The lights with no printer are the first thing on the Lights screen, under their own heading.** They
  used to be one card lost among the lights already doing a job, which meant a light somebody had just
  added had to be hunted for. *Lights with no printer* now sits above *Lights with a printer on them*,
  with a count beside each, in the same shape the Overview's gap lists use; each area stays drawn when
  it is empty and says so in one line. A light with a printer on one of its zones has a binding and
  belongs in the second area, not the first.
- **Every printer's name is a link to that printer's own page in Prusa Connect, in a new window.** The
  rows on Overview, the rows and the printers-with-no-light list on Bindings, the per-printer rows on
  Events, the printer tile on Diagnostics, a card's heading on Layout and a light's segment table on
  Lights all open `…/printers/<device id>` from the Connect instance the module is being looked at
  through — the same address the app's own printer rows use. The address is built from the page the
  module is drawn on, so one bundle is right at an address, at a name, and under a proxy that keeps a
  path prefix; no install's address is written into the module. Each link carries an accessible name
  that says what opens and that it opens in a new window. A name inside a control that picks something
  — the Overview's printer picker and the binding chips on Layout — stays plain text, because a link
  inside a button cannot be pressed and would make the picker stop working.

### Fixed

- **Bindings says when each light was last written to, under a column headed *Last Updated*.** The
  column used to read *Writing*, and a row whose write time the screen could not read — or could not
  match to its own row — read "nothing written yet" for a binding the module was writing to every
  minute, which is a statement about the binding rather than about the read. The column now shows each
  binding's own last write, from the same answer the Overview's "wrote 4 minutes ago" comes from, keyed
  on the binding's own id, which is the one name the row and the frame cannot disagree about. A row
  whose write time genuinely cannot be read now says so with the reason, so *nothing written yet* is
  only said for a binding that has never been written to; a light that has stopped answering still
  says so in its own heading.
- **The paragraph about replacing a light appears once for the page, not on every card.** There is no
  replace route, so the paragraph explains a feature that does not exist — and repeated per light it
  was an apology rather than information about the light. It is now one line for the whole screen,
  folded away and closed by default, saying what a swap would check (identical hardware, segments
  matched by name) and that it is not built here. The cards go back to describing the lights.
- **A line's toggle changes that line and nothing else on the Layout screen.** Pressing one of the
  seven used to move the whole card — the line above the controls saying "Saved" was cleared before
  each write and set again when the route answered, so every control jumped up a row and back down,
  twice per press — and every control on the screen was disabled until the answer landed, which
  swallowed the next press and took the keyboard away from the toggle that had just been pressed.
  A press now lands where it is aimed, the toggle keeps the keyboard, and the count, the sketch and
  the verdict are the only things that change. The only thing still raised by a press is the "Saved"
  line itself, the first time in a visit that a change is written, because it sits above the card.
- **Two changes made in quick succession both reach the store.** A second press used to be swallowed
  while the first was being written, because every control was disabled until the route answered; and
  an answer arriving after a newer change could put the older value back on screen. Writes for one
  binding now go out in the order they were made, and an answer that a newer change has overtaken is
  not applied to the controls.
- **"Put a printer on a light" is always on the Overview, and always shows what is missing.** The block
  now lists the printers no binding names and the lights no binding names, one line per side when that
  side is empty — *Every printer is on a light* / *Every light has a printer* — and it is drawn every
  time, so a light added by address and never bound is visible without hunting for it. A light with a
  printer on one of its zones counts as bound: it is not offered here, because it already has a job.
  The bind button on a light, `bind them all` and the defaults behind them appear only when there is a
  printer to pick, so the block never draws a control that cannot act. (This replaces the version that
  hid the whole block unless a printer and a light were both free — which hid the list itself.)
- **The screen called "Right now" is called Overview.** The rail entry and the heading both read
  Overview — the name the design record and the requirements have always used in the second half of
  their own heading. Nothing else about the screen changed: same id, same place, first in the rail.
- **Dropdown lists are readable in dark mode.** The closed control was right and the open list was
  white text on a white popup, because the list is drawn by the browser and painted from the page's
  colour scheme, while this module's palette switches on the host's `.dark` class and never told the
  browser which scheme it was in. Every select, input and textarea in the module now follows the
  host's theme, including the three in the bind panel, which the library draws outside the module's
  own markup.
- **Three explanatory blocks are folded away until they are asked for, and open from the keyboard.**
  Bindings' *What is refused, and why*, and Diagnostics' *The reasons it can give* and *The honest
  limits*, are each a summary line that Enter or Space expands, with the open state announced; one
  component draws all three, and none of them can start open.

## 0.3.0 — 2026-11-19

Lights are a thing in this module. The screen called Devices is called **Lights**, and a light can be
added by typing its address, which is read before it is kept. The store is at schema version 7: a
document stamped 5 or 6 is stepped up one version at a time and written back stamped, and a document
from a newer release is still refused by name. A rollback to `0.2.0` needs the older document it was
written with.

### Added

- **A list of lights this module knows**, whether or not a printer is shown on one. Until now a light
  existed only because a binding named its address, so there was nothing to add a light to. Each row
  carries the address as the operator wrote it and what the light said about itself when it was read:
  the name it calls itself, its firmware, how many pixels it drives, and whether it is a panel or a
  strip. `GET /lights` answers the list, `POST /lights` adds one, `DELETE /lights/{name}` takes one off.
- **Adding a light by address probes it first.** `POST /lights` with `{"address": "10.0.0.253"}` reads
  the light's own `/json/info` through this module's WLED client and stores nothing unless a WLED
  controller answered. Four refusals, each in words and each leaving the store untouched:
  `LIGHT_REFUSED` for an address nothing answers at and for something that answers but is not a WLED
  light, `LIGHT_ALREADY_KNOWN` for a light already on the list, `LIGHT_BODY_INVALID` for a body that
  names no address or one no client can be built for. An address typed without a scheme is read as
  http. Adding a light needs no free printer: a light you own is a fact on its own.
- **Removing a light** is refused with `LIGHT_REFUSED` while a binding still writes to it, and the
  detail names the bindings. Snapshots already taken are kept.
- The Lights screen draws **one card per light**, which is what §2.6 has always said: hardware facts,
  its own segments, its own presets, the tests and the snapshots, on a light with no printer on it as
  well as on one with. The tests are offered only where a printer is shown, because they paint a light
  this module is drawing.
- A light that is not answering still shows the facts it last answered with, and the age of that
  reading, rather than an empty card.

### Changed

- The screen called **Devices** is called **Lights** — on the rail, as its title, and in the copy that
  refers to it. Its route id is unchanged, and so are the light routes it calls.
- `GET /controllers/{name}` and the snapshot, preset and identify routes accept a light this module
  knows but drives nothing on, so a light added with no printer on it can still be read.
- The Lights screen's sentence is now about what discovery **needs** rather than about what is coming:
  mDNS has to be carried across the host's Docker bridge, which the operator's host now does and
  [`docs/mdns-in-docker.md`](docs/mdns-in-docker.md) writes down. Typing an address still works, and
  this module still does not browse for lights itself. No empty "discovered lights" card.

### Upgrading

The store steps to schema version 7 and every address a binding already names becomes a light row, so
the lights an install is already driving appear on their own with the addresses they were given. The
facts on those rows are filled from the light the first time it answers; until then the card shows the
address and says the light has not been read yet.

## 0.2.0 — 2026-11-19

The module's own page, the moment and state tables, a layout per binding, several lights showing one
printer, and the presets and identify routes. The store is at schema version 6: a document stamped 5 is
upgraded in place — its layout rows gain the seven optional lines, each off — and written back stamped, and
a document from a newer release is still refused by name. A rollback to `0.1.0` needs the older document it
was written with.

### Added

- A printer may sit on several lights. Two bindings may show one printer — a panel in one room and a strip
  in another — and each draws the same job for the room it is in, which is the multi-room status the
  requirements ask for. The same segment of the same controller is still one binding's, and the refusal
  names the light, the segment and the binding that got there first.
- A binding is named by its own `id`: the printer's device id while that printer has one binding, and
  `<device id>@<light>:<segment>` — `07e893bb-b922-4ff0-9ad3-061b957400c3@10.0.0.253:whole` — once it has
  two. The name is written into the configuration document when it is minted and never changed, so the
  binding an install is already running keeps the path it answered at: `GET /bindings/07e893bb-…` still
  answers. `GET /bindings` and `GET /bindings/{id}` carry `id`, `light`, `segment` and `whole`, and
  `GET /printers` carries `bound_count`, so two rows for one printer can be told apart. `POST /bindings`
  answers the new binding's `id`, which is the path to use afterwards.
- `GET /bindings/{id}/layout` and `DELETE` on it are keyed on the binding rather than on the printer, so a
  panel and a strip showing one machine keep two pictures instead of one shared one.
- `GET /controllers/{name}` answers the segments the light itself holds — its `id`, its `name` and its
  four bounds — which is the list every segment picker is built from. `segments_known` says whether the
  controller answered; a light that is unplugged answers `200` with an empty list and `segments_unread`
  saying why, instead of failing the route or offering an empty list as though the light had no segments.
- The module keeps its own configuration in one versioned JSON document in a writable directory it now
  asks for at install. The host's settings are read once, as a migration source, and the document is what
  runs afterwards. That is what makes a change made through the module's routes survive a restart and an
  upgrade — and, as before, not a `module purge` or a fresh install, which wipes the directory.
- A configuration document written by an older release is upgraded to the current schema version and
  written back stamped, rather than being refused or read as though it were current. One written by a
  newer release is refused, naming both versions.
- `GET /states` answers the state table the Colours screen draws: one row per state with the colour, the
  word and the `holds` value in force, and — beside each of the three — whether it is yours or the
  built-in default, so a screen can offer a reset only where there is something to reset. The ten states
  the printer reports are there, and so are the two conditions it has no word for, `Disconnected` and
  `Stale`, marked as conditions and counted separately.
- `PUT /states/{state}` sets a state's colour, word and hold, and `DELETE /states/{state}` puts it back to
  the colour, no word and `holds: forever`. A `holds` that is not `forever`, `30s`, `60s` or `5m` is
  refused by name rather than rounded, and a colour channel outside 0-255 is refused with the number. The
  answer says what the word is doing — `word_shows` is `showing`, `expired`, `later` or `none`, with
  `word_until` beside it in RFC 3339 — so a screen can say "on the light until 20:01" rather than showing a
  200 for a word that will never appear. `GET /states` and `GET /states/{state}` carry the same two fields.
- `GET /lights/{light}/moments` answers one light's whole moment table: every moment it has, with one
  entry per printer on it — the same rows the screen draws as sub-rows when a light carries several
  printers, and the flat table when it carries one. `PUT /lights/{light}/moments/{moment}` sets one
  printer's entry and `DELETE …?printer=` puts it back to the default. A `which` that does not belong to
  its `shows` is refused with the reason. Only the finished moment is on by default, showing the word
  this build already draws for a minute.
- A moment can be edited while the light is not answering: a preset name is taken as written and the light
  is never asked.
- The moment table is what the light shows when something happens, and this release fires it. The
  transitions the printer reports are looked up per binding — finished, started, paused, cancelled,
  filament change, error or attention — and the entry is shown for its `for`, a duration or `forever`, and
  then handed back; a printer that stops reporting while a job is live shows the `printer-went-quiet`
  entry. `Preset` takes the whole light, names one of its own presets and puts back what it captured, and
  is refused on a borrowed zone with the segment named. `Word` is drawn on a panel, and a strip shows the
  moment's colour instead. `Colour` paints that state's colour, so a recoloured state is what a moment
  about it paints. `Nothing`, and an entry that is switched off, show nothing at all. A binding nobody has
  edited fires what this module has always fired: the finished word, for a minute.
- The configuration document is at schema version 2. A version 1 document is stepped up in place, bindings
  and all, with both new tables empty; one written before the version was stamped is stepped through both
  shapes rather than skipping to the current one.
- `GET /bindings/{id}/layout` answers the layout one binding composes with — `bar`, `bar_band`, `bar_rows`,
  `percent`, `percent_scale`, `name`, `rotation` and `rotate_seconds` — with, beside each value, whether it
  is yours or the built-in default. `PUT /bindings/{id}/layout` writes one and `DELETE` puts it back to the
  default; `GET /lights/{light}/layouts` answers every binding on one light. A layout is per binding
  because a panel and a strip do not compose the same way. A binding nobody has edited answers the default
  rather than an empty object.
- The layout table composes the panel, and `percent_scale` and `rotation` are drawn rather than only
  reported. `percent_scale` pins the digits to 5, 4 or 3, and a scale the band cannot hold is refused
  rather than cropped. `rotation: side-by-side` puts the digits on the left and the job's name on the
  right at scale 2, cut to the columns that are left, with the digits a scale smaller there, and a name
  with less than three glyphs of room is not drawn at all. `take-turns`, and a binding with no row of its
  own, draw exactly what this module drew before.
- `GET /windows` answers the brightness windows, judged in the zone the `timezone` setting names and never in
  the container's own clock, with the zone and the instant written beside them. `POST /windows` adds one,
  `PUT /windows/{index}` replaces one in its place and `DELETE /windows/{index}` removes one. A window whose
  end precedes its start wraps midnight and is accepted; one whose two ends are the same is refused, as is a
  brightness outside 0-255 and a window written with no `timezone` to judge it in. Overlapping windows are
  allowed and the first one wins. Nothing here moves the light yet.
- `GET /pause` answers every pause of both scopes: whether it is on, which scope it is, and the absolute
  instant it ends at — or that it does not. `PUT /pause` pauses everything and `PUT /bindings/{id}/pause`
  pauses one binding; `DELETE` on either resumes. The six lengths are `10m`, `1h`, `6h`, `1d`, `3d` and
  `forever`. The expiry is kept as an instant rather than a timer, so a timed pause survives a restart and a
  settings save. A binding that drives a borrowed zone is reported as `hands-back` and never `off`, because
  the rest of that strip belongs to its owner. This release stores and reports a pause and does not yet
  switch the light off.
- The configuration document is at schema version 4. A version 3 document is stepped up in place: every
  binding line gains its `id`, and every layout row is re-keyed from the printer to that binding with every
  field it carried unchanged. A version 2 document is stepped through both shapes, with the layout table,
  the windows and the pause arriving empty, and one written before the version was stamped is stepped
  through every shape rather than skipping to the current one.
- `GET /frames` answers one frame per binding for the Overview screen's thumbnails: the frame this module
  decided — colour, fill, total, percent, the job's name and the reason — how old the reading behind it is,
  when the light last took a write, and the picture itself as a PNG. The picture is drawn by the same code
  that draws the light, so a thumbnail cannot disagree with the panel, and it is a reconstruction: this
  firmware cannot read its pixels back. Nothing on this route opens a socket to a controller, so a light
  that has stopped answering still has a picture, from its last reading, with `stale` true and the age in
  seconds beside it. A panel is composed exactly as the painter composes it while a job is running — with
  the layout that binding composes with, and the half of a take-turns rotation that is up — and is
  otherwise its own fill; a light that is paused is drawn dark, a light holding a moment's word or colour
  is drawn as that word or colour, and a light running one of its own presets keeps the steady frame with
  a sentence saying so, because a preset cannot be read back. A binding that borrows a segment draws only
  that segment's run.
- `GET /devices/{name}/snapshot` answers the snapshots this module holds of one light, newest first, and
  `POST` on the same route takes one now: the light's `/json/cfg`, its `/presets.json`, its `/json/state`,
  and the identity a restore is checked against — the address, the name the light calls itself, its
  firmware, and its shape and pixel count. Each snapshot is a file of its own in the module's data
  directory, `0600`, named after the light and the moment, `10.0.0.136-20261119T183002Z`. They are files and
  not part of the configuration document, so the document stays at schema version 3 and a module purge that
  loses the bindings does not lose the backups.
  `GET /devices/{name}/snapshot/{id}` answers one, with the table a restore would send and the list it
  would not.
- Every snapshot says what it does not hold: the wifi password is not in a configuration dump at all on
  either of the operator's lights, so a literal hundred-per-cent clone including the credentials is
  impossible over the API, and `complete_clone` is false on every answer rather than implied.
- The four preview routes fire at **every light the instance drives** rather than only at an install holding
  one: `POST /preview-finished`, `POST /preview-frame` and `POST /preview-pattern` answer one entry per light
  in `lights`, and `?light=<name>` aims a request at one of them by the name `GET /controllers` gives it. A
  light that cannot take the picture is refused for that light and named beside the ones that did, and the
  request is refused as a whole only when no light took it. `PREVIEW_NOT_RUNNING` now means one thing —
  the instance is driving no light at all — instead of describing a two-light install the message did not
  fit. This is what a two-light install was missing: the firmware cannot be asked what its pixels are, so
  these routes are the only instrument that says whether anything is lit, and they refused on the one
  deployment with more than one light to look at.
- The diagnostic ladder runs on a strip. A controller that reports no matrix is one run of LEDs, so
  `solid` lights the whole run, `border` puts white at its two ends, and `quarters` becomes four bands in
  the same order — twelve pixels each on a 48-LED strip — instead of the route refusing the light outright.
  A word and a composed frame still need a panel and are still refused on a strip.
- The configuration document is at schema version 5. A state's row now carries the moment its word was
  written, and a version 4 document is stepped up in place with every table unchanged: no row gains a
  moment, because version 4 never recorded one. A version 6 document is refused, naming both versions, and
  one written before the version was stamped is stepped through every shape rather than skipping to the
  current one.
- `POST /devices/{name}/restore` puts a snapshot's configuration back on the light it was taken from. It
  requires `confirm: true`, refuses a snapshot from another light and one from a display of another shape
  or pixel count, takes a safety snapshot of the light as it is now and keeps it before writing anything,
  and waits for the light to answer again before it says the restore took — nine seconds at most, against
  the 5.7 seconds a measured reboot takes. It writes `light`, `def`, `if`, `timers`, `um`, `ap`, `id` and
  the presets, sends the `nw` section whole except for its `ins` credential, and never writes `rev`, `vid`,
  `hw`, `ol`, `ota`, `remote` or `wifi`; the answer lists both sides with the reason for each. A restore
  that writes the configuration and then does not see the light answer is refused with the safety
  snapshot's id rather than reported as a success.
- The Events screen is the moment table, one light at a time: the light is chosen at the top, the moment is
  the row, and a light carrying more than one printer gains an indented sub-row per printer with that
  printer's segment and its own `enabled`, `shows`, `which` and `for` — a light carrying one printer is
  exactly the flat table. `shows` decides what `which` is: a preset picked from the light's own
  `GET /devices/{name}/presets` list, or — when the light cannot be read — typed, with the route's own reason
  beside the field and the name stored as written, because a light that is unplugged must not stop somebody
  editing; a word
  for a panel; one of the twelve state
  names; or nothing. The field changes with the choice, and a `which` that does not belong to its `shows`
  is refused with the reason beside the field rather than coerced. A change is written into the module's
  own store and kept whether or not the light is answering, a row at its default says so and offers no
  reset, and a stored row offers one.
- The Colours screen shows ten rows, each drawn twice — a 256 × 64 panel and a 48-pixel strip — from the
  module's own font at its own scale of five, with a colour, an editable word and a `holds` per row. The
  rows are the approved screen's own: the eight states a person has something to say about, and, in the
  two places `BUSY` and `READY` would have taken, the light unreachable and the printer lost — the two
  conditions this module computes, and the host has no word for either. `BUSY` and `READY` are still in
  the table the routes serve and still paintable and overridable; this page does not edit them and says
  so. Each of the colour, the word and the hold says whether it came from you or from the table, a reset
  appears only where something is stored, and the word's standing is shown rather than implied: `showing`
  with the instant it stops, `expired` when the hold has run out — where the preview drops the word,
  because that is what the light shows — or `later` when no light is showing that state. A character the
  font cannot draw, and a word too wide for the panel at that scale, are named beside the field, because
  the module refuses such a word and draws the state's colour instead.
- The Layout screen has two renderings, because a panel and a strip are not the same hardware. A **panel** is
  the composer: the bar on or off, the band it sits in, how many rows it takes of the panel's own height, the
  percentage at scale 5, 4 or 3, the job's name, and whether the two take turns or sit side by side, every N
  seconds — and the arithmetic is shown rather than hidden, with the boxes drawn to scale and a verdict: 64
  rows with a 12-row bar leaves 52, and digits at scale five are 35 rows. A layout that will not fit is
  **refused, not cropped**, so a change that would draw an empty panel is not written and the sentence says
  which numbers disagree; a light whose frame has never been drawn has no known height, and then the write is
  allowed and the fit is judged where it is drawn, exactly as the route argues. Every value carries whether it
  is yours or the default, a binding nobody has laid out answers the built-in default rather than an empty
  box, and `DELETE` on the binding — one reset for the whole row, because that is the route — puts every value
  back. A **strip** is deliberately almost empty: it fills from the left, 0 % lights nothing and 100 % lights
  the whole run, a brightness exists only for a whole strip and is edited in Bindings, and the four panel
  controls are not offered — with the page saying that is the dimension rather than a missing feature, and
  that a layout stored for a strip is kept and changes nothing. **`side-by-side` is built and drawn**, and the
  page says quietly that only a job in progress composes, so a layout's look needs a print.
- The Devices screen is one card per light and nothing about printers beyond which segment one sits on. A card
  carries the hardware facts — the name the light calls itself and its firmware from its last snapshot, the
  shape and pixel count from the frame the module is drawing, and its segment count; the light's own segments
  with all four bounds, read-only; its own presets, read-only, with an unnamed slot shown as unnamed and a
  light that could not be read saying why; the four proved tests as presses that say before they fire that
  they paint the real light for a minute; an `identify` whose button is off, because the route exists below
  and this card is not wired to it yet; snapshots with a take-now button, what each file cannot give back,
  and a restore behind a warning that names the destruction, states that it has **never been run against
  a real light**, and shows the sections written and the sections withheld; and a paragraph where
  `Replace this light…` would be, saying there is no replace route and what the swap would have to check.
  A light that is not answering has every test and its restore switched off, with the reason on the card.
- `GET /devices/{name}/presets` answers the presets the light itself holds, by slot and by name: the list a
  moment's `which` is picked from and the read-only list a light's card shows, read from the controller's
  own `/presets.json` when the route is called. `presets_known` says whether the light answered — a light
  that is unplugged answers `200` with an empty list and `presets_unread` saying why, rather than failing
  the page or offering an empty list as though the light held nothing — and a light holding none says so in
  words. Slot 0 is not listed: it is WLED's own, and both lights answer with an empty object there. A slot
  with no name is listed with an empty name and `unnamed: true`, because it is still a preset the light
  holds. No preset's body is read out: segments, effects and palettes stay in WLED's own interface.
- `POST /devices/{name}/identify` flashes a light so that a person can see which light a name means: on,
  then off, one second in each state, five times, and then the light is put back exactly as it was found —
  the power it was in, its brightness and every segment it was drawing — with the picture this module was
  showing painted again the moment it is back rather than at the next heartbeat. The flash is handed to the
  writer that owns the light rather than written beside it, so the steady frame waits for the flash instead
  of being painted over it. Ten seconds of flashing does not fit the host's ten-second call, so the answer
  says what is running rather than holding the call open for it: `202` carries how many flashes, how long
  each state lasts, the power the light was found in and when the flash ends, and the module's log carries
  the line when the light is back. A light this module drives one borrowed segment of is refused (`409
  IDENTIFY_BORROWED_SEGMENT`) — power on a WLED controller belongs to the whole strip, so a flash there
  would take the owner's segments with it — and so is a paused light (`409 IDENTIFY_PAUSED`, naming when
  the pause ends). A light that does not answer is a `503 IDENTIFY_UNREACHABLE` with nothing written,
  rather than a call the host gives up on.

- **A panel's layout can carry seven optional lines under the picture**, each switched on for one binding:
  how long the job has left (`42M`, `1H12M`), the clock time it ends at (`ENDS 11:12`, in the `timezone`
  setting's zone), the temperatures (`NOZ 221/220 BED 60`), how long it has been printing (`1H12M`), the
  material (`PLA`), the printer's own name (`HERMES MK4`) and how far up it has printed (`Z 8.6MM`). The
  keys are `remaining`, `ends`, `temperatures`, `elapsed`, `material`, `printer_name` and `layer` on
  `PUT /bindings/{id}/layout`, and every one of them is reported with its own `_origin` on `GET
  /lights/{light}/layouts` and on `GET /bindings/{id}/layout`, so a screen can say whose value it is showing
  and offer a reset only where there is one. The Layout screen is where they are switched on.
- The lines are drawn at the font's own size, seven rows each with one blank row between, in that fixed
  order, along the bottom of the text band; the digits and the name are centred in the rows the lines leave.
  A line whose reading the printer has not reported is not drawn, but its rows stay reserved, so the digits
  do not change size as readings come and go. A panel with all seven off draws exactly the picture it drew
  before they existed.
- A set of lines the panel cannot hold is **refused rather than cropped**, and the refusal is a sentence
  naming the lines that did not fit, the ones that did, and which of the two numbers the picture is made of
  would take them all — a thinner bar, or a smaller `percent_scale`. 64 rows with a 12-row bar leave 52; the
  digits at scale 5 take 35 of them, so two lines fit and a third does not (four fit if the percentage drops
to scale 3).
- `layer` is the Z position and not a layer number: the printer reports a height and no count of layers, so
  the line says `Z 8.6MM` rather than inventing a number nothing measured.

### Changed

- **`module.yaml` declares no options.** The host's settings pane is gone from this module's page, which
  now offers the module's own tab and nothing stale beside it: the lights, the moments, the state words, the
  layout, the brightness windows and a pause are edited on the module's own screens and kept in its own
  store, as the requirements said they should be. An install from a release that did carry the nine settings
  is migrated from them once, on its first start; a fresh install starts on the module's own defaults, drives
  nothing, and its first light is added on the Bindings screen. `module add` no longer needs `-settings`, and
  passing the old settings file now fails the start — every key in it is one the module does not read.
- The manifest's two declared connections name the controllers rather than a setting: with no `options`
  there is no setting left for them to name. Read the note in `module.yaml` before pointing this at a third
  light.
- **The font holds forty-three glyphs**, which is the set the requirements lock: A–Z, 0–9, space, and
  `.` `-` `%` `:` `/` `_`. The colon and the slash were missing from the first build, which wrote the ETA as
  `ENDS 11.12` and the temperatures as `NOZ 221 220 BED 60` to do without them; they read `ENDS 11:12` and
  `NOZ 221/220 BED 60` now. The underscore is in the font for a word a person writes, but a job's own name
  still has its underscores turned into spaces, so a slicer's file name reads as words exactly as before.
  The warning on the Colours screen names the forty-three, and a character outside them is still refused
  rather than drawn as a gap.

### Fixed

- The **last write** on the diagnostics and overview screens is now the age of the last write, on a panel as
  well as on a strip. A panel holding a print's picture, or a word a state carries, is written once a second
  to keep it in the firmware's live mode — and those writes were not being recorded, so the age stood at the
  moment the picture was first put up: measured at **17 minutes** on a panel being written every second,
  while the strip beside it read 9 to 56 seconds and both readings were under a second old.
- A state's word now hands the light back to its steady picture in the same pass its hold runs out. Before
  this, a light carrying a word set on a state that was already showing could go **black** the moment the
  hold expired — the panel's own establishing body, with the word's name still on the segment — and stay
  black until the module's once-a-minute repaint came round: measured on the operator's 256 × 64 panel
  three times, on the stroke once and 13 s and 15 s late twice. The picture now lands 0.07 s and 0.29 s
  after the stroke, with the segment's name cleared in the same body.
- A word set on a state that is already being shown is now shown for its full length, counted from the
  write instead of from the moment the state began. Before this, `PUT /states/FINISHED` with
  `{"word":"SWEEP","holds":"60s"}` answered `200` and changed nothing on a light: the printer had finished
  hours earlier, so the sixty seconds had run out before the word existed. A word still written before its
  state begins holds from the entry, which is what it always did, and a word whose hold has run out is now
  reported as `expired` in the answer rather than as an ordinary success.
- The Bindings tab offers a printer that is already shown on another light, and says which light it is on
  beside the name — `Hermes MK4 — already on 10.0.0.136` — so a second light can be given to a printer from
  the screen and not only by `POST /bindings`. A printer already shown on the light being edited is still
  not offered there, the segments that light has taken are listed under the segment field, and a segment
  that is already taken — or a whole-light binding where a segment is taken, and a segment where the light
  is taken whole — is said before Save rather than only in the refusal after it. Each row names its light
  beside the address, and a printer shown by more than one binding says so under its name, so two rows of
  one printer read as two lights rather than as a duplicate.
- A binding added, moved or deleted through `POST /bindings`, `PUT /bindings/{id}` or
  `DELETE /bindings/{id}` is now written into the module's own configuration document, in the same write the
  colour, moment, layout, brightness-window and pause tables use. Before this it changed only what the
  running process was driving: the answer said `applied: true` with `persisted: false`, and the binding was
  gone at the next restart or settings save — which is how a strip bound an hour earlier disappeared and
  left the panel alone. A replace keeps the binding's `id`, so a binding moved from one segment to another
  is on the new segment after a restart under the name it already had.
- A change to a binding that cannot be kept is refused rather than applied and lost. If the module was
  granted no data directory, if the directory will not take the write, or if the document was written by a
  newer release, the route answers `503 STORE_UNAVAILABLE`, the set that was running is still running, and
  nothing is reported as applied.

## 0.1.0 - 2026-11-18

The first release, published as a beta: the marketplace lists it on its beta channel, and it will change.

One printer is read through the Connect instance the module runs beside, and one WLED controller is
painted — a colour for the printer's state and a fill for the job's progress. On a controller that carries
several segments the module borrows one, draws inside it, and gives it back when it stops. A finished job
holds the whole light, and keeps holding it.

### Added

- `GET /status` answers what the module currently thinks: the printer it watches, how old that reading
  is, the frame it has decided, and what the last write to the light did.
- The setting `controller_address` names the one WLED controller to drive when `bindings` is empty. It is
  no longer required, because an instance that lists several printers in `bindings` has no single address
  to name; with neither written the module refuses to start and says so.
- The setting `printer` picks the printer to watch, by device id or by name. Left empty it takes the only
  printer the instance holds, and refuses to choose between several.
- The setting `brightness` sets what the module writes to the controller once at start, 0-255.
- The setting `brightness_schedule` follows the time of day: one window per line, each with `from` and `to`
  as `HH:MM`, a `brightness` 0-255 and optionally `days`. A window's `from` minute is inside it and its `to`
  minute is not; a window may wrap midnight (`22:00`-`07:00`); the first window that contains the moment
  decides; and wherever none does, the fixed `brightness` stands. Empty or absent, nothing changes from the
  brightness this module has always written, and it is written once per change rather than once a tick — on
  the next turn of the writer's own loop, so a window's edge lands within a second or two. A borrowed
  segment never follows it: it writes no brightness at all.
- The setting `timezone` names the zone a `brightness_schedule` is judged in, as an IANA name such as
  `America/Denver`. It is **required** whenever a schedule is written, and a schedule with an empty or
  unloadable zone refuses the start with a sentence naming both settings — this module runs inside a
  container whose clock is UTC, so a schedule read there would fire seven hours away from the operator's
  evening and nothing would say so. There is no fallback to UTC. The zone database is compiled into the
  binary.
- The setting `segment` names one segment of a controller that carries several. The module drives that
  segment and leaves the others alone: it reads the segment's run, colour, effect and name once at start,
  draws inside that run, and writes them all back when it stops. In this mode it writes no brightness and
  no power at all — both are controller-wide and would move every segment at once — and no body it sends
  names a second segment. `-1`, the default, drives the whole strip as before. On a controller that reports
  a matrix the setting is refused and the log says why, because a panel's body is two rectangles covering
  the whole of it.
- The module drives the light. It writes the decided colour and progress to the controller as one request
  carrying two segments — the lit part in the state's colour and the rest in the off colour — and writes
  nothing when the picture has not changed, so a state that is merely being re-read does not flicker.
- A frame that has stood unchanged for a minute is written again, so a controller that rebooted comes back
  to the printer's picture instead of staying in its own saved state. While the picture is moving the
  ordinary writes reset that minute and the repaint never fires, so it costs nothing on a print in
  progress.
- A controller that does not take a write is retried on a wait that doubles from a second to half a
  minute, rather than once a second, and a picture that changes during that wait is sent when the
  controller answers rather than attempted immediately. The log reports the first failure, each longer
  wait, and the recovery: five minutes of an unreachable light is six lines instead of three hundred.
- A finished job spells `FINISHED` across a matrix panel, in the finished green, for a minute, and then
  hands the light back to the steady picture. The letters are the module's own: a 5x7 font it carries,
  laid out as pixels and pushed over DDP. No controller effect is asked to draw anything. A strip is
  unchanged and keeps its solid green. The segment's name is cleared when the minute is up, so the word
  does not outlive the event on a controller that keeps a name through a write that omits it.
- `POST /preview-finished` shows that word now, for the same minute, so a person can look at what the
  light will do without waiting for a print to end. It answers `202` with the word, the controller and how
  long it holds, and refuses — with a registered code — when the light is a borrowed segment of somebody
  else's controller, a strip, or a panel too small for the word.
- `POST /preview-pattern` draws one diagnostic picture instead of the word — `solid`, `border` or
  `quarters` — so that one look at the panel separates the three faults a blank panel hides: a dead
  transport, a wrong LED map, and a panel upside down or mirrored. It goes out on the same writer, the
  same establishing body, the same once-a-second repeat over DDP and the same hand-back as the word. It
  answers `202` with the picture, the controller, the question the picture answers and how long it holds,
  and refuses — with a registered code — for a name it does not draw (`PREVIEW_PATTERN_UNKNOWN`, whose
  sentence lists the three) and for the three cases the word's route refuses.
- Both preview routes take `hold`, a whole number of seconds: absent it is the event's own 60, and above
  300 the request is refused (`PREVIEW_HOLD_OUT_OF_RANGE`) rather than clamped, because a hold quietly
  shortened is a look the caller was told he had. Three minutes is what the ladder needs — time to walk to
  the panel and read it.
- The setting `layout` arranges a panel: `{"bar": true, "bar_band": "bottom", "bar_rows": 12, "percent":
  true, "name": true, "remaining": false, "rotate_seconds": 15}`. That is the default and an instance that
  never writes the box runs on it. The bar takes a band at the top or the bottom, 1 to 48 rows thick,
  filled to the job's own fraction of the width; the percentage is drawn in digits at the largest scale the
  band allows and never larger than the word `FINISHED`; the job's name takes the other half of the
  rotation. A name longer than the panel holds — every Prusa file name — is upper-cased, has every
  character this module's font does not hold turned into a space, and is cut at the last whole word that
  fits, which is 21 characters at a 256-wide panel: `MK4IS_0.4n_0.2mm_PLA_MK4IS_1h52m.gcode` draws as
  `MK4IS 0.4N 0.2MM PLA`. It is not scrolled and not abbreviated. A key the module does not read, a band it
  does not know, a `bar_rows` outside 1 to 48, a rotation of no seconds, or `remaining: true` refuses the
  start with the field and the value in the sentence; a bar thicker than the panel it is drawn on is
  refused the same way rather than cropped. Every part can be switched off, and a layout with all three
  off draws nothing of its own: the panel takes the plain frame it had before, over JSON, which is the
  opt-out.
- `POST /preview-frame?percent=41&name=MK4IS&hold=120` draws that picture now, with the values given, so
  the composed layout can be looked at without a print. It goes through the same writer, the same
  establishing body, the same once-a-second repeat and the same hand-back as the other two previews, and it
  draws from the same function a printing panel draws from, so the two cannot drift. `percent` is required
  and is a whole number 0 to 100; `name` is optional; `hold` behaves as it does elsewhere. It answers `202`
  with the progress, the name as the panel will actually draw it, both halves of the rotation in order and
  the layout in force, and refuses with `PREVIEW_FRAME_INVALID` for a progress it cannot read.
- `GET /status` now carries `percent` — the job's progress in whole percent, or `-1` when there is no
  percentage the module may present as current — and `name`, the printer's own name for the job.
- `GET /wled-printer-status` answers one line and the principal the host authorized.
- The setting `message` sets the line that route answers with.
- The setting `bindings` carries the whole topology as one JSON list: one line per printer, each with its
  controller and the segment it is shown on. It wins over `controller_address`, `printer`, `brightness` and
  `segment` when it is written, and it is the setting that makes two printers on two controllers one
  install. A line that leaves `segment` out drives the whole controller; a line that names one borrows it
  and may carry no brightness. A list the module cannot run refuses the start, and the sentence names the
  line and the field, such as `bindings[1]: json: unknown field "controler"`.
- `GET /bindings` answers the set of bindings the module is running, in the operator's order, with each
  printer's name read from the host. `GET /bindings/{id}` answers one, `POST /bindings` adds one,
  `PUT /bindings/{id}` changes where one printer is shown, and `DELETE /bindings/{id}` stops showing it.
  Every write takes effect at once — the writer is stopped, a borrowed segment given back, and the watch
  started again on the new set — so no restart and no reinstall is needed. None of them save anything: the
  settings belong to the host, so a restart puts back what the settings say, and every answer says so with
  `"persisted": false`.
- `GET /printers` answers the host's printers with the binding that already shows each one, which is where
  a device id comes from: nobody types one. `GET /controllers` answers the same set grouped by controller,
  with the segments each gives up for it.
- **A settings tab that lists the bindings, and edits them.** The module now ships a browser half: one tab
  on its own page under Settings, Extensions, beside the settings it already had. It lists every printer
  with the light it is drawn on, the segment, and whether that light is answering; it adds a printer,
  changes where one is shown, and removes one, with the printers and controllers offered as the choices
  `GET /printers` and `GET /controllers` report rather than as ids typed in. It is additive: the settings
  are still the whole configuration, and a module with no bundle loaded — the bundle refused, its
  library range outside the app's — drives the light exactly as before. It writes through the same routes,
  so it saves nothing either, and the tab says so on every screen.
- The binding routes refuse with codes of their own — `BINDING_NOT_FOUND`, `BINDING_REFUSED`,
  `BINDING_BODY_INVALID`, `CONTROLLER_NOT_FOUND` and `PRINTERS_UNAVAILABLE` — and a refusal leaves the set
  that was running running.
- The install asks for `observe`, because the module now reads one printer as itself, and declares two
  outbound connections to the controller in `controller_address`, from this process: port 80, where the
  status colour and the progress are written, and port 4048, where the pixels of the finished word are
  sent over DDP.

### Changed

- **A printing panel now shows a bar, the percentage and the job's name.** Until now a printing job filled
  the whole panel green with a bar growing across it. It is now the composed picture the `layout` setting
  describes: a bar in a band at the bottom twelve rows thick, the digits of the progress, and the job's own
  name on the other half of a fifteen-second rotation — all in the state colour on the panel's own
  background. It goes out as pixels over DDP rather than as segment geometry, because text on this panel
  cannot be geometry, and it is pushed again once a second for as long as the print runs: 35 datagrams and
  about 50 kB a second, which is what a picture held in realtime costs. The controller is released — back
  to its own segments, with a read that proves it — when the print ends, when the reading goes stale, when
  the printer disconnects, or when the module cannot reach it. Every other picture is unchanged: idle,
  finished, stopped and an error are still the state colour filling the panel, over one JSON request, and a
  strip is untouched, because a strip has no second dimension to arrange anything in.
- **A finished light stays finished when the printer goes quiet.** Until now a printer that stopped
  reporting was painted as a light that had lost contact — dim red — whatever it had last said, so a
  finished print whose bed was still cooling moved a value every minute or two, went stale again 30 s
  later, and the light flapped between the finished green and the stale red all night. Silence now only
  downgrades a job that can still be in flight: `FINISHED` keeps its green and `STOPPED` its grey through
  a silence, and a print that is running, paused or waiting on a person still turns the light dim red.
  `GET /status` keeps telling the truth either way — `"stale": true` and the real `age_seconds` — and the
  log says a finished printer went stale once, rather than once per dip.
- **The `FINISHED` word reaches the panel.** It is sent as pixels over DDP — to the controller's port 4048
  — instead of as a per-LED array in a JSON state body, which this firmware accepted and drew by nothing.
  The word is pushed again once a second for the minute it holds, and the light goes back to the steady
  picture when that minute is up. Nothing else about the event changes: same word, same colour, same
  minute, and a preview still shows exactly what a finished print will.
- A print the printer has taken but has not yet moved shows the waiting yellow, not the printing green. At
  0 % progress the light is the same yellow an idle printer shows, and `GET /status` answers
  `"reason": "starting"` with the printer still reported as printing. A whole panel in green is what a
  finished job shows, and a print that had not started was being read as one. From the first lit pixel
  upwards the frame is unchanged: the fill is the printing green and its length is the progress.

### Not in this build

- **No text but the one word.** `FINISHED` is the only thing the module spells, and only on a matrix
  panel wide enough for it: there is no message setting, no clock, and nothing on a strip.
- **No animations.** No pulse, no fade, no movement: a state is one colour and a fill, and the one word
  that is drawn sits still.
- **No layout composer.** The arrangement is seven values — which parts are drawn, which end the bar is at,
  how thick it is, how long the rotation holds — and not a free arrangement of regions with something
  filling each. There is no editor for it: the box is JSON in the settings pane, it is one per instance and
  not one per binding, and the parts are fixed even though their sizes and positions are not.
- **No screen beyond the bindings tab.** The bundle is that one tab: no page of its own in the sidebar, no
  section on a printer's card, and no animation editor. The printer and the segment are still written by
  hand in `bindings` when nobody wants to open the tab, and that remains the only durable shape.
- **No saving through the API.** A binding changed through the routes lives until the process restarts.
  The durable shape is the `bindings` setting.
