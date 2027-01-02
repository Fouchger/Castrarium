package server

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/store"
)

func itoa(n int) string { return strconv.Itoa(n) }

// target loads the user named in the path. It writes the error response when it fails.
func (a *authAPI) target(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeErr(w, http.StatusNotFound, "user not found")
		return store.User{}, false
	}
	u, err := a.users.ByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return store.User{}, false
	}
	return u, true
}

// canManage applies Seerr's rules: you need MANAGE_USERS, only the owner may touch the owner,
// and only the owner may touch other administrators.
func canManage(actor, target store.User) bool {
	if !auth.Has(actor.Permissions, auth.ManageUsers) {
		return false
	}
	if actor.ID == store.OwnerID {
		return true
	}
	if target.ID == store.OwnerID {
		return false
	}
	if target.Permissions&int64(auth.Admin) != 0 && target.ID != actor.ID {
		return false
	}
	return true
}

func isSelf(r *http.Request, target store.User) bool { return identityOf(r).User.ID == target.ID }

func (a *authAPI) listUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	skip, _ := strconv.Atoi(q.Get("skip"))
	if take < 1 || take > 100 {
		take = 10
	}
	if skip < 0 {
		skip = 0
	}
	sort := q.Get("sort")
	switch sort {
	case "created", "updated", "displayname", "requests", "usertype", "role":
	default:
		sort = "created"
	}
	opts := store.ListOpts{Q: q.Get("q"), Sort: sort, Take: take, Skip: skip}
	if d := q.Get("sortDirection"); d == "asc" || d == "desc" {
		desc := d == "desc"
		opts.Desc = &desc
	}
	list, total, err := a.users.List(r.Context(), opts)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to list users")
		return
	}
	out := make([]userView, len(list))
	for i, u := range list {
		out[i] = view(u)
	}
	ptrs := make([]*userView, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	a.withRequestCounts(r.Context(), ptrs...)
	pages := int((total + int64(take) - 1) / int64(take))
	writeJSON(w, http.StatusOK, map[string]any{
		"pageInfo": map[string]int64{"pages": int64(pages), "pageSize": int64(take), "results": total, "page": int64(skip/take) + 1},
		"results":  out,
	})
}

func (a *authAPI) createUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email, Username, Password string
		Generate                  bool // Automatically Generate Password: the server picks one and e-mails it
	}
	if !decode(w, r, &body) {
		return
	}
	body.Email = store.NormalizeEmail(body.Email)
	if !validEmail(body.Email) {
		writeErr(w, http.StatusBadRequest, "a valid email address is required")
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	if len(body.Username) > 100 {
		writeErr(w, http.StatusBadRequest, "username is too long")
		return
	}
	m, err := a.settings.Main(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	var notify accountMailer
	if body.Generate {
		am, ok := a.mailer.(accountMailer)
		if !ok || !a.mailer.Configured() || m.ApplicationURL == "" {
			writeErr(w, http.StatusBadRequest, "set the application URL and switch on e-mail notifications to generate passwords")
			return
		}
		notify = am
		pw, err := auth.RandomToken(12)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to create the user")
			return
		}
		body.Password = pw
	}
	if err := auth.CheckPolicy(body.Password); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to create the user")
		return
	}
	u, err := a.users.Create(r.Context(), store.User{
		Email: body.Email, Username: body.Username, PasswordHash: hash,
		UserType: store.UserTypeLocal, Permissions: m.DefaultPermissions,
	})
	if err == store.ErrEmailTaken {
		writeErr(w, http.StatusConflict, "that email address is already in use")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to create the user")
		return
	}
	if notify != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := notify.SendNewAccount(ctx, u.Email, u.Email, body.Password, strings.TrimRight(m.ApplicationURL, "/")); err != nil {
			// nobody knows the generated password, so an account that could not be told of it is not kept
			_ = a.users.Delete(r.Context(), u.ID)
			a.log.Error("sending the new account e-mail", "err", err)
			writeErr(w, http.StatusBadGateway, "the e-mail with the password could not be sent; the user was not created")
			return
		}
	}
	writeJSON(w, http.StatusCreated, view(u))
}

