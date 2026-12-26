package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

// handleRequestPasswordReset implements POST /api/v1/auth/reset-password. As
// upstream, the answer never says whether the address has an account, and the
// work happens afterwards so the timing does not either.
func (s *Server) handleRequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" {
		writeError(w, http.StatusInternalServerError, "Email address required.")
		return
	}
	go s.sendPasswordReset(body.Email)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) sendPasswordReset(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		applog.Warnf("Password Reset", "unable to load settings: %v", err)
		return
	}
	// The link is built from the configured URL only: a request's Host header
	// could point the emailed token at someone else's site.
	base := strings.TrimRight(settings.ApplicationURL, "/")
	if base == "" || settings.Notifications.Email.SmtpHost == "" {
		applog.Warnf("Password Reset", "not sent: set the Application URL (Settings > General) and the email server (Settings > Notifications > Email)")
		return
	}
	token, err := db.CreatePasswordReset(ctx, s.DB, email)
	if errors.Is(err, db.ErrNotFound) {
		return
	}
	if err != nil {
		applog.Warnf("Password Reset", "unable to create a recovery link: %v", err)
		return
	}
	err = notifications.SendEmail(settings.Notifications.Email, notifications.Payload{
		Subject: "Password Reset",
		Message: "A password reset was requested for your account. To choose a new password, open this link within 24 hours:\r\n\r\n" +
			base + "/resetpassword/" + token + "\r\n\r\nIf you did not ask for this, you can ignore this email.",
		NotifyUser: &models.User{Email: strings.ToLower(email)},
	})
	if err != nil {
		applog.Errorf("Password Reset", "unable to send the recovery email: %v", err)
	}
}

// handleResetPassword implements POST /api/v1/auth/reset-password/{guid}.
func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Password) < 8 {
		writeError(w, http.StatusInternalServerError, "Password must be at least 8 characters long.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reset the password.")
		return
	}
	err = db.ResetPassword(r.Context(), s.DB, chi.URLParam(r, "guid"), string(hash))
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "Invalid password reset link.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reset the password.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
