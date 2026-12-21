# metapack

metapack builds MetaModule plugin brands as brand packs for metaMPC, and installs them on the MPC. A brand pack gives metaMPC the modules of one brand that is not built in. metaMPC loads a pack from `/storage/metaMPC/packs/<Brand>/` when a patch uses one of its modules.

metapack runs on macOS and Linux (arm64 and x86_64). It is a full-screen program in the terminal.

metapack is tested on macOS. It is not tested on Linux yet.

## What metapack does

- It reads the MetaModule plugin catalogue (`metamodule.info`) and shows each brand: installed, update, built in, cannot build.
- It gets the source of a brand from its git repository, at the version in the catalogue.
- It builds the brand for the MPC (aarch64) with Zig and the brand-pack kit of the metaMPC that is on the MPC. The kit must agree with metaMPC (the pack ABI). metapack gets the correct kit itself.
- It copies the pack to the MPC, removes packs, and restarts the MPC app if you agree.
- Without an MPC it builds offline, and installs the packs when the MPC is connected again.
- `metapack rack` starts VCV Rack with a profile that has only the brands that metaMPC can play (the built-in brands and the installed packs). It also builds the metaMPC VCV plugin (the Direct CV module) and adds it to the profile.

## Requirements

### On the MPC

- An MPC Gen2 (MPC One G2, MPC Live III, MPC XL, MPC Key 37 G2) with MPC OS 3.11.0.12.
- metaMPC installed, a version with brand packs (it has `kit.json`).
- The MPC on the same network as the computer.
- Developer mode on. Developer mode starts the MPC's SSH server: Preferences → Info, tap the version value 3 times, the serial number value 2 times, the firmware version 1 time.
- metapack logs in as `root` with your computer's `ssh` and `scp`, and it does not ask for a password. Test it: `ssh root@<MPC address> true` must finish with no question.

### On the computer

| Tool | Why |
|---|---|
| Go 1.21 or later | To build metapack. Go 1.21 and later get the Go version that metapack needs (1.24.2) by themselves. |
| git | Gets the brand sources. |
| CMake and Ninja | Build the brands. |
| ssh, scp, tar (OpenSSH) | Copy the packs to the MPC. |
| make and a C++ compiler (`c++`) | Build the metaMPC VCV plugin for `metapack rack`. |
| Internet connection | The catalogue, the overrides file, the kit, the brand sources, Zig and the VCV Rack SDK. |

You do not install Zig. metapack downloads the Zig version that the kit names (about 54 MB) into its cache at the first build, and checks it with the SHA-256 from ziglang.org.

You do not install the VCV Rack SDK. At the first `metapack rack`, metapack downloads Rack SDK 2.6.6 (about 9 MB) into its cache and checks it with SHA-256. Rack SDKs exist only for macOS (arm64, x86_64) and Linux x86_64. On Linux arm64, `metapack rack` cannot build the plugin.

No GitHub account or token is necessary. If `GITHUB_TOKEN` is set, or `gh auth login` was done, metapack uses that token for the downloads from GitHub.

## Install the tools

### macOS

1. Install the Xcode command line tools (they include git): `xcode-select --install`
2. Install Homebrew (brew.sh) if you do not have it.
3. `brew install go cmake ninja`

ssh, scp and tar are part of macOS. The Xcode command line tools also include make and the C++ compiler.

### Linux

Debian, Ubuntu:

    sudo apt install golang git cmake ninja-build openssh-client tar make g++

Fedora:

    sudo dnf install golang git cmake ninja-build openssh-clients tar make gcc-c++

Arch:

    sudo pacman -S go git cmake ninja openssh tar make gcc

If your distribution has a Go older than 1.21, install Go from go.dev/dl.

## Build metapack

    git clone https://github.com/biomassa/metaMPC.git
    cd metaMPC/tools/metapack
    go build -o metapack .

This makes the program `metapack` in this folder. Move it to a folder in your PATH if you want, for example `~/.local/bin` or `/usr/local/bin`.

## Check the setup

    ./metapack doctor --mpc <MPC address>

`doctor` checks git, cmake, ninja, ssh, scp, tar, make, c++, the cache folder, the token, the MPC and Zig. Each line shows `ok`, `FAIL` or `note`. A `note` for Zig is normal before the first build.

