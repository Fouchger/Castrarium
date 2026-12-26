package db

import (
	"sync"
	"testing"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

func TestConcurrentSettingsSavesAreAllKept(t *testing.T) {
	ctx, pool, _, _ := testDB(t)

	changes := []func(*settingsapi.Main){
		func(m *settingsapi.Main) { m.ApplicationTitle = "Title" },
		func(m *settingsapi.Main) { m.Locale = "de" },
		func(m *settingsapi.Main) { m.Tautulli.Hostname = "tautulli" },
		func(m *settingsapi.Main) { m.Plex.Name = "plex" },
	}
	var wg sync.WaitGroup
	for _, change := range changes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := settingsapi.Update(ctx, pool, change); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	got, err := settingsapi.Get(ctx, pool)
	must(t, err)
	if got.ApplicationTitle != "Title" || got.Locale != "de" || got.Tautulli.Hostname != "tautulli" || got.Plex.Name != "plex" {
		t.Fatalf("a save was lost: %q %q %q %q", got.ApplicationTitle, got.Locale, got.Tautulli.Hostname, got.Plex.Name)
	}
}
