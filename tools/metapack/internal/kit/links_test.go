package kit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSDKLinks(t *testing.T) {
	kd := t.TempDir()
	for _, n := range []string{"rack-interface/dep/include/simde", "core-interface", "cpputil"} {
		os.MkdirAll(filepath.Join(kd, "metamodule-plugin-sdk", n), 0o755)
	}
	for i := 0; i < 2; i++ { // a second call changes nothing
		if err := SDKLinks(kd); err != nil {
			t.Fatal(err)
		}
	}
	if st, err := os.Stat(filepath.Join(kd, "rack-interface", "dep", "include", "simde")); err != nil || !st.IsDir() {
		t.Fatal("rack-interface/dep/include/simde not reachable from the kit's top folder")
	}
	for _, n := range []string{"core-interface", "cpputil"} {
		if l, _ := os.Readlink(filepath.Join(kd, n)); l != filepath.Join("metamodule-plugin-sdk", n) {
			t.Fatalf("%s -> %q", n, l)
		}
	}
}
