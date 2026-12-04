# metapack texts (draft for review)

All texts that metapack shows. Edit any line. Placeholders are in `{braces}`. Nothing is built until you approve this file.

## 1. Main screen

### Header line

| Case | Text |
|---|---|
| Connected | `metapack   MPC {address}   metaMPC {version}   pack ABI {abi}` |
| Offline | `metapack   OFFLINE   kit of metaMPC {version} (last seen)` |
| Offline, no kit seen yet | `metapack   OFFLINE   no kit: connect to the MPC once` |
| Connected, the catalogue has a built-in brand newer than metaMPC's (version or module count), added in yellow | `Newer in the MetaModule: {brand} {version}, .... metaMPC needs an update.` |

### List columns

`Brand` · `Installed` · `Catalogue` · `State`

### Row states

| Case | State text | Colour |
|---|---|---|
| Not installed | *(empty)* | normal |
| Installed, same version as the catalogue | `installed` | green |
| Installed, newer version in the catalogue | `update {installed} → {catalogue}` | yellow |
| Installed, does not fit the metaMPC on the MPC | `does not fit` | red |
| Installed folder with no readable pack.json | `damaged` | red |
| Installed, not in the catalogue | `not in catalogue` | normal |
| Built offline, not yet copied | `built, not installed` | yellow |
| Last build failed | `build failed` | red |
| Last copy to the MPC failed | `install failed` | red |
| No source code (overrides file) | `cannot build` | grey |
| Marked to install | `→ install` | bold |
| Marked to update | `→ update` | bold |
| Marked to remove | `→ remove` | bold |
| Hidden (only when hidden brands are shown) | `hidden` | grey |
| Built into metaMPC (cannot be marked; Installed column: metaMPC's version, or `-`) | `built in` | grey |

### Details panel

```
{name}  {catalogue version}
{description}
Modules     {count}
Licence     {licence}
Author      {author}
Source      {repo} at {tag}
Installed   {version}, built {date}        (or: Not installed)
Built from  {source commit, 7 characters}  (only when installed)
```

For a brand that metapack cannot build, the last line is: `Cannot build: {reason from the overrides file}`

For a brand built into metaMPC, the Source and Installed lines are replaced by: `Built into metaMPC: {version}, {n} modules` (without `{version},` where metaMPC has no version for it; only `Built into metaMPC` when offline).

### Footer

`↑↓ move  space mark  enter apply  u updates  / filter  h hide  H hidden  c clean  r reconnect  ? help  q quit`

### Filter line

`Filter: {text}` · No match: `No brand matches "{text}".`

### Status messages (one line above the footer, for 5 s)

| Case | Text |
|---|---|
| Space on a brand that cannot build | `{brand} cannot be built: {reason}.` |
| Space on a built-in brand | `{brand} is built into metaMPC.` |
| `u` with no updates | `All installed packs are up to date.` |
| `u` with updates | `{n} update(s) marked.` |
| `h` | `{brand} is hidden. Press H to show hidden brands.` |
| `h` on a hidden brand | `{brand} is not hidden now.` |
| Enter with nothing marked | `Nothing is marked. Press space to mark a brand.` |
| `r`, MPC found | `Connected to the MPC at {address}.` |
| `r`, MPC not found | `The MPC does not answer at {address}.` |

## 2. Start

| Case | Text |
|---|---|
| Looking for the MPC | `Looking for the MPC at {address} ...` |
| Downloading the catalogue | `Getting the MetaModule catalogue ...` |
| Catalogue download failed, old copy used | `The catalogue cannot be downloaded. metapack uses the copy from {date}.` |
| No catalogue at all | `The catalogue cannot be downloaded, and there is no earlier copy. Check the internet connection.` |
| Overrides download failed, old copy used | `The overrides file cannot be downloaded. metapack uses the copy from {date}.` |
| No GitHub token | `No GitHub token. Set GITHUB_TOKEN, or run "gh auth login".` |
| metaMPC on the MPC has no kit.json | `The metaMPC on the MPC is too old for packs. Install metaMPC {min version} or later.` |
| metaMPC not installed on the MPC | `metaMPC is not installed on the MPC.` |

> Open: `{min version}` is the first metaMPC release with packs. Its version number is not decided yet.

### MPC address question

```
The MPC does not answer at {last address} or at mpc-one.local.
Type the MPC's address.

Address: {field}

enter connect   esc work offline
```

### Pack ABI popup

```
These packs do not fit the metaMPC on the MPC:
  {brand}  (pack ABI {n}, metaMPC needs {m})
  ...
metaMPC does not load them. Rebuild and install them again?

enter rebuild all   esc not now
```

## 3. Apply

### Confirmation

```
Apply these changes?
  Install  {brand} {version}
  Update   {brand} {old} → {new}
  Remove   {brand}

enter apply   esc cancel
```

Offline, instead of the first line: `The MPC is not connected. metapack builds the packs now and installs them when the MPC is connected.`

### Progress screen

| Case | Text |
|---|---|
| Waiting | `{brand}   waiting` |
| Getting the source | `{brand}   getting the source` |
| Getting Zig (first time) | `{brand}   getting Zig {version} (about 54 MB)` |
| Building | `{brand}   building  [{bar}]  {n}/{total}` and, under it, the file being compiled |
| Copying | `{brand}   copying to the MPC` |
| Removing | `{brand}   removing from the MPC` |
| Done (install, update) | `{brand}   installed` |
| Done (remove) | `{brand}   removed` |
| Done offline | `{brand}   built, not installed` |
| Failed | `{brand}   failed` |
| Source from the default branch | `{brand}   note: tag {tag} not found, built from the default branch` |

### Build error popup

```
{brand} did not build.
{lines with "error:"}
Full log: {path}

enter continue
```

When the output has no line with `error:`: `The build stopped. See the full log: {path}`

### Copy or removal error popup

```
{brand} was not installed.      (or: {brand} was not removed.)
{error from ssh or scp}

enter continue
```

A failed removal does not change the row state.

### Restart question (after applying, when something changed on the MPC)

```
Restart the MPC app now?
metaMPC sees the new packs after a restart.
Unsaved work on the MPC is lost.

enter restart   esc not now
```

After `esc`: status message `Restart the MPC app to use the new packs.`

| Case | Text |
|---|---|
| Restarting | `Restarting the MPC app ...` |
| Restarted | `The MPC app runs again.` |
| Restart failed | `The MPC app did not start again in 60 s. Check the MPC.` |

### Remove confirmation (one pack, from the confirmation list above)

Covered by the confirmation in this section: `Remove  {brand}`.

## 4. Clean screen

```
Clean the cache ({path})
  [ ] Sources        {size}
  [ ] Build folders  {size}
  [ ] Built packs    {size}   (installs from these need no new build)
  [ ] Zig            {size}   (metapack gets it again for the next build)
  [ ] Logs           {size}

space select   enter delete selected   esc back
```

After delete: `{size} deleted.`

After each successful install, the source and build folder of that brand are deleted automatically.

## 5. Help screen (`?`)

```
metapack builds MetaModule brands as packs for metaMPC and installs them on the MPC.

Mark brands with space, then press enter. metapack builds each pack from the brand's
source code and copies it to /storage/metaMPC/packs on the MPC.

↑↓ PgUp PgDn   move
space          mark or unmark (install, update or remove)
enter          apply the marked changes
u              mark all updates
/              filter the list (esc clears)
h              hide or unhide the brand
H              show or hide the hidden brands
c              clean the cache
r              connect to the MPC again
?              this help
q              quit

esc back
```

## 6. Quit

With marked brands: `{n} brand(s) are marked. Quit anyway?   enter quit   esc back`

## 7. CLI (`metapack build`, `metapack doctor`)

These are the texts of the current CLI. They change to match the texts above, unless you edit them here.

| Case | Text |
|---|---|
| Usage | `usage: metapack build <brand> [--kit DIR] [--mpc HOST] [--overrides FILE] [--out DIR] [-j N]` / `metapack doctor [--mpc HOST]` |
| MPC read | `MPC {address}: metaMPC {version} ({commit}), pack ABI {n}` |
| MPC not reached | `MPC {address} not reached ({error})` |
| Last kit used | `using the kit of the last MPC seen: metaMPC {commit}` |
| No kit | `no kit: give --kit, or --mpc with metaMPC installed on the MPC` |
| Not in catalogue | `{brand} is not in the MetaModule catalogue ({url})` |
| Excluded | `{brand} cannot be built: {reason}` |
| Source | `source {repo} at {tag}` |
| Default branch | `note: built from the default branch, not {tag}` |
| Building | `building {brand} (log: {path})` |
| Done | `pack: {path}` |
| doctor lines | `ok    {item}  {detail}` / `FAIL  {item}  {error}` / `note  zig  Zig {version} is not downloaded yet (the first build does it)` |

## 8. Overrides file reasons

The reason text of the 5 brands with no source: `no source code`.

## 9. Cancel, VCV Rack profile


### Cancel (esc while applying)

```
Stop applying?
{brand} is {building | copying to the MPC | being removed} now.

f    finish {brand}, then stop
s    stop now
esc  go on
```

- `s` while building: the build stops, nothing is copied. While copying: the copy stops, the pack on the MPC stays as it was. While removing: metapack waits for the removal, then stops (a removal cannot stop half-way).
- Progress line of a stopped brand: `{brand}   stopped`
- Status message after the stop: `Stopped. {n} brand(s) are still marked.`
- Footer of the progress screen: `esc stop`

### VCV Rack profile: first use

Asked at the first start, and again on `v` until it is set:

```
Folder for the metaMPC profile of VCV Rack:
metapack puts in it only the brands that metaMPC has.

Folder: {field}

enter use this folder   esc not now
```

Prefilled with: `~/Library/Application Support/Rack2-metaMPC`

When metapack cannot find VCV Rack's own user folder or the Rack app (asked the same way, then remembered):

| Case | Text |
|---|---|
| No main user folder | `VCV Rack's user folder is not found. Type its path.` |
| No Rack app | `VCV Rack is not found. Type the path of the Rack app.` |

### VCV Rack profile: sync and start

| Case | Text |
|---|---|
| Sync changed the profile (status message) | `VCV profile: {n} added, {m} removed.` |
| Sync failed (status message) | `The VCV profile was not updated: {error}` |
| `v` | `Starting VCV Rack with the metaMPC profile ...` |
| Rack did not start | `VCV Rack did not start: {error}` |
| `v` before a profile folder is set | the first-use question above |

### Rows and details

| Case | State text | Colour |
|---|---|---|
| Brand on metaMPC, not in the main VCV Rack profile | `installed, not in VCV` | `installed,` green, the rest amber |
| VCV Rack has a different version than the pack | `installed, VCV {version}` | `installed,` green, the rest amber |

These show only when the row has no other state (they replace `installed`). The State column is 28 characters wide.

Details panel, new line: `VCV Rack    {version}` or `VCV Rack    not installed`

### Footer and help

Footer: `↑↓ move  space mark  enter apply  u updates  / filter  h hide  H hidden  v rack  c clean  r reconnect  ? help  q quit`

Help screen, new lines:

```
v              start VCV Rack with the metaMPC profile

The metaMPC profile has only the brands that metaMPC has: {folder}
Start it yourself:  open -n -a "{Rack app}" --args -u "{folder}"
```

### CLI

| Case | Text |
|---|---|
| Usage line added | `metapack rack` |
| `metapack rack` | `VCV profile: {folder} ({n} brands)` then Rack starts |
| No profile folder set | `no VCV profile folder: start metapack once and set it` |

## 10. Source patches (overrides.yml `patch`)

| Case | Text |
|---|---|
| Details panel, brands with a patch | `Patched     yes` |
| Progress state while it applies (TUI and CLI) | `patching the source` |
| The patch does not fit (amber note in the progress popup; CLI line); the build goes on without it | `note: the patch does not fit this source, built without it` |
| overrides.yml header | `#   patch: \|             a unified diff (git diff), applied to the source before the build` |
| overrides.yml, Bidoo notes | `BISTROT.cpp: "string" is ambiguous (rack::string and std::string) with libc++` |

## 11. Restart key

- Key `R` (main screen): the restart popup, the same as after an install (`Restart the MPC app now?` ...). `esc` there sets no status message (the message `Restart the MPC app to use the new packs.` stays for the popup after an install).
- Not connected (status): `The MPC is not connected.`
- Footer: `↑↓ move  space mark  enter apply  u updates  / filter  h hide  H hidden  v rack  c clean  r reconnect  R restart  ? help  q quit`
- Help line: `R              restart the MPC app`
- Results (as before): `The MPC app runs again.` / `The MPC app did not start again in 60 s. Check the MPC.`
