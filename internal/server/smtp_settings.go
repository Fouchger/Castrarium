package server

import (
	"context"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/store"
)

// Settings > Notifications > Email (Seerr has the same page): the mail server and the sender. The password is only ever
// written, never sent back.

func (a *authAPI) smtpRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/settings/notifications/email", need(a.getSMTP, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/notifications/email", need(a.saveSMTP, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/notifications/email/test", need(a.testSMTP, auth.ManageSettings))
}

func smtpView(c store.SMTP) map[string]any {
	return map[string]any{"enabled": c.Enabled, "host": c.Host, "port": c.Port, "encryption": c.Encryption, "user": c.User,
		"passwordSet": c.PassEnc != "", "fromAddress": c.FromAddress, "fromName": c.FromName, "allowSelfSigned": c.AllowSelfSign}
}

func (a *authAPI) getSMTP(w http.ResponseWriter, r *http.Request) {
	c, err := a.settings.SMTP(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	writeJSON(w, http.StatusOK, smtpView(c))
}

func (a *authAPI) saveSMTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled         bool   `json:"enabled"`
		Host            string `json:"host"`
		Port            int    `json:"port"`
		Encryption      string `json:"encryption"`
		User            string `json:"user"`
		Password        string `json:"password"` // write-only; empty keeps the stored one
		FromAddress     string `json:"fromAddress"`
		FromName        string `json:"fromName"`
		AllowSelfSigned bool   `json:"allowSelfSigned"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !a.needBox(w) {
		return
	}
	ctx := r.Context()
	cur, err := a.settings.SMTP(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	host := strings.TrimSpace(body.Host)
	if host != "" && (len(host) > 253 || strings.ContainsAny(host, " /\\?#@:")) {
		writeErr(w, http.StatusBadRequest, "INVALID_HOST")
		return
	}
	if body.Port < 1 || body.Port > 65535 {
		writeErr(w, http.StatusBadRequest, "INVALID_PORT")
		return
	}
	switch body.Encryption {
	case "starttls", "tls", "none":
	default:
		writeErr(w, http.StatusBadRequest, "INVALID_ENCRYPTION")
		return
	}
	from := strings.TrimSpace(body.FromAddress)
	if from != "" {
		if p, err := mail.ParseAddress(from); err != nil || p.Address != from {
			writeErr(w, http.StatusBadRequest, "INVALID_EMAIL")
			return
		}
	}
	if body.Enabled && (host == "" || from == "") {
		writeErr(w, http.StatusBadRequest, "MISSING_FIELDS")
		return
	}
	user := strings.TrimSpace(body.User)
	if len(user) > 254 || len(body.Password) > 512 || len(body.FromName) > 100 {
		writeErr(w, http.StatusBadRequest, "TOO_LONG")
		return
	}
	c := store.SMTP{Enabled: body.Enabled, Host: host, Port: body.Port, Encryption: body.Encryption, User: user,
		FromAddress: from, FromName: cleanHeader(body.FromName), AllowSelfSign: body.AllowSelfSigned, PassEnc: cur.PassEnc}
	switch {
	case user == "":
		c.PassEnc = "" // no sign-in, so no password to keep
	case body.Password != "":
		if c.PassEnc, err = a.box.Seal(body.Password); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to protect the password")
			return
		}
	}
	if err := a.settings.SaveSMTP(ctx, c); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, smtpView(c))
}

// testSMTP sends a short message to the signed-in person, through the saved settings.
func (a *authAPI) testSMTP(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	c, err := a.settings.SMTP(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if !c.Configured() {
		writeErr(w, http.StatusBadRequest, "Save the settings with Enable Notifications ticked first.")
		return
	}
	pass := ""
	if c.PassEnc != "" {
		if !a.needBox(w) {
			return
		}
		if pass, err = a.box.Open(c.PassEnc); err != nil {
			writeErr(w, http.StatusInternalServerError, "the stored mail password cannot be read; enter it again")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := sendMail(ctx, c, pass, id.User.Email, "Test message", "This is a test message from Castrarium. E-mail is set up correctly.\r\n"); err != nil {
		a.log.Info("test e-mail failed", "err", err)
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
