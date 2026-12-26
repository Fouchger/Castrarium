package httpapi

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// gravatarAvatarURL builds a Gravatar URL from an email address, the same
// default Seerr gives a local user who hasn't set an avatar (#292: local
// users otherwise get an empty avatar URL and render a broken image).
func gravatarAvatarURL(email string) string {
	hash := md5.Sum([]byte(strings.ToLower(strings.TrimSpace(email)))) //nolint:gosec // Gravatar's hash scheme requires MD5, not a security use.
	return fmt.Sprintf("https://www.gravatar.com/avatar/%x?d=mm&s=200", hash)
}

// canModifyUser mirrors upstream's canModifyUser: only the owner (id 1) may
// modify another admin's account.
func canModifyUser(target models.User, requester models.User) bool {
	return !target.HasPermission(models.PermissionAdmin) || requester.ID == 1 || requester.ID == target.ID
}

// canMakePermissionsChange mirrors upstream's canMakePermissionsChange: only
// the owner (id 1) may grant ADMIN.
func canMakePermissionsChange(permissions int, requester models.User) bool {
	return permissions&models.PermissionAdmin != models.PermissionAdmin || requester.ID == 1
}

func publicUserWithRequestCount(ctx context.Context, pool *pgxpool.Pool, u models.User) models.PublicUser {
	public := u.Public()
	if count, err := db.GetUserRequestCount(ctx, pool, u.ID); err == nil {
		public.RequestCount = count
	}
	return public
}

type userResultsResponse struct {
	PageInfo struct {
		Pages   int `json:"pages"`
		Page    int `json:"page"`
		Results int `json:"results"`
	} `json:"pageInfo"`
	Results []models.PublicUser `json:"results"`
}

// handleListUsers implements GET /api/v1/user, mirroring Seerr's
// userRoutes.get('/', ...). Unlike upstream it needs MANAGE_USERS (see the
// route table): the list carries everyone's email and permissions.
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 10
	}
	skip, _ := strconv.Atoi(q.Get("skip"))

	users, total, err := db.ListUsers(r.Context(), s.DB, q.Get("q"), q.Get("sort"), q.Get("sortDirection"), skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve users.")
		return
	}

	var resp userResultsResponse
	for _, u := range users {
		resp.Results = append(resp.Results, publicUserWithRequestCount(r.Context(), s.DB, u))
	}
	if resp.Results == nil {
		resp.Results = []models.PublicUser{}
	}
	resp.PageInfo.Results = total
	resp.PageInfo.Page = skip/take + 1
	resp.PageInfo.Pages = (total + take - 1) / take
	writeJSON(w, http.StatusOK, resp)
}

type createUserBody struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// handleCreateUser implements POST /api/v1/user, mirroring Seerr's
// userRoutes.post('/', ...). Unlike upstream we always require an explicit
// password: there's no email-notification system to deliver a generated one.
func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var body createUserBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" || len(body.Password) < 8 {
		writeError(w, http.StatusBadRequest, "You must provide an email address and a password of at least 8 characters.")
		return
	}

	if _, err := db.GetUserByEmail(r.Context(), s.DB, body.Email); err == nil {
		writeError(w, http.StatusConflict, "User already exists with submitted email.")
		return
	} else if err != db.ErrNotFound {
		writeError(w, http.StatusInternalServerError, "Unable to create user.")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create user.")
		return
	}

	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create user.")
		return
	}

	created, err := db.CreateUser(r.Context(), s.DB, models.User{
		Email:       body.Email,
		Username:    body.Username,
		Password:    string(hash),
		UserType:    models.UserTypeLocal,
		Permissions: settings.DefaultPermissions,
		Avatar:      gravatarAvatarURL(body.Email),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create user.")
		return
	}
	writeJSON(w, http.StatusCreated, created.Public())
}

