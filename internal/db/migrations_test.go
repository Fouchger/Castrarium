package db

import (
	"regexp"
	"testing"
)

// Migrations apply in file name order, so every file needs its own number: two files with the same number (two
// pull requests that each took the next one) apply in an order nobody chose. This fails when that happens.
func TestMigrationNumbersAreUnique(t *testing.T) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)
	seen := map[string]string{}
	for _, e := range entries {
		m := name.FindStringSubmatch(e.Name())
		if m == nil {
			t.Errorf("%s: a migration is named NNNN_words.sql", e.Name())
			continue
		}
		if other, ok := seen[m[1]]; ok {
			t.Errorf("migrations %s and %s share the number %s; renumber the newer one to the next free number", other, e.Name(), m[1])
		}
		seen[m[1]] = e.Name()
	}
}