func (a *authAPI) getUser(w http.ResponseWriter, r *http.Request) {
	u, ok := a.target(w, r)
	if !ok {
		return
	}
	v := view(u)
	a.withRequestCounts(r.Context(), &v)
	if !isSelf(r, u) && !auth.Has(identityOf(r).User.Permissions, auth.ManageUsers) {
		v.Email = "" // the profile page is open to every signed-in user, but addresses are not
	}
	writeJSON(w, http.StatusOK, v)
}

// permissionChange checks whether actor may set target's permissions to want.
func permissionChange(actor, target store.User, want int64) (string, bool) {
	if target.ID == store.OwnerID {
		return "the owner's permissions cannot be changed", false
	}
	if actor.ID == target.ID {
		return "you cannot change your own permissions", false
	}
	if !canManage(actor, target) {
		return "only the owner can change an administrator", false
	}
	if want&int64(auth.Admin) != 0 && !auth.Has(actor.Permissions, auth.Admin) {
		return "only an administrator can grant administrator rights", false
	}
	return "", true
}

func (a *authAPI) updateUser(w http.ResponseWriter, r *http.Request) {
	u, ok := a.target(w, r)
	if !ok {
		return
	}
	var body struct {
		Permissions *int64  `json:"permissions"`
		Username    *string `json:"username"`
	}
	if !decode(w, r, &body) {
		return
	}
	actor := identityOf(r).User
	if !canManage(actor, u) {
		writeErr(w, http.StatusForbidden, "only the owner can change this user")
		return
	}
	ctx := r.Context()
	if body.Permissions != nil {
		want := auth.Sanitize(*body.Permissions)
		if msg, ok := permissionChange(actor, u, want); !ok {
			writeErr(w, http.StatusForbidden, msg)
			return
		}
		if err := a.users.SetPermissions(ctx, u.ID, want); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save")
			return
		}
	}
	if body.Username != nil {
		name := strings.TrimSpace(*body.Username)
		if len(name) > 100 {
			writeErr(w, http.StatusBadRequest, "username is too long")
			return
		}
		if err := a.users.SetUsername(ctx, u.ID, name); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save")
			return
		}
	}
	nu, _ := a.users.ByID(ctx, u.ID)
	writeJSON(w, http.StatusOK, view(nu))
}

func (a *authAPI) bulkUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs         []int64 `json:"ids"`
		Permissions int64   `json:"permissions"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > 500 {
		writeErr(w, http.StatusBadRequest, "choose between 1 and 500 users")
		return
	}
	want := auth.Sanitize(body.Permissions)
	actor := identityOf(r).User
	ctx := r.Context()
	out := []userView{}
	for _, id := range body.IDs {
		u, err := a.users.ByID(ctx, id)
		if err != nil {
			continue
		}
		if _, ok := permissionChange(actor, u, want); !ok {
			continue // the owner, yourself and protected administrators are skipped, as in Seerr
		}
		if a.users.SetPermissions(ctx, id, want) == nil {
			u.Permissions = want
			out = append(out, view(u))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *authAPI) deleteUser(w http.ResponseWriter, r *http.Request) {
	u, ok := a.target(w, r)
	if !ok {
		return
	}
	actor := identityOf(r).User
	switch {
	case u.ID == store.OwnerID:
		writeErr(w, http.StatusForbidden, "the owner cannot be deleted")
		return
	case u.ID == actor.ID:
		writeErr(w, http.StatusForbidden, "you cannot delete your own account")
		return
	case !canManage(actor, u):
		writeErr(w, http.StatusForbidden, "only the owner can delete an administrator")
		return
	}
	ctx := r.Context()
	if err := a.users.Delete(ctx, u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to delete the user")
		return
	}
	_ = a.sessions.DestroyAll(ctx, u.ID, "")
	writeJSON(w, http.StatusOK, view(u))
}

// ownProfile loads the user in the path and checks the caller is that user or may manage them.
func (a *authAPI) ownProfile(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, ok := a.target(w, r)
	if !ok {
		return u, false
	}
	if !isSelf(r, u) && !canManage(identityOf(r).User, u) {
		writeErr(w, http.StatusForbidden, "you do not have permission to do this")
		return u, false
	}
	return u, true
}

func (a *authAPI) passwordStatus(w http.ResponseWriter, r *http.Request) {
	if u, ok := a.ownProfile(w, r); ok {
		writeJSON(w, http.StatusOK, map[string]bool{"hasPassword": u.PasswordHash != ""})
	}
}

func (a *authAPI) changePassword(w http.ResponseWriter, r *http.Request) {
	u, ok := a.ownProfile(w, r)
	if !ok {
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	self := isSelf(r, u)
	if err := auth.CheckPolicy(body.NewPassword); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if self && u.PasswordHash != "" {
		key := "pw:" + itoa(int(u.ID))
		if wait, blocked := a.login.Blocked(ctx, key); blocked {
			a.tooMany(w, wait)
			return
		}
		if !auth.VerifyPassword(body.CurrentPassword, u.PasswordHash) {
			a.login.Fail(ctx, key)
			writeErr(w, http.StatusForbidden, "the current password is not correct")
			return
		}
		a.login.Reset(ctx, key)
	}
	hash, err := auth.HashPassword(body.NewPassword)
	if err == nil {
		err = a.users.SetPasswordHash(ctx, u.ID, hash)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to change the password")
		return
	}
	keep := ""
	if self {
		keep = identityOf(r).SessionID // a password change ends every other session
	}
	_ = a.sessions.DestroyAll(ctx, u.ID, keep)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

var (
	reLocale   = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,4})?$`)
	reRegion   = regexp.MustCompile(`^[A-Z]{2}$`)
	reLanguage = regexp.MustCompile(`^[a-z]{2,3}$`)
)

