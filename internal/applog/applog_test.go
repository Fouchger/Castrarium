package applog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotationKeepsOneBackupAndQueryReadsBoth(t *testing.T) {
	old := maxFileSize
	maxFileSize = 200
	defer func() { maxFileSize = old }()

	path := filepath.Join(t.TempDir(), "app.log")
	if err := Init(path); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		Infof("test", "entry %d", i)
	}
	if info, err := os.Stat(path); err != nil || info.Size() > 400 {
		t.Fatalf("current file not rotated: %v %v", info, err)
	}
	current := 0
	if err := readEntries(path, func(Entry) { current++ }); err != nil {
		t.Fatal(err)
	}
	result, err := Query(path, QueryOptions{Take: 100})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total <= current {
		t.Fatalf("total %d should include the backup (current file has %d)", result.Total, current)
	}
}

func TestQueryNegativeSkip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	if err := Init(path); err != nil {
		t.Fatal(err)
	}
	Infof("test", "one")
	result, err := Query(path, QueryOptions{Skip: -5})
	if err != nil || len(result.Entries) != 1 {
		t.Fatalf("result = %+v, %v", result, err)
	}
}
