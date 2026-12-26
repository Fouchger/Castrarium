package dotenv

import (
	"errors"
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

func TestWriteRejectsLineBreaks(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	for _, value := range []string{"a\nOTHER=1", "a\rOTHER=1", "a\x00"} {
		if err := Write(path, map[string]string{"KEY": value}); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("Write(%q) = %v", value, err)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("file was written")
	}
}

func TestWriteReadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	want := map[string]string{"A": `p'a ss#"w\d`, "B": "plain", "C": "'quoted'"}
	if err := Write(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}