// handleGetUser implements GET /api/v1/user/{id}, mirroring Seerr's
// userRoutes.get('/:id', ...).
func (s *Server) handleGetUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid user ID.")
		return
	}
	target, err := db.GetUserByID(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "User not found.")
		return
	}
	viewer, _ := auth.UserFromContext(r.Context())
	public := redactUser(viewer, publicUserWithRequestCount(r.Context(), s.DB, target))
	if viewer.ID != target.ID && !viewer.HasPermission(models.PermissionManageUsers) {
		public.Permissions = 0
	}
	writeJSON(w, http.StatusOK, public)
}

// handleDeleteUser implements DELETE /api/v1/user/{id}, mirroring Seerr's
// userRoutes.delete('/:id', ...): the owner account can't be deleted, and
// only the owner may delete another admin.
func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid user ID.")
		return
	}
	target, err := db.GetUserByID(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "User not found.")
		return
	}
	if target.ID == 1 {
		writeError(w, http.StatusMethodNotAllowed, "This account cannot be deleted.")
		return
	}
	if target.HasPermission(models.PermissionAdmin) && user.ID != 1 {
		writeError(w, http.StatusMethodNotAllowed, "You cannot delete users with administrative privileges.")
		return
	}

	if err := db.DeleteUser(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Something went wrong deleting the user.")
		return
	}
	writeJSON(w, http.StatusOK, target.Public())
}

// handleUserRequests implements GET /api/v1/user/{id}/requests, mirroring
// Seerr's userRoutes.get('/:id/requests', ...).
func (s *Server) handleUserRequests(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid user ID.")
		return
	}
	if user.ID != id && !user.HasPermission(models.PermissionManageRequests) && !user.HasPermission(models.PermissionRequestView) {
		writeError(w, http.StatusForbidden, "You do not have permission to view this user's requests.")
		return
	}

	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 10
	}
	skip, _ := strconv.Atoi(q.Get("skip"))
	filter := q.Get("filter")
	if filter == "" {
		filter = "all"
	}

	requests, total, err := db.ListRequests(r.Context(), s.DB, filter, "all", "added", "desc", id, skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve requests.")
		return
	}
	var resp requestResultsResponse
	resp.Results = redactRequests(r.Context(), requests)
	if resp.Results == nil {
		resp.Results = []models.MediaRequest{}
	}
	resp.PageInfo.Results = total
	resp.PageInfo.Page = skip/take + 1
	if take > 0 {
		resp.PageInfo.Pages = (total + take - 1) / take
	}
	writeJSON(w, http.StatusOK, resp)
}

type updateUserSettingsBody struct {
	Username         string `json:"username"`
	Email            string `json:"email"`
	Locale           string `json:"locale"`
	DiscoverRegion   string `json:"discoverRegion"`
	OriginalLanguage string `json:"originalLanguage"`
	StreamingRegion  string `json:"streamingRegion"`
}

func userSettingsGeneralResponse(u models.User) map[string]any {
	return map[string]any{
		"username":         u.Username,
		"email":            u.Email,
		"locale":           u.Locale,
		"discoverRegion":   u.DiscoverRegion,
		"originalLanguage": u.OriginalLanguage,
		"streamingRegion":  u.StreamingRegion,
	}
}

// handleGetUserSettings implements GET /api/v1/user/{id}/settings/main
// (self or MANAGE_USERS), returning the subset of upstream's
// UserSettingsGeneralResponse we support (username/email/Discover prefs;
// quota and watchlist-sync fields are out of scope, with no Radarr/Sonarr
// quota or Plex-watchlist-sync feature in this rewrite).
func (s *Server) handleGetUserSettings(w http.ResponseWriter, r *http.Request) {
	_, target, ok := s.loadOwnOrManagedUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, userSettingsGeneralResponse(target))
}

