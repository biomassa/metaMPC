package vcvplugin

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestEnsure builds ../../../../vcv with the real Rack SDK (downloaded into a temporary cache). It needs the network,
// make and a C++ compiler, so it runs only with METAPACK_VCV_E2E=1.
func TestEnsure(t *testing.T) {
	if os.Getenv("METAPACK_VCV_E2E") == "" {
		t.Skip("set METAPACK_VCV_E2E=1 to build the VCV plugin")
	}
	src, _ := filepath.Abs("../../../../vcv")
	base := t.TempDir()
	sdks, out := filepath.Join(base, "racksdk"), filepath.Join(base, "vcv")
	logf := filepath.Join(base, "vcv.log")
	t0 := time.Now()
	plug, err := Ensure(src, "testcommit", sdks, out, logf, 0, func(s string) { t.Log(s) })
	if err != nil {
		b, _ := os.ReadFile(logf)
		t.Fatalf("%v\n%s", err, b)
	}
	t.Logf("first build: %v", time.Since(t0))
	for _, n := range []string{"plugin.json", libName(), "res/DirectCV.svg", stamp} {
		if _, err := os.Stat(filepath.Join(plug, n)); err != nil {
			t.Fatalf("missing %s", n)
		}
	}
	st, _ := os.Stat(filepath.Join(plug, libName()))
	t1 := time.Now()
	if _, err := Ensure(src, "testcommit", sdks, out, logf, 0, nil); err != nil {
		t.Fatal(err)
	}
	st2, _ := os.Stat(filepath.Join(plug, libName()))
	if !st.ModTime().Equal(st2.ModTime()) {
		t.Fatal("built again for the same commit")
	}
	t.Logf("second call: %v (no build)", time.Since(t1))
	if os.Getenv("METAPACK_VCV_KEEP") != "" {
		dst := os.Getenv("METAPACK_VCV_KEEP")
		os.RemoveAll(dst)
		if err := copyTree(plug, dst); err != nil {
			t.Fatal(err)
		}
	}
}

// TestForMPCKeepsLast: after a failed build, ForMPC returns the error and the last plugin that was built (offline: a
// cached build, a fake SDK and a broken source in a temporary cache).
func TestForMPCKeepsLast(t *testing.T) {
	if Platform() == "" {
		t.Skip("no Rack SDK for this computer")
	}
	c := t.TempDir()
	t.Setenv("METAPACK_CACHE", c)
	put := func(p, s string) {
		t.Helper()
		p = filepath.Join(c, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// "good": built before (the stamp agrees), so no build
	put("vcvsrc/good/vcv/plugin.json", `{"slug":"metaMPC","version":"2.0.0"}`)
	good := filepath.Join(c, "vcv", "good", "metaMPC")
	put("vcv/good/metaMPC/plugin.json", "{}")
	put("vcv/good/metaMPC/"+libName(), "x")
	put("vcv/good/metaMPC/"+stamp, "good "+SDKVersion+"-"+Platform()+"\n")
	// "bad": the source has no slug, so the build stops
	put("vcvsrc/bad/vcv/plugin.json", `{}`)
	put("racksdk/"+SDKVersion+"-"+Platform()+"/Rack-SDK/plugin.mk", "")

	if _, err := ForMPC("bad", "", nil); err == nil {
		t.Fatal("bad: no error")
	} else if dir, _ := ForMPC("bad", "", nil); dir != "" {
		t.Fatalf("bad before any good build: %q, want \"\"", dir)
	}
	if dir, err := ForMPC("good", "", nil); err != nil || dir != good {
		t.Fatalf("good: %q %v", dir, err)
	}
	dir, err := ForMPC("bad", "", nil)
	if err == nil || dir != good {
		t.Fatalf("bad after good: %q %v, want %q and an error", dir, err, good)
	}
	// no commit from the MPC: the last plugin that was built, with a note in the log
	var said []string
	if dir, err := ForMPC("", "", func(m string) { said = append(said, m) }); err != nil || dir != good || len(said) == 0 {
		t.Fatalf("no commit: %q %v %q, want %q and a log line", dir, err, said, good)
	}
	os.Remove(filepath.Join(good, libName()))
	if dir, _ := ForMPC("bad", "", nil); dir != "" {
		t.Fatalf("an incomplete last build is used: %q", dir)
	}
	if dir, err := ForMPC("", "", nil); dir != "" || err != nil {
		t.Fatalf("no commit: %q %v", dir, err)
	}
}
