// Package mpc reaches the MPC over SSH (the system's ssh and scp, as root): metaMPC's kit.json, the installed packs,
// install, remove, and restart of the MPC app.
package mpc

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strings"

	"github.com/biomassa/metaMPC/tools/metapack/internal/proc"
)

const (
	PluginDir = "/storage/VST2 Plugins/blackdingus - VST - metaMPC"
	PacksDir  = "/storage/metaMPC/packs"
)

type MPC struct{ Host string }

var sshOpts = []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=8"}

func q(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Run runs a shell command on the MPC and returns its stdout.
func (m MPC) Run(cmd string) (string, error) {
	args := append(append([]string{}, sshOpts...), "root@"+m.Host, cmd)
	c := exec.Command("ssh", args...)
	var errb strings.Builder
	c.Stderr = &errb
	out, err := c.Output()
	if err != nil {
		return string(out), fmt.Errorf("ssh %s: %v: %s", m.Host, err, strings.TrimSpace(errb.String()))
	}
	return string(out), nil
}

// KitJSON returns the kit.json in metaMPC's plugin folder.
func (m MPC) KitJSON() ([]byte, error) {
	out, err := m.Run("cat " + q(PluginDir+"/kit.json"))
	return []byte(out), err
}

// Pack is an installed pack: its folder name and its pack.json fields.
type Pack struct {
	Folder           string   `json:"-"`
	Slug             string   `json:"slug"`
	Version          string   `json:"version"`
	PackABI          int      `json:"pack_abi"`
	MetaModuleCommit string   `json:"metamodule_commit"`
	Built            string   `json:"built"`
	Modules          []string `json:"modules"`
	Source           struct {
		Repo   string `json:"repo"`
		Commit string `json:"commit"`
	} `json:"source"`
	Err string `json:"-"` // pack.json missing or unreadable
}

// Packs lists the installed packs.
func (m MPC) Packs() ([]Pack, error) {
	const sep = "@@metapack@@"
	out, err := m.Run(fmt.Sprintf(`cd %s 2>/dev/null || exit 0; for d in */; do echo "%s${d%%/}"; cat "$d/pack.json" 2>/dev/null; done`, q(PacksDir), sep))
	if err != nil {
		return nil, err
	}
	var packs []Pack
	for _, part := range strings.Split(out, sep)[1:] {
		name, body, _ := strings.Cut(part, "\n")
		p := Pack{}
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			p.Err = "pack.json missing or unreadable"
		}
		p.Folder = name
		packs = append(packs, p)
	}
	sort.Slice(packs, func(i, j int) bool { return strings.ToLower(packs[i].Folder) < strings.ToLower(packs[j].Folder) })
	return packs, nil
}

// Install copies the local pack folder to PacksDir/<name>: first to a temporary folder, then moved into place, so a
// broken copy never replaces a working pack.
func (m MPC) Install(local, name string) error { return m.InstallCtx(nil, local, name) }

// InstallCtx is Install that stops the copy when ctx is cancelled: the temporary folder is deleted and the installed
// pack stays as it was. Once the copy is complete, the move into place is not stopped.
func (m MPC) InstallCtx(ctx context.Context, local, name string) error {
	tmp := PacksDir + "/.metapack-" + name
	dst := PacksDir + "/" + name
	if _, err := m.Run("mkdir -p " + q(PacksDir) + " && rm -rf " + q(tmp)); err != nil {
		return err
	}
	// scp (SFTP mode in current OpenSSH) does not pass the path through the remote shell: no quoting. The pack
	// name is a brand slug; refuse anything that could be read as more than one path.
	if strings.ContainsAny(name, " '\"\\/$`*?") {
		return fmt.Errorf("bad pack name %q", name)
	}
	args := append(append([]string{"-r", "-q"}, sshOpts...), local, "root@"+m.Host+":"+tmp)
	if out, err := proc.Command(ctx, "scp", args...).CombinedOutput(); err != nil {
		m.Run("rm -rf " + q(tmp))
		if proc.Stopped(ctx) {
			return ctx.Err()
		}
		return fmt.Errorf("scp: %v: %s", err, strings.TrimSpace(string(out)))
	}
	_, err := m.Run("rm -rf " + q(dst) + " && mv " + q(tmp) + " " + q(dst) + " && sync")
	return err
}

// Remove deletes an installed pack.
func (m MPC) Remove(name string) error {
	if name == "" || strings.ContainsAny(name, "/") || name == "." || name == ".." {
		return fmt.Errorf("bad pack name %q", name)
	}
	_, err := m.Run("rm -rf " + q(path.Join(PacksDir, name)) + " && sync")
	return err
}

// Restart restarts the MPC app (unsaved work on the MPC is lost) and waits until it runs again.
func (m MPC) Restart() error {
	_, err := m.Run("systemctl restart acvs; i=0; while [ $i -lt 60 ]; do [ \"$(systemctl is-active acvs)\" = active ] && exit 0; i=$((i+1)); sleep 1; done; exit 1")
	return err
}

// State is what Probe found.
type State int

const (
	NoAnswer  State = iota // ssh failed
	NoMetaMPC              // metaMPC's plugin folder is missing
	TooOld                 // metaMPC has no kit.json
	Ready                  // kit.json read
)

// Probe checks the MPC: does it answer, is metaMPC there, and its kit.json.
func (m MPC) Probe() (State, []byte, error) {
	d := q(PluginDir)
	out, err := m.Run(fmt.Sprintf(`if [ ! -d %s ]; then echo @@nometampc; elif [ ! -f %s/kit.json ]; then echo @@nokit; else cat %s/kit.json; fi`, d, d, d))
	if err != nil {
		return NoAnswer, nil, err
	}
	switch strings.TrimSpace(out) {
	case "@@nometampc":
		return NoMetaMPC, nil, nil
	case "@@nokit":
		return TooOld, nil, nil
	}
	return Ready, []byte(out), nil
}
