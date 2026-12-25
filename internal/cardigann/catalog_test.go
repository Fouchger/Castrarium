package cardigann

import "testing"

func TestListCatalog(t *testing.T) {
	entries, err := ListCatalog()
	if err != nil {
		t.Fatalf("ListCatalog: %v", err)
	}
	if len(entries) != 7 {
		t.Fatalf("expected 7 bundled catalog entries, got %d", len(entries))
	}
	for i := 1; i < len(entries); i++ {
		if entries[i-1].Name > entries[i].Name {
			t.Fatalf("entries not sorted by name: %q before %q", entries[i-1].Name, entries[i].Name)
		}
	}
}

func TestLoadByID(t *testing.T) {
	def, err := LoadByID("1337x")
	if err != nil {
		t.Fatalf("LoadByID(1337x): %v", err)
	}
	if def.ID != "1337x" {
		t.Errorf("def.ID = %q, want 1337x", def.ID)
	}
	if len(def.Links) == 0 {
		t.Error("def.Links is empty")
	}
}

func TestLoadByIDUnknown(t *testing.T) {
	if _, err := LoadByID("not-a-real-catalog-id"); err == nil {
		t.Fatal("expected an error for an unknown catalog id")
	}
}
