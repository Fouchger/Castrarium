package server

import (
	"fmt"
	"testing"

	"castrarium/internal/auth"
)

// Link Account with a Jellyfin stub: only the person themselves, the server's own accounts, one account per user.
func TestLinkJellyfinAccount(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	owner := firstRun(t, e, jf)
	ann, annID := e.member(t, owner, "ann@example.com", auth.Request)
	cat, catID := e.member(t, owner, "cat@example.com", auth.Request)
	path := func(id int64) string { return fmt.Sprintf("/api/v1/user/%d/settings/linked-accounts/jellyfin", id) }

	code, _ := ann.do("POST", path(catID), map[string]string{"username": "bob", "password": "bobpw1234"})
	want(t, "someone else's account", code, 403)
	code, out := ann.do("POST", path(annID), map[string]string{"username": "bob", "password": "wrong-password"})
	want(t, "wrong password", code, 403)
	if errOf(out) != "INVALID_CREDENTIALS" {
		t.Fatalf("out = %v", out)
	}
	code, out = ann.do("POST", path(annID), map[string]string{"username": "bob", "password": "bobpw1234"})
	want(t, "link", code, 200)
	if out["userType"].(float64) != 3 || out["jellyfinUsername"] != "bob" || out["email"] != "ann@example.com" {
		t.Fatalf("linked user = %v", out)
	}
	code, _ = ann.do("POST", path(annID), map[string]string{"username": "carol", "password": "carolpw12"})
	want(t, "one account per user", code, 409)
	code, out = cat.do("POST", path(catID), map[string]string{"username": "bob", "password": "bobpw1234"})
	want(t, "an account another user holds", code, 422)
	if errOf(out) != "ALREADY_LINKED" {
		t.Fatalf("out = %v", out)
	}
	code, out = cat.do("POST", path(catID), map[string]string{"username": "carol", "password": "carolpw12"})
	want(t, "another account", code, 200)
	if out["jellyfinUsername"] != "carol" {
		t.Fatalf("cat = %v", out)
	}
	// unlinking (already built) makes it a local account again and frees the media-server account
	code, _ = ann.do("DELETE", fmt.Sprintf("/api/v1/user/%d/settings/linked-accounts/jellyfin", annID), nil)
	want(t, "unlink", code, 204)
	code, _ = ann.do("POST", path(annID), map[string]string{"username": "dave", "password": "davepw123"})
	want(t, "link again", code, 200)
}

// Link Account with a Plex stub: the PIN flow and the token route link the person's own account, and an account that
// another user holds is refused. Only made-up tokens of the stub are used; nothing reaches plex.tv.
func TestLinkPlexAccount(t *testing.T) {
	s := newStubPlex(t)
	e := s.env(t)
	owner := e.client()
	s.signIn(owner, tokOwner)
	owner.do("POST", "/api/v1/settings/plex", s.pmsBody(s.pms))
	owner.do("POST", "/api/v1/settings/initialize", nil)
	ann, annID := e.member(t, owner, "ann@example.com", auth.Request)
	cat, catID := e.member(t, owner, "cat@example.com", auth.Request)
	base := func(id int64) string { return fmt.Sprintf("/api/v1/user/%d/settings/linked-accounts/plex", id) }

	code, _ := ann.do("POST", base(catID)+"/pin", nil)
	want(t, "someone else's PIN", code, 403)
	s.approve("")
	code, pin := ann.do("POST", base(annID)+"/pin", nil)
	want(t, "pin", code, 200)
	h := pin["handle"].(string)
	code, out := ann.do("POST", base(annID)+"/pin/"+h+"/check", nil)
	want(t, "pending", code, 200)
	if out["authenticated"] != false {
		t.Fatalf("out = %v", out)
	}
	s.approve(tokFriend)
	code, out = ann.do("POST", base(annID)+"/pin/"+h+"/check", nil)
	want(t, "approved", code, 200)
	if out["userType"].(float64) != 1 || out["plexUsername"] != "friendp" || out["email"] != "ann@example.com" {
		t.Fatalf("linked user = %v", out)
	}
	code, _ = ann.do("POST", base(annID), map[string]string{"authToken": tokStranger})
	want(t, "one account per user", code, 409)
	code, out = cat.do("POST", base(catID), map[string]string{"authToken": tokFriend})
	want(t, "an account another user holds", code, 422)
	if errOf(out) != "ALREADY_LINKED" {
		t.Fatalf("out = %v", out)
	}
	code, out = cat.do("POST", base(catID), map[string]string{"authToken": "tokBadBad12345"})
	want(t, "token Plex does not know", code, 403)
	if errOf(out) != "INVALID_TOKEN" {
		t.Fatalf("out = %v", out)
	}
	code, _ = cat.do("POST", base(catID), map[string]string{"authToken": "x y"})
	want(t, "malformed token", code, 400)
	code, out = cat.do("POST", base(catID), map[string]string{"authToken": tokStranger})
	want(t, "link by token", code, 200)
	if out["plexUsername"] != "strangerp" {
		t.Fatalf("cat = %v", out)
	}
}
