package server

import (
	"testing"

	"castrarium/internal/auth"
)

// Settings > UI has the confirmed defaults, everyone reads them, Manage Settings saves them and bad choices are refused. #452
func TestUISettings(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)

	code, out := viewer.do("GET", "/api/v1/settings/ui", nil)
	want(t, "viewer reads", code, 200)
	s := out["settings"].(map[string]any)
	if s["firstDayOfWeek"].(float64) != 1 || s["shortDateFormat"] != "d MMM yyyy" || s["longDateFormat"] != "dddd, d MMMM yyyy" || s["timeFormat"] != "24h" || s["theme"] != "auto" || s["showRelativeDates"] != true {
		t.Fatalf("defaults: %v", s)
	}
	code, _ = viewer.do("PUT", "/api/v1/settings/ui", s)
	want(t, "viewer writes", code, 403)

	s["timeFormat"], s["timeZone"], s["theme"] = "12h", "Pacific/Auckland", "dark"
	code, _ = o.do("PUT", "/api/v1/settings/ui", s)
	want(t, "save", code, 200)
	_, out = viewer.do("GET", "/api/v1/settings/ui", nil)
	if g := out["settings"].(map[string]any); g["timeFormat"] != "12h" || g["timeZone"] != "Pacific/Auckland" || g["theme"] != "dark" {
		t.Fatalf("saved: %v", g)
	}
	for k, v := range map[string]any{"timeFormat": "13h", "timeZone": "Nowhere/Land", "shortDateFormat": "yy", "firstDayOfWeek": float64(3), "theme": "pink"} {
		bad := map[string]any{}
		for a, b := range s {
			bad[a] = b
		}
		bad[k] = v
		code, _ = o.do("PUT", "/api/v1/settings/ui", bad)
		want(t, "bad "+k, code, 400)
	}
}
