package proc

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// Cancelling the context stops the command and the processes it started (its process group).
func TestCancelStopsGroup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := Command(ctx, "sh", "-c", "sleep 30 & echo $! ; sleep 30")
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 32)
	n, _ := out.Read(buf)
	child := string(buf[:n-1])
	t0 := time.Now()
	cancel()
	c.Wait()
	if d := time.Since(t0); d > 3*time.Second {
		t.Fatalf("stop took %v", d)
	}
	time.Sleep(200 * time.Millisecond)
	if exec.Command("kill", "-0", child).Run() == nil {
		exec.Command("kill", child).Run()
		t.Fatalf("child %s still runs", child)
	}
	if !Stopped(ctx) {
		t.Fatal("Stopped is false")
	}
}
