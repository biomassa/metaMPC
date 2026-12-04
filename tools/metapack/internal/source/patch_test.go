package source

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

// A CR LF source takes an LF diff; a kept, already patched checkout is patched again from the committed files; a
// diff that does not fit returns false.
func TestPatch(t *testing.T) {
	d := t.TempDir()
	git(t, d, "init", "-q")
	f := filepath.Join(d, "a.cpp")
	os.WriteFile(f, []byte("one\r\n\tstring::f(x);\r\nthree\r\n"), 0o644)
	git(t, d, "add", ".")
	git(t, d, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x")
	os.WriteFile(filepath.Join(d, ".metapack-done"), []byte("v1\n"), 0o644)
	diff := "--- a/a.cpp\n+++ b/a.cpp\n@@ -1,3 +1,3 @@\n one\n-\tstring::f(x);\n+\track::string::f(x);\n three\n"
	for run := 0; run < 2; run++ {
		ok, err := Patch(nil, d, diff, nil)
		if err != nil || !ok {
			t.Fatalf("run %d: ok %v err %v", run, ok, err)
		}
		b, _ := os.ReadFile(f)
		if string(b) != "one\r\n\track::string::f(x);\nthree\r\n" {
			t.Fatalf("run %d: %q", run, b)
		}
	}
	// a diff into a submodule; patched twice (the second run starts from the submodule's committed files)
	sub := t.TempDir()
	git(t, sub, "init", "-q")
	os.WriteFile(filepath.Join(sub, "s.cpp"), []byte("float tanpif(float);\n"), 0o644)
	git(t, sub, "add", ".")
	git(t, sub, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "s")
	git(t, d, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "S")
	git(t, d, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "sub")
	sdiff := "--- a/S/s.cpp\n+++ b/S/s.cpp\n@@ -1 +1 @@\n-float tanpif(float);\n+float krt_tanpif(float);\n"
	for run := 0; run < 2; run++ {
		if ok, err := Patch(nil, d, sdiff, nil); err != nil || !ok {
			t.Fatalf("submodule run %d: ok %v err %v", run, ok, err)
		}
		if b, _ := os.ReadFile(filepath.Join(d, "S", "s.cpp")); string(b) != "float krt_tanpif(float);\n" {
			t.Fatalf("submodule run %d: %q", run, b)
		}
	}
	if _, err := os.Stat(filepath.Join(d, ".metapack-done")); err != nil {
		t.Fatal("untracked .metapack-done was removed")
	}
	ok, err := Patch(nil, d, "--- a/a.cpp\n+++ b/a.cpp\n@@ -1,1 +1,1 @@\n-nothing\n+else\n", nil)
	if ok || err != nil {
		t.Fatalf("a diff that does not fit: ok %v err %v", ok, err)
	}
}
