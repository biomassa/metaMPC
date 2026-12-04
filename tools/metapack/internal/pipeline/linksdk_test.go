package pipeline

import (
	"os"
	"path/filepath"
	"testing"
)

// missing or empty metamodule-plugin-sdk: linked to the kit; a link to an older kit: changed; a full folder: kept.
func TestLinkSDK(t *testing.T) {
	kit, kit2 := t.TempDir(), t.TempDir()
	for _, setup := range []func(p string){
		func(p string) {},
		func(p string) { os.Mkdir(p, 0o755) },
		func(p string) { os.Symlink(kit2, p) },
	} {
		root := t.TempDir()
		p := filepath.Join(root, "metamodule-plugin-sdk")
		setup(p)
		if err := linkSDK(root, kit); err != nil {
			t.Fatal(err)
		}
		if l, _ := os.Readlink(p); l != kit {
			t.Fatalf("link %q", l)
		}
	}
	root := t.TempDir()
	p := filepath.Join(root, "metamodule-plugin-sdk")
	os.MkdirAll(p, 0o755)
	os.WriteFile(filepath.Join(p, "plugin.cmake"), nil, 0o644)
	if err := linkSDK(root, kit); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(p); fi.Mode()&os.ModeSymlink != 0 {
		t.Fatal("the brand's own SDK folder was replaced")
	}
}
