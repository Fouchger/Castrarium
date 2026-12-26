package httpapi

import "testing"

func TestGravatarAvatarURL(t *testing.T) {
	got := gravatarAvatarURL("Test@Example.com")
	want := "https://www.gravatar.com/avatar/55502f40dc8b7c769880b10874abc9d0?d=mm&s=200"
	if got != want {
		t.Fatalf("gravatarAvatarURL() = %q, want %q", got, want)
	}

	// Case and surrounding whitespace must not change the hash.
	if gravatarAvatarURL(" test@example.com ") != want {
		t.Fatalf("gravatarAvatarURL() is not case/whitespace-normalized")
	}
}
