package models

import "testing"

func TestUserPublicIncludesSettings(t *testing.T) {
	u := User{
		ID:               1,
		Email:            "user@example.com",
		Locale:           "fr",
		DiscoverRegion:   "FR",
		OriginalLanguage: "fr",
		StreamingRegion:  "FR",
	}

	got := u.Public().Settings
	if got == nil {
		t.Fatal("Public().Settings is nil, want populated")
	}
	if got.Locale != "fr" {
		t.Errorf("Settings.Locale = %q, want %q", got.Locale, "fr")
	}
	if got.DiscoverRegion != "FR" || got.OriginalLanguage != "fr" || got.StreamingRegion != "FR" {
		t.Errorf("Settings = %+v, want region/language fields carried from User", got)
	}
}