func (a *authAPI) getUserSettings(w http.ResponseWriter, r *http.Request) {
	u, ok := a.ownProfile(w, r)
	if !ok {
		return
	}
	us, err := a.users.Settings(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	out := map[string]any{
		"username": u.Username, "email": u.Email, "locale": us.Locale, "discoverRegion": us.DiscoverRegion,
		"streamingRegion": us.StreamingRegion, "originalLanguage": us.OriginalLanguage,
		"watchlistSyncMovies": us.WatchlistSyncMovies, "watchlistSyncTv": us.WatchlistSyncTV,
		"movieQuotaLimit": u.MovieQuotaLimit, "movieQuotaDays": u.MovieQuotaDays, "tvQuotaLimit": u.TVQuotaLimit, "tvQuotaDays": u.TVQuotaDays,
	}
	// The global limits are shown beside an unset override, as in Seerr.
	def := store.DefaultMain().DefaultQuotas
	if m, err := a.settings.Main(r.Context()); err == nil {
		def = m.DefaultQuotas
	}
	out["globalMovieQuotaLimit"], out["globalMovieQuotaDays"] = def.Movie.Limit, def.Movie.Days
	out["globalTvQuotaLimit"], out["globalTvQuotaDays"] = def.TV.Limit, def.TV.Days
	writeJSON(w, http.StatusOK, out)
}

func (a *authAPI) saveUserSettings(w http.ResponseWriter, r *http.Request) {
	u, ok := a.ownProfile(w, r)
	if !ok {
		return
	}
	var body struct {
		Username            *string `json:"username"`
		Email               string  `json:"email"`
		Locale              string  `json:"locale"`
		DiscoverRegion      string  `json:"discoverRegion"`
		StreamingRegion     string  `json:"streamingRegion"`
		OriginalLanguage    string  `json:"originalLanguage"`
		WatchlistSyncMovies bool    `json:"watchlistSyncMovies"`
		WatchlistSyncTV     bool    `json:"watchlistSyncTv"`
		MovieQuotaLimit     *int    `json:"movieQuotaLimit"`
		MovieQuotaDays      *int    `json:"movieQuotaDays"`
		TVQuotaLimit        *int    `json:"tvQuotaLimit"`
		TVQuotaDays         *int    `json:"tvQuotaDays"`
	}
	if !decode(w, r, &body) {
		return
	}
	for _, v := range []*int{body.MovieQuotaLimit, body.MovieQuotaDays, body.TVQuotaLimit, body.TVQuotaDays} {
		if v != nil && (*v < 0 || *v > 100) {
			writeErr(w, http.StatusBadRequest, "request limits must be between 0 and 100")
			return
		}
	}
	bad := func(v string, re *regexp.Regexp) bool { return v != "" && !re.MatchString(v) }
	if bad(body.Locale, reLocale) || bad(body.DiscoverRegion, reRegion) ||
		bad(body.StreamingRegion, reRegion) || bad(body.OriginalLanguage, reLanguage) {
		writeErr(w, http.StatusBadRequest, "invalid locale, region or language")
		return
	}
	ctx := r.Context()
	name := ""
	if body.Username != nil {
		name = strings.TrimSpace(*body.Username)
		if len(name) > 100 {
			writeErr(w, http.StatusBadRequest, "username is too long")
			return
		}
	}
	// Plex accounts take their address from plex.tv. An empty address leaves the current one, as in Seerr.
	// The address is checked first so a refused address does not leave a half-saved form behind.
	if em := store.NormalizeEmail(body.Email); em != "" && u.UserType != store.UserTypePlex && em != u.Email {
		if !validEmail(em) {
			writeErr(w, http.StatusBadRequest, "a valid email address is required")
			return
		}
		if err := a.users.SetEmail(ctx, u.ID, em); err == store.ErrEmailTaken {
			writeErr(w, http.StatusBadRequest, "INVALID_EMAIL")
			return
		} else if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save")
			return
		}
	}
	if body.Username != nil {
		if err := a.users.SetUsername(ctx, u.ID, name); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save")
			return
		}
	}
	err := a.users.SaveSettings(ctx, u.ID, store.UserSettings{Locale: body.Locale, DiscoverRegion: body.DiscoverRegion,
		StreamingRegion: body.StreamingRegion, OriginalLanguage: body.OriginalLanguage,
		WatchlistSyncMovies: body.WatchlistSyncMovies, WatchlistSyncTV: body.WatchlistSyncTV})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	// Seerr: a user's own limits are changed only by someone else, and only for a user who is not exempt from limits.
	if who := identityOf(r).User; who.ID != u.ID && auth.HasAny(who.Permissions, auth.ManageUsers) && !auth.HasAny(u.Permissions, auth.ManageUsers) {
		if err := a.users.SetQuotas(ctx, u.ID, body.MovieQuotaLimit, body.MovieQuotaDays, body.TVQuotaLimit, body.TVQuotaDays); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save")
			return
		}
	}
	a.getUserSettings(w, r)
}

