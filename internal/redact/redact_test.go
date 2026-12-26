package redact

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	for in, want := range map[string]string{
		`Post "https://api.telegram.org/bot123:SECRET/sendMessage": EOF`:     `Post "https://api.telegram.org/[redacted]": EOF`,
		`Get "http://jackett:9117/api?apikey=SECRET&t=caps": timeout`:        `Get "http://jackett:9117/[redacted]": timeout`,
		`https://user:SECRET@example.com returned status 401`:                `https://example.com/[redacted] returned status 401`,
		`fetch https://tracker.example/rss/SECRET: refused`:                  `fetch https://tracker.example/[redacted]: refused`,
		`grabbing magnet:?xt=urn:btih:abc&tr=http://t/SECRET failed`:         `grabbing magnet:?[redacted] failed`,
		`connect to http://gluetun:8080: refused`:                            `connect to http://gluetun:8080: refused`,
		`parse "https://hooks.slack.com/services/SECRET%zz": invalid escape`: `parse "https://[redacted]": invalid escape`,
		`nothing to see`: `nothing to see`,
	} {
		if got := String(in); got != want {
			t.Errorf("String(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestErrorKeepsTheChain(t *testing.T) {
	err := Error(&url.Error{Op: "Get", URL: "http://x/api?apikey=SECRET", Err: context.DeadlineExceeded})
	if strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("secret left in %q", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("cause lost")
	}
	if Error(nil) != nil {
		t.Fatal("nil must stay nil")
	}
}