// handleUpdateUserSettings implements POST /api/v1/user/{id}/settings/main
// (self or MANAGE_USERS). Plex and Jellyfin users keep their media-server-
// synced email; only local accounts may change it here, matching upstream's
// "if user type isn't Plex" rule, generalized to cover both server types.
func (s *Server) handleUpdateUserSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}
	id, target, ok := s.loadOwnOrManagedUser(w, r)
	if !ok {
		return
	}
	if target.ID == 1 && user.ID != 1 {
		writeError(w, http.StatusForbidden, "You do not have permission to modify this user's settings.")
		return
	}
	if !canModifyUser(target, user) {
		writeError(w, http.StatusForbidden, "You do not have permission to modify this user's settings.")
		return
	}

	var body updateUserSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}

	email := target.Email
	if target.UserType == models.UserTypeLocal && body.Email != "" {
		email = body.Email
	}
	if existing, err := db.GetUserByEmail(r.Context(), s.DB, email); err == nil && existing.ID != target.ID {
		writeError(w, http.StatusBadRequest, "This email address is already in use by another account.")
		return
	}

	updated, err := db.UpdateUserProfile(r.Context(), s.DB, id, body.Username, email, body.Locale, body.DiscoverRegion, body.OriginalLanguage, body.StreamingRegion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update user settings.")
		return
	}
	writeJSON(w, http.StatusOK, userSettingsGeneralResponse(updated))
}

// handleGetUserPasswordStatus implements GET /api/v1/user/{id}/settings/password.
func (s *Server) handleGetUserPasswordStatus(w http.ResponseWriter, r *http.Request) {
	_, target, ok := s.loadOwnOrManagedUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"hasPassword": target.Password != ""})
}

type updatePasswordBody struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// handleUpdateUserPassword implements POST /api/v1/user/{id}/settings/password,
// mirroring Seerr's usersettings POST /password: MANAGE_USERS changing
// someone else's password skips the current-password check; changing your
// own requires it, if a password is already set.
func (s *Server) handleUpdateUserPassword(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}
	id, target, ok := s.loadOwnOrManagedUser(w, r)
	if !ok {
		return
	}

	var body updatePasswordBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "Password must be at least 8 characters.")
		return
	}

	if (target.ID == 1 && user.ID != 1) ||
		(target.HasPermission(models.PermissionAdmin) && target.ID != user.ID && user.ID != 1) {
		writeError(w, http.StatusForbidden, "You do not have permission to modify this user's password.")
		return
	}

	isAdminOverride := user.HasPermission(models.PermissionManageUsers) && user.ID != target.ID
	if !isAdminOverride {
		if target.Password != "" &&
			bcrypt.CompareHashAndPassword([]byte(target.Password), []byte(body.CurrentPassword)) != nil {
			writeError(w, http.StatusForbidden, "Current password is invalid.")
			return
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update password.")
		return
	}
	// Signs the user out everywhere else; the session making the change stays.
	if err := db.UpdateUserPassword(r.Context(), s.DB, id, string(hash), auth.SessionIDFromRequest(r)); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update password.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetUserPermissions implements GET /api/v1/user/{id}/settings/permissions
// (MANAGE_USERS only).
func (s *Server) handleGetUserPermissions(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid user ID.")
		return
	}
	target, err := db.GetUserByID(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "User not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"permissions": target.Permissions})
}

type updatePermissionsBody struct {
	Permissions int `json:"permissions"`
}

// handleUpdateUserPermissions implements POST /api/v1/user/{id}/settings/permissions
// (MANAGE_USERS only), mirroring Seerr's usersettings POST /permissions: the
// owner's permissions can't be changed, nobody can change their own, only
// the owner may change another admin's, and only the owner may grant ADMIN.
func (s *Server) handleUpdateUserPermissions(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid user ID.")
		return
	}
	target, err := db.GetUserByID(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "User not found.")
		return
	}
	if target.ID == 1 || user.ID == target.ID {
		writeError(w, http.StatusForbidden, "You do not have permission to modify this user.")
		return
	}
	if !canModifyUser(target, user) {
		writeError(w, http.StatusForbidden, "You do not have permission to modify this user.")
		return
	}

	var body updatePermissionsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if !canMakePermissionsChange(body.Permissions, user) {
		writeError(w, http.StatusForbidden, "You do not have permission to grant this level of access.")
		return
	}

	updated, err := db.UpdateUserPermissions(r.Context(), s.DB, id, body.Permissions)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update permissions.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"permissions": updated.Permissions})
}