// getUserPermissions is GET /user/{id}/settings/permissions.
func (a *authAPI) getUserPermissions(w http.ResponseWriter, r *http.Request) {
	u, ok := a.target(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"permissions": u.Permissions})
}

// saveUserPermissions is POST /user/{id}/settings/permissions: the same rules as PUT /user/{id}.
func (a *authAPI) saveUserPermissions(w http.ResponseWriter, r *http.Request) {
	u, ok := a.target(w, r)
	if !ok {
		return
	}
	var body struct {
		Permissions int64 `json:"permissions"`
	}
	if !decode(w, r, &body) {
		return
	}
	want := auth.Sanitize(body.Permissions)
	if msg, ok := permissionChange(identityOf(r).User, u, want); !ok {
		writeErr(w, http.StatusForbidden, msg)
		return
	}
	if err := a.users.SetPermissions(r.Context(), u.ID, want); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"permissions": want})
}

// unlinkAccount is DELETE /user/{id}/settings/linked-accounts/{provider}: the account becomes a
// local one. It needs a local password, or the person could not sign in afterwards.
func (a *authAPI) unlinkAccount(w http.ResponseWriter, r *http.Request) {
	u, ok := a.ownProfile(w, r)
	if !ok {
		return
	}
	provider := r.PathValue("provider")
	if provider != "plex" && provider != "jellyfin" {
		writeErr(w, http.StatusNotFound, "unknown account type")
		return
	}
	switch {
	case u.ID == store.OwnerID:
		writeErr(w, http.StatusBadRequest, "Cannot unlink media server accounts for the primary administrator.")
		return
	case u.PasswordHash == "":
		writeErr(w, http.StatusBadRequest, "User does not have a local email or password set.")
		return
	}
	if err := a.users.Unlink(r.Context(), u.ID, provider); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to unlink the account")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// withRequestCounts fills in how many requests each user has made (Seerr's requestCount).
func (a *authAPI) withRequestCounts(ctx context.Context, vs ...*userView) {
	if len(vs) == 0 {
		return
	}
	ids := make([]int64, len(vs))
	for i, v := range vs {
		ids[i] = v.ID
	}
	counts, err := a.users.RequestCounts(ctx, ids)
	if err != nil {
		return
	}
	for _, v := range vs {
		v.RequestCount = counts[v.ID]
	}
}
