// Package proc runs external commands that a user can stop: each command runs in its own process group, and when its
// context is cancelled the whole group gets SIGTERM (then SIGKILL after 5 s), so Ninja's compiler jobs stop too.
package proc

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// Command is exec.CommandContext with group-wide cancellation. A nil ctx never cancels.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	if ctx == nil {
		ctx = context.Background()
	}
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if c.Process == nil {
			return nil
		}
		return syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
	}
	c.WaitDelay = 5 * time.Second
	return c
}

// Stopped says if err came from a cancelled ctx.
func Stopped(ctx context.Context) bool { return ctx != nil && ctx.Err() != nil }