// loadOwnOrManagedUser loads the {id} user and enforces that the caller is
// either that user or has MANAGE_USERS, mirroring upstream's
// isOwnProfileOrAdmin() middleware. Writes a response and returns ok=false
// on any failure.
func (s *Server) loadOwnOrManagedUser(w http.ResponseWriter, r *http.Request) (int, models.User, bool) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return 0, models.User{}, false
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid user ID.")
		return 0, models.User{}, false
	}
	if user.ID != id && !user.HasPermission(models.PermissionManageUsers) {
		writeError(w, http.StatusForbidden, "You do not have permission to view this user's settings.")
		return 0, models.User{}, false
	}
	target, err := db.GetUserByID(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "User not found.")
		return 0, models.User{}, false
	}
	return id, target, true
}

// maskedToken mirrors upstream's constants/user.ts: a saved secret (access
// token, key) is returned to the client as this placeholder, never the
// real value, and POST leaves the stored value alone when it's echoed back
// unchanged.
const maskedToken = "****************"

type userNotificationSettingsResponse struct {
	EmailEnabled             bool           `json:"emailEnabled"`
	DiscordEnabled           bool           `json:"discordEnabled"`
	DiscordEnabledTypes      int            `json:"discordEnabledTypes"`
	DiscordIDs               []string       `json:"discordIds"`
	PushbulletAccessToken    string         `json:"pushbulletAccessToken,omitempty"`
	PushoverApplicationToken string         `json:"pushoverApplicationToken,omitempty"`
	PushoverUserKey          string         `json:"pushoverUserKey,omitempty"`
	PushoverSound            string         `json:"pushoverSound,omitempty"`
	TelegramEnabled          bool           `json:"telegramEnabled"`
	TelegramBotUsername      string         `json:"telegramBotUsername,omitempty"`
	TelegramChatID           string         `json:"telegramChatId,omitempty"`
	TelegramMessageThreadID  string         `json:"telegramMessageThreadId,omitempty"`
	TelegramSendSilently     bool           `json:"telegramSendSilently"`
	WebPushEnabled           bool           `json:"webPushEnabled"`
	NotificationTypes        map[string]int `json:"notificationTypes"`
}

// handleGetUserNotificationSettings implements GET /api/v1/user/{id}/settings/notifications.
func (s *Server) handleGetUserNotificationSettings(w http.ResponseWriter, r *http.Request) {
	_, target, ok := s.loadOwnOrManagedUser(w, r)
	if !ok {
		return
	}
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	us, err := db.GetUserNotificationSettings(r.Context(), s.DB, target.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load notification settings.")
		return
	}

	resp := userNotificationSettingsResponse{
		EmailEnabled:            settings.Notifications.Email.Enabled,
		DiscordEnabled:          settings.Notifications.Discord.Enabled && settings.Notifications.Discord.EnableMentions,
		DiscordIDs:              us.DiscordIDs,
		PushoverSound:           us.PushoverSound,
		TelegramEnabled:         settings.Notifications.Telegram.Enabled,
		TelegramBotUsername:     settings.Notifications.Telegram.BotUsername,
		TelegramChatID:          us.TelegramChatID,
		TelegramMessageThreadID: us.TelegramMessageThreadID,
		TelegramSendSilently:    us.TelegramSendSilently,
		WebPushEnabled:          settings.Notifications.WebPush.Enabled,
		NotificationTypes:       us.NotificationTypes,
	}
	if resp.DiscordEnabled {
		resp.DiscordEnabledTypes = settings.Notifications.Discord.Types
	}
	if us.PushbulletAccessToken != "" {
		resp.PushbulletAccessToken = maskedToken
	}
	if us.PushoverApplicationToken != "" {
		resp.PushoverApplicationToken = maskedToken
	}
	if us.PushoverUserKey != "" {
		resp.PushoverUserKey = maskedToken
	}
	writeJSON(w, http.StatusOK, resp)
}

