package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"golang.org/x/crypto/bcrypt"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"status": status, "message": message})
}

// handleMe implements GET /api/v1/auth/me (requires a session), mirroring
// Seerr's authRoutes.get('/me', ...).
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "Please sign in.")
		return
	}
	writeJSON(w, http.StatusOK, user.Public())
}

type localLoginBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// handleLocalLogin implements POST /api/v1/auth/local, mirroring
// Seerr's authRoutes.post('/local', ...).
func (s *Server) handleLocalLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if !settings.LocalLogin {
		writeError(w, http.StatusInternalServerError, "Password sign-in is disabled.")
		return
	}

	var body localLoginBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" || body.Password == "" {
		writeError(w, http.StatusInternalServerError, "You must provide both an email address and a password.")
		return
	}

	user, err := db.GetUserByEmail(ctx, s.DB, body.Email)
	if err != nil || user.Password == "" ||
		bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(body.Password)) != nil {
		writeError(w, http.StatusForbidden, "Access denied.")
		return
	}

	sessionID, expiresAt, err := db.CreateSession(ctx, s.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	auth.SetSessionCookie(w, sessionID, expiresAt)
	writeJSON(w, http.StatusOK, user.Public())
}

type plexLoginBody struct {
	AuthToken string `json:"authToken"`
}

// handlePlexLogin implements POST /api/v1/auth/plex, mirroring Seerr's
// authRoutes.post('/plex', ...): first-run creates the admin from the Plex
// account; afterwards, only accounts with access to the configured server
// may sign in (or be auto-imported, if newPlexLogin is enabled).
func (s *Server) handlePlexLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body plexLoginBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AuthToken == "" {
		writeError(w, http.StatusInternalServerError, "Authentication token required.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if settings.MediaServerType != models.MediaServerTypeNotConfigured &&
		(!settings.MediaServerLogin || settings.MediaServerType != models.MediaServerTypePlex) {
		writeError(w, http.StatusInternalServerError, "Plex login is disabled")
		return
	}

	plexClient := plexapi.NewClient(body.AuthToken)
	account, err := plexClient.GetUser()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}

	user, err := db.GetUserByPlexID(ctx, s.DB, account.ID)
	if err != nil && !isNotFound(err) {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if isNotFound(err) {
		if byEmail, emailErr := db.GetUserByEmail(ctx, s.DB, account.Email); emailErr == nil {
			user = byEmail
		}
	}

	count, err := db.CountUsers(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}

	if user.ID == 0 && count == 0 {
		// First user ever: becomes the admin, and Plex becomes the configured
		// media server, exactly like Seerr's bootstrap path.
		created, err := db.CreateUser(ctx, s.DB, models.User{
			Email:        strings.ToLower(account.Email),
			PlexUsername: account.Username,
			PlexID:       &account.ID,
			PlexToken:    body.AuthToken,
			Permissions:  models.PermissionAdmin,
			Avatar:       account.Thumb,
			UserType:     models.UserTypePlex,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
			m.MediaServerType = models.MediaServerTypePlex
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		user = created
	} else {
		mainUser, err := db.GetUserByID(ctx, s.DB, 1)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		mainPlexClient := plexapi.NewClient(mainUser.PlexToken)
		hasAccess := account.ID == derefInt(mainUser.PlexID) ||
			(account.Email == mainUser.Email && mainUser.PlexID == nil) ||
			mainPlexClient.CheckUserAccess(account.ID, settings.Plex.MachineID)

		if !hasAccess {
			writeError(w, http.StatusForbidden, "Access denied.")
			return
		}

		if user.ID != 0 {
			user.PlexToken = body.AuthToken
			user.PlexID = &account.ID
			user.Avatar = account.Thumb
			user.Email = account.Email
			user.PlexUsername = account.Username
			user.UserType = models.UserTypePlex
			updated, err := db.UpdateUserPlexFields(ctx, s.DB, user)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
				return
			}
			user = updated
		} else if !settings.NewPlexLogin {
			writeError(w, http.StatusForbidden, "Access denied.")
			return
		} else {
			created, err := db.CreateUser(ctx, s.DB, models.User{
				Email:        strings.ToLower(account.Email),
				PlexUsername: account.Username,
				PlexID:       &account.ID,
				PlexToken:    body.AuthToken,
				Permissions:  settings.DefaultPermissions,
				Avatar:       account.Thumb,
				UserType:     models.UserTypePlex,
			})
			if err != nil {
				writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
				return
			}
			user = created
		}
	}

	sessionID, expiresAt, err := db.CreateSession(ctx, s.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	auth.SetSessionCookie(w, sessionID, expiresAt)
	writeJSON(w, http.StatusOK, user.Public())
}

// handleLogout implements POST /api/v1/auth/logout.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sessionID := auth.SessionIDFromRequest(r)
	if sessionID != "" {
		_ = db.DeleteSession(r.Context(), s.DB, sessionID)
	}
	auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func isNotFound(err error) bool {
	return err == db.ErrNotFound
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
