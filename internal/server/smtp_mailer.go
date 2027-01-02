package server

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/secrets"
	"castrarium/internal/store"
)

// smtpMailer sends the account e-mails through the SMTP server stored in Settings > Notifications > Email. The settings are
// read on every use, so a change takes effect at once. With nothing stored (or it switched off) Configured is false and
// the Forgot Password page stays hidden.
type smtpMailer struct {
	settings *store.Settings
	box      *secrets.Box
}

func (m *smtpMailer) Configured() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := m.settings.SMTP(ctx)
	return err == nil && c.Configured()
}

func (m *smtpMailer) load(ctx context.Context) (store.SMTP, string, error) {
	c, err := m.settings.SMTP(ctx)
	if err != nil {
		return c, "", err
	}
	if !c.Configured() {
		return c, "", errors.New("e-mail is not configured")
	}
	pass := ""
	if c.PassEnc != "" {
		if m.box == nil {
			return c, "", errors.New("the stored mail password cannot be read")
		}
		if pass, err = m.box.Open(c.PassEnc); err != nil {
			return c, "", errors.New("the stored mail password cannot be read")
		}
	}
	return c, pass, nil
}

func (m *smtpMailer) SendPasswordReset(ctx context.Context, to, link string) error {
	c, pass, err := m.load(ctx)
	if err != nil {
		return err
	}
	body := "Someone asked to reset the password of your account.\r\n\r\n" +
		"Open this link to choose a new one. It works once, for one hour:\r\n" + link + "\r\n\r\n" +
		"If you did not ask for this, you can ignore this message; your password has not changed.\r\n"
	return sendMail(ctx, c, pass, to, "Reset your password", body)
}

// SendNewAccount tells a new user their sign-in (Create Local User with Automatically Generate Password).
func (m *smtpMailer) SendNewAccount(ctx context.Context, to, username, password, url string) error {
	c, pass, err := m.load(ctx)
	if err != nil {
		return err
	}
	body := "An account has been created for you.\r\n\r\n" +
		"Address:  " + url + "\r\nEmail:    " + username + "\r\nPassword: " + password + "\r\n\r\n" +
		"Sign in and change the password from your profile.\r\n"
	return sendMail(ctx, c, pass, to, "Your new account", body)
}

// accountMailer is implemented by mailers that can also send a new user their generated password.
type accountMailer interface {
	SendNewAccount(ctx context.Context, to, username, password, url string) error
}

func cleanHeader(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(s))
}

// sendMail delivers one plain-text message. pass is the decrypted password ("" for none).
func sendMail(ctx context.Context, c store.SMTP, pass, to, subject, body string) error {
	to, subject = cleanHeader(to), cleanHeader(subject)
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return errors.New("the recipient address is not valid")
	}
	from := mail.Address{Name: cleanHeader(c.FromName), Address: cleanHeader(c.FromAddress)}
	if _, err := mail.ParseAddress(from.Address); err != nil {
		return errors.New("the sender address is not valid")
	}
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	domain := "localhost"
	if i := strings.LastIndex(from.Address, "@"); i >= 0 {
		domain = from.Address[i+1:]
	}
	msg := "From: " + from.String() + "\r\nTo: " + rcpt.String() + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <" + hex.EncodeToString(id) + "@" + domain + ">" +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + body

	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dl := time.Now().Add(30 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(dl) {
		dl = d
	}
	tcfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: c.AllowSelfSign} //nolint:gosec // an explicit admin choice for a mail server with a private certificate
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	_ = conn.SetDeadline(dl)
	if c.Encryption == "tls" {
		conn = tls.Client(conn, tcfg)
	}
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("the mail server did not answer properly: %w", err)
	}
	defer cl.Close()
	encrypted := c.Encryption == "tls"
	if c.Encryption == "starttls" || c.Encryption == "" {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS; choose another encryption")
		}
		if err := cl.StartTLS(tcfg); err != nil {
			return fmt.Errorf("could not start TLS: %w", err)
		}
		encrypted = true
	}
	if c.User != "" {
		if !encrypted {
			return errors.New("signing in to the mail server over an unencrypted connection is not allowed")
		}
		if err := cl.Auth(smtp.PlainAuth("", c.User, pass, c.Host)); err != nil {
			return fmt.Errorf("the mail server refused the sign-in: %w", err)
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		return fmt.Errorf("the mail server refused the sender: %w", err)
	}
	if err := cl.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("the mail server refused the recipient: %w", err)
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("the mail server did not accept the message: %w", err)
	}
	return cl.Quit()
}