type updateUserNotificationSettingsBody struct {
	DiscordIDs               []string       `json:"discordIds"`
	PushbulletAccessToken    string         `json:"pushbulletAccessToken"`
	PushoverApplicationToken string         `json:"pushoverApplicationToken"`
	PushoverUserKey          string         `json:"pushoverUserKey"`
	PushoverSound            string         `json:"pushoverSound"`
	TelegramChatID           *string        `json:"telegramChatId"`
	TelegramMessageThreadID  *string        `json:"telegramMessageThreadId"`
	TelegramSendSilently     *bool          `json:"telegramSendSilently"`
	NotificationTypes        map[string]int `json:"notificationTypes"`
}

func valueOr[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}

// mergeNotificationTypes keeps the other agents' choices: each settings tab
// sends only its own.
func mergeNotificationTypes(existing, update map[string]int) map[string]int {
	merged := map[string]int{}
	for agent, types := range existing {
		merged[agent] = types
	}
	for agent, types := range update {
		merged[agent] = types
	}
	return merged
}

// handleUpdateUserNotificationSettings implements POST /api/v1/user/{id}/settings/notifications.
func (s *Server) handleUpdateUserNotificationSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}
	id, target, ok := s.loadOwnOrManagedUser(w, r)
	if !ok {
		return
	}
	if target.ID == 1 && user.ID != 1 {
		writeError(w, http.StatusForbidden, "You do not have permission to modify this user's settings.")
		return
	}
	if !canModifyUser(target, user) {
		writeError(w, http.StatusForbidden, "You do not have permission to modify this user's settings.")
		return
	}

	var body updateUserNotificationSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}

	existing, err := db.GetUserNotificationSettings(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load notification settings.")
		return
	}

	discordIDs := []string{}
	for _, d := range body.DiscordIDs {
		if d != "" {
			discordIDs = append(discordIDs, d)
		}
	}

	updated := db.UserNotificationSettings{
		DiscordIDs:               discordIDs,
		PushbulletAccessToken:    existing.PushbulletAccessToken,
		PushoverApplicationToken: existing.PushoverApplicationToken,
		PushoverUserKey:          existing.PushoverUserKey,
		PushoverSound:            body.PushoverSound,
		// Not every tab sends the Telegram fields; absent means unchanged.
		TelegramChatID:           valueOr(body.TelegramChatID, existing.TelegramChatID),
		TelegramMessageThreadID:  valueOr(body.TelegramMessageThreadID, existing.TelegramMessageThreadID),
		TelegramSendSilently:     valueOr(body.TelegramSendSilently, existing.TelegramSendSilently),
		NotificationTypes:        mergeNotificationTypes(existing.NotificationTypes, body.NotificationTypes),
	}
	if body.PushbulletAccessToken != maskedToken {
		updated.PushbulletAccessToken = body.PushbulletAccessToken
	}
	if body.PushoverApplicationToken != maskedToken {
		updated.PushoverApplicationToken = body.PushoverApplicationToken
	}
	if body.PushoverUserKey != maskedToken {
		updated.PushoverUserKey = body.PushoverUserKey
	}
	if updated.NotificationTypes == nil {
		updated.NotificationTypes = map[string]int{}
	}

	if err := db.UpdateUserNotificationSettings(r.Context(), s.DB, id, updated); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save notification settings.")
		return
	}

	resp := map[string]any{
		"discordIds":              updated.DiscordIDs,
		"pushoverSound":           updated.PushoverSound,
		"telegramChatId":          updated.TelegramChatID,
		"telegramMessageThreadId": updated.TelegramMessageThreadID,
		"telegramSendSilently":    updated.TelegramSendSilently,
		"notificationTypes":       updated.NotificationTypes,
	}
	if updated.PushbulletAccessToken != "" {
		resp["pushbulletAccessToken"] = maskedToken
	}
	if updated.PushoverApplicationToken != "" {
		resp["pushoverApplicationToken"] = maskedToken
	}
	if updated.PushoverUserKey != "" {
		resp["pushoverUserKey"] = maskedToken
	}
	writeJSON(w, http.StatusOK, resp)
}
