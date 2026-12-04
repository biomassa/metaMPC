package overrides

import (
	"os"
	"strings"
	"testing"
)

// The Bidoo patch in overrides.yml must come out of YAML byte for byte (tabs, the spaces of empty context lines), except CR.
func TestBidooPatchRoundTrip(t *testing.T) {
	want, err := os.ReadFile(os.Getenv("BIDOO_PATCH"))
	if err != nil {
		t.Skip("BIDOO_PATCH not set")
	}
	f, err := Load("../../overrides.yml")
	if err != nil {
		t.Fatal(err)
	}
	// YAML turns CR LF into LF (source.Patch applies with --ignore-whitespace)
	if got := f.For("bidoo").Patch; got != strings.ReplaceAll(string(want), "\r", "") {
		t.Fatalf("patch differs:\n%q\n%q", got, want)
	}
}
