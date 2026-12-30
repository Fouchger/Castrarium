package auth

import (
	"strings"
	"testing"
)

func TestPasswordHashVerify(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected format %q", h)
	}
	if !VerifyPassword("correct horse battery", h) || VerifyPassword("wrong", h) {
		t.Fatal("verify")
	}
	if NeedsRehash(h) {
		t.Fatal("fresh hash should not need rehash")
	}
	weak := "$argon2id$v=19$m=1024,t=1,p=1$c2FsdHNhbHRzYWx0$YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE"
	if !NeedsRehash(weak) {
		t.Fatal("weak parameters should need rehash")
	}
	for _, bad := range []string{"", "plain", "$argon2id$v=19$m=99999999,t=2,p=1$YQ$YQ", "$bcrypt$x"} {
		if VerifyPassword("x", bad) {
			t.Errorf("verified against %q", bad)
		}
	}
}

func TestPasswordPolicy(t *testing.T) {
	for pw, ok := range map[string]bool{"": false, "1234567": false, "12345678": true, strings.Repeat("a", 128): true, strings.Repeat("a", 129): false} {
		if (CheckPolicy(pw) == nil) != ok {
			t.Errorf("len %d: ok=%v", len(pw), ok)
		}
	}
}

func TestPermissions(t *testing.T) {
	if !Has(int64(Admin), ManageUsers, ManageSettings) {
		t.Error("admin passes everything")
	}
	if Has(int64(Request), ManageUsers) || !Has(int64(Request|ManageUsers), ManageUsers, Request) {
		t.Error("and semantics")
	}
	if !HasAny(int64(Request), ManageUsers, Request) || HasAny(int64(Vote), ManageUsers, Request) {
		t.Error("or semantics")
	}
	if Sanitize(1) != 0 || Sanitize(int64(Admin)|1) != int64(Admin) {
		t.Error("unknown bits must be stripped")
	}
	if int64(ViewBlocklist) != 1073741824 || int64(ManageBlocklist) != 268435456 {
		t.Error("Seerr bit values")
	}
}

func TestTokens(t *testing.T) {
	a, _ := RandomToken(32)
	b, _ := RandomToken(32)
	if a == b || len(a) < 40 {
		t.Fatal("tokens must be long and unique")
	}
	if !TokenEqual(HashToken(a), HashToken(a)) || TokenEqual(HashToken(a), HashToken(b)) {
		t.Fatal("TokenEqual")
	}
}
