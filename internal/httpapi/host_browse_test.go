package httpapi

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestListHostDirectory(t *testing.T) {
	old := hostFSRoot
	hostFSRoot = t.TempDir()
	defer func() { hostFSRoot = old }()

	if _, err := listHostDirectory(""); !errors.Is(err, errHostNotMounted) {
		t.Fatalf("nothing mounted: %v", err)
	}

	for _, dir := range []string{"mnt/disk/movies", "mnt/.hidden", "etc/secret"} {
		if err := os.MkdirAll(filepath.Join(hostFSRoot, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(hostFSRoot, "etc"), filepath.Join(hostFSRoot, "mnt/escape")); err != nil {
		t.Fatal(err)
	}

	top, err := listHostDirectory("")
	if err != nil || top.Path != "/" || top.Parent != nil || !slices.Equal(top.Directories, []string{"mnt"}) {
		t.Fatalf("roots: %+v, %v", top, err)
	}
	mnt, err := listHostDirectory("/mnt")
	if err != nil || *mnt.Parent != "/" || !slices.Equal(mnt.Directories, []string{"disk"}) {
		t.Fatalf("/mnt: %+v, %v", mnt, err)
	}
	disk, err := listHostDirectory("/mnt/disk")
	if err != nil || disk.Path != "/mnt/disk" || !slices.Equal(disk.Directories, []string{"movies"}) {
		t.Fatalf("/mnt/disk: %+v, %v", disk, err)
	}
	for _, p := range []string{"/etc", "/mnt/../etc", "/mnt/escape"} {
		if _, err := listHostDirectory(p); !errors.Is(err, errHostPathNotAllowed) {
			t.Errorf("%s: %v", p, err)
		}
	}
}
