package server

import "testing"

// System > About shows the totals, the data directory, the time zone and the version, to people who manage settings.
func TestAboutData(t *testing.T) {
	t.Setenv("TZ", "Pacific/Auckland")
	e := setupWith(t, func(o *Options) { o.ConfigDir = "/config"; o.CurrentVersion = "1.2.3" })
	e.owner("owner@example.com", "owner-password")

	anon := e.client()
	code, _ := anon.do("GET", "/api/v1/settings/about", nil)
	want(t, "anonymous", code, 401)

	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	code, out := o.do("GET", "/api/v1/settings/about", nil)
	want(t, "about", code, 200)
	if out["version"] != "1.2.3" || out["appDataPath"] != "/config" || out["tz"] != "Pacific/Auckland" ||
		out["totalMediaItems"] != float64(0) || out["totalRequests"] != float64(0) {
		t.Fatalf("about = %v", out)
	}
}