## Use

    ./metapack

1. metapack looks for the MPC at the last address, then at `mpc-one.local`. If the MPC does not answer, type its address, or push esc to work offline.
2. Move with ↑↓. Push space to mark a brand to install, update or remove. `u` marks all updates.
3. Push enter to apply. metapack shows the list of changes first.
4. After the changes, metapack asks if it can restart the MPC app. metaMPC sees new packs only after a restart. Unsaved work on the MPC is lost.

Push `?` for all keys.

### Commands

| Command | What it does |
|---|---|
| `metapack [--mpc HOST] [--kit DIR] [--overrides FILE] [-j N]` | The full-screen program. |
| `metapack build <brand> [--mpc HOST] [--kit DIR] [--overrides FILE] [--out DIR] [-j N]` | Builds one brand, without the full-screen program (for scripts). |
| `metapack doctor [--mpc HOST]` | Checks the setup. |
| `metapack rack` | Updates the metaMPC profile of VCV Rack and starts Rack with it. |

- `--mpc`: the MPC address. Default: the last address.
- `--kit`: a kit folder (for example `kit/` of this repository). Default: the kit of the metaMPC on the MPC.
- `--overrides`: a local overrides file. Default: `overrides.yml` from this repository on GitHub.
- `--out`: the folder for the built pack. Default: the cache.
- `-j`: the number of parallel compile jobs.

## VCV Rack profile

`metapack rack` keeps a separate VCV Rack 2 user folder (the profile) with only the brands that metaMPC can play. A patch that you make there plays on metaMPC. Your normal VCV Rack folder does not change. metapack copies its settings once, without your VCV login.

The profile also has the VCV plugin "metaMPC" with the Direct CV module. metapack builds it from the metaMPC source at the version that is on the MPC, so the module always agrees with it. If the build fails, or if the MPC reports no metaMPC commit, the profile keeps the plugin that metapack built last. The status line tells why.

| | macOS | Linux |
|---|---|---|
| Profile (proposed) | `~/Library/Application Support/Rack2-metaMPC` | `~/.Rack2-metaMPC` |
| VCV Rack user folder | found by metapack (`~/Library/Application Support/Rack2`) | type its path |
| VCV Rack program | found by metapack (`/Applications/VCV Rack 2 Free.app` or `Pro.app`) | type its path |

metapack asks for the profile folder at a start. To start Rack with the profile yourself: `open -n -a "VCV Rack 2 Free.app" --args -u <profile>` (macOS) or `<Rack program> -u <profile>` (Linux).

## Files

metapack keeps all its files in one cache folder:

- macOS: `~/Library/Caches/metapack`
- Linux: `~/.cache/metapack` (or `$XDG_CACHE_HOME/metapack`)

Set `METAPACK_CACHE` to use a different folder. The cache has the catalogue, Zig, the kits, the brand sources, the build folders, the built packs, the Rack SDK (`racksdk/`), the metaMPC VCV plugin source and build (`vcvsrc/`, `vcv/`), the logs (the VCV plugin build log is `logs/vcv-metaMPC.log`) and `config.json` (the last MPC address, the hidden brands, the VCV Rack paths). The clean screen (`c`) removes parts of it.

On the MPC, the packs are in `/storage/metaMPC/packs/`. metaMPC writes `/storage/metaMPC/packs/packs.log` at each start of the MPC app.

## The overrides file

Some brands need help to build: a fixed commit, CMake flags, a source patch, or a subfolder. Some cannot be built. `overrides.yml` in this folder has these entries. metapack downloads it from this repository at each start, so a fix reaches all users without a new metapack.

## Problems

- **The MPC does not answer:** check that developer mode is on and that `ssh root@<MPC address> true` works. The MPC's address can change (DHCP). `mpc-one.local` works on most networks.
- **A brand does not build:** the error popup shows the lines with `error:` and the path of the full log.
- **`does not fit`:** the pack was built for a different metaMPC (pack ABI). Rebuild it. metapack offers this at the start.
- **metaMPC does not see a new pack:** restart the MPC app.
- **The metaMPC VCV plugin was not built:** the message gives the reason. The full log is `logs/vcv-metaMPC.log` in the cache.
