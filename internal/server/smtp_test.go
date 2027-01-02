package server

import (
	"bufio"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a mail server for one test: plain text, no sign-in, it keeps what it is sent.
type fakeSMTP struct {
	ln   net.Listener
	mu   sync.Mutex
	msgs []string
	rcpt []string
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeSMTP) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	r, w := bufio.NewReader(c), func(s string) { c.Write([]byte(s + "\r\n")) }
	w("220 fake ready")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			w("250 fake")
		case strings.HasPrefix(cmd, "MAIL"):
			w("250 ok")
		case strings.HasPrefix(cmd, "RCPT"):
			f.mu.Lock()
			f.rcpt = append(f.rcpt, strings.TrimSpace(line))
			f.mu.Unlock()
			w("250 ok")
		case cmd == "DATA":
			w("354 go on")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.msgs = append(f.msgs, b.String())
			f.mu.Unlock()
			w("250 queued")
		case cmd == "QUIT":
			w("221 bye")
			return
		default:
			w("250 ok")
		}
	}
}

func (f *fakeSMTP) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.msgs...)
}

func smtpBody(f *fakeSMTP, enabled bool) map[string]any {
	return map[string]any{"enabled": enabled, "host": "127.0.0.1", "port": f.port(), "encryption": "none", "user": "",
		"fromAddress": "castrarium@example.com", "fromName": "Castrarium"}
}

func TestSMTPSettingsTestMailAndReset(t *testing.T) {
	f := newFakeSMTP(t)
	e := setupWith(t, func(o *Options) { o.Mailer = nil }) // the real mailer, reading the stored settings
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)

	// nothing stored: no e-mail, the Forgot Password link stays hidden
	code, pub := e.client().do("GET", "/api/v1/settings/public", nil)
	want(t, "public", code, 200)
	if pub["emailConfigured"] != false {
		t.Fatalf("emailConfigured before setup = %v", pub["emailConfigured"])
	}
	code, _ = o.do("POST", "/api/v1/settings/notifications/email/test", nil)
	want(t, "test before setup", code, 400)

	// validation
	bad := smtpBody(f, true)
	bad["port"] = 0
	code, _ = o.do("POST", "/api/v1/settings/notifications/email", bad)
	want(t, "bad port", code, 400)
	bad = smtpBody(f, true)
	bad["fromAddress"] = ""
	code, _ = o.do("POST", "/api/v1/settings/notifications/email", bad)
	want(t, "no sender", code, 400)

	code, v := o.do("POST", "/api/v1/settings/notifications/email", smtpBody(f, true))
	want(t, "save", code, 200)
	if v["host"] != "127.0.0.1" || v["passwordSet"] != false {
		t.Fatalf("view = %v", v)
	}
	code, pub = e.client().do("GET", "/api/v1/settings/public", nil)
	want(t, "public", code, 200)
	if pub["emailConfigured"] != true {
		t.Fatalf("emailConfigured after setup = %v", pub["emailConfigured"])
	}

	// the test message goes to the signed-in person
	code, _ = o.do("POST", "/api/v1/settings/notifications/email/test", nil)
	want(t, "test mail", code, 200)
	if m := f.got(); len(m) != 1 || !strings.Contains(m[0], "Subject: Test message") || !strings.Contains(strings.Join(f.rcpt, " "), "owner@example.com") {
		t.Fatalf("messages = %q rcpt = %q", f.got(), f.rcpt)
	}

	// the reset flow sends its link through the same server (needs the application URL)
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"applicationUrl": "https://castrarium.example.com"})
	want(t, "application url", code, 200)
	code, _ = e.client().do("POST", "/api/v1/auth/reset-password", map[string]any{"email": "owner@example.com"})
	want(t, "request reset", code, 200)
	deadline := time.Now().Add(10 * time.Second)
	for len(f.got()) < 2 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	m := f.got()
	if len(m) < 2 || !strings.Contains(m[1], "https://castrarium.example.com/resetpassword/") {
		t.Fatalf("reset mail = %q", m)
	}

	// switching it off again hides the reset page and refuses the test
	code, _ = o.do("POST", "/api/v1/settings/notifications/email", smtpBody(f, false))
	want(t, "switch off", code, 200)
	code, _ = o.do("POST", "/api/v1/settings/notifications/email/test", nil)
	want(t, "test when off", code, 400)

	// a server that is not there is reported, not hidden
	dead := smtpBody(f, true)
	dead["port"] = 1
	o.do("POST", "/api/v1/settings/notifications/email", dead)
	code, r := o.do("POST", "/api/v1/settings/notifications/email/test", nil)
	want(t, "unreachable", code, 502)
	if s, _ := r["error"].(string); !strings.Contains(s, "cannot connect") {
		t.Fatalf("error = %v", r)
	}
	_ = strconv.Itoa
}

func TestSMTPGeneratedPassword(t *testing.T) {
	f := newFakeSMTP(t)
	e := setupWith(t, func(o *Options) { o.Mailer = nil })
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)

	// without e-mail or an application URL it is refused
	code, _ := o.do("POST", "/api/v1/user", map[string]any{"email": "new@example.com", "username": "new", "generate": true})
	want(t, "generate without mail", code, 400)

	o.do("POST", "/api/v1/settings/notifications/email", smtpBody(f, true))
	o.do("POST", "/api/v1/settings/main", map[string]any{"applicationUrl": "https://castrarium.example.com"})
	code, _ = o.do("POST", "/api/v1/user", map[string]any{"email": "new@example.com", "username": "new", "generate": true})
	want(t, "generate", code, 201)
	m := f.got()
	if len(m) != 1 || !strings.Contains(m[0], "Password: ") || !strings.Contains(m[0], "https://castrarium.example.com") {
		t.Fatalf("mail = %q", m)
	}
	// the password in the mail signs the user in
	pw := strings.TrimSpace(strings.SplitN(strings.SplitN(m[0], "Password: ", 2)[1], "\r\n", 2)[0])
	want(t, "new user login", e.client().login("new@example.com", pw), 200)

	// a mail server that is down: the user is not kept
	dead := smtpBody(f, true)
	dead["port"] = 1
	o.do("POST", "/api/v1/settings/notifications/email", dead)
	code, _ = o.do("POST", "/api/v1/user", map[string]any{"email": "other@example.com", "username": "other", "generate": true})
	want(t, "mail down", code, 502)
	code, _ = o.do("POST", "/api/v1/user", map[string]any{"email": "other@example.com", "username": "other", "password": "another-password"})
	want(t, "address is free again", code, 201)
}
