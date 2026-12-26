package dotenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A line too long for the scanner makes the read fail; the file must survive.
func TestWriteLeavesFileAloneWhenItCannotBeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	original := "KEEP=1\nLONG=" + strings.Repeat("x", 100_000) + "\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, map[string]string{"NEW": "2"}); err == nil {
		t.Fatal("expected an error")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != original {
		t.Fatalf("file was changed (err %v)", err)
	}
}
