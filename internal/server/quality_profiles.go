// Quality profiles. The request side follows Seerr (MIT, https://github.com/seerr-team/seerr): the profile
// choice of AdvancedRequester (src/components/RequestModal/AdvancedRequester), the profileId of a request and
// the "Profile" line of RequestItem. Seerr takes profiles from a Radarr or Sonarr server; Castrarium has none
// of those, so the profiles are its own, managed in Settings. The code is written anew. See
// THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"castrarium/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (d *discoverAPI) qualityRoutes(mux *http.ServeMux) {
	h := func(f http.HandlerFunc, perms ...auth.Permission) http.Handler { return need(f, perms...) }
	mux.Handle("GET /api/v1/qualityprofile", h(d.listProfiles))
	mux.Handle("POST /api/v1/qualityprofile", h(d.createProfile, auth.ManageSettings))
	mux.Handle("PUT /api/v1/qualityprofile/{id}", h(d.updateProfile, auth.ManageSettings))
	mux.Handle("DELETE /api/v1/qualityprofile/{id}", h(d.deleteProfile, auth.ManageSettings))
	mux.Handle("POST /api/v1/qualityprofile/{id}/default", h(d.defaultProfile, auth.ManageSettings))
}

type profileIn struct {
	MediaType string `json:"mediaType"`
	Name      string `json:"name"`
}

func profileName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && len(s) <= 100
}

// listProfiles is GET /qualityprofile?mediaType=movie|tv.
func (d *discoverAPI) listProfiles(w http.ResponseWriter, r *http.Request) {
	if !auth.HasAny(identityOf(r).User.Permissions, auth.ManageSettings, auth.ManageRequests, auth.RequestAdvanced) {
		writeErr(w, http.StatusForbidden, "You do not have permission to view quality profiles.")
		return
	}
	kind := r.URL.Query().Get("mediaType")
	rows, err := d.db.Query(r.Context(), `SELECT id, media_type, name, is_default FROM quality_profiles
		WHERE $1 = '' OR media_type = $1 ORDER BY media_type, lower(name)`, kind)
	if err != nil {
		d.dbFail(w, err, "read the quality profiles")
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var mt, name string
		var def bool
		if err := rows.Scan(&id, &mt, &name, &def); err != nil {
			d.dbFail(w, err, "read the quality profiles")
			return
		}
		out = append(out, map[string]any{"id": id, "mediaType": mt, "name": name, "isDefault": def})
	}
	writeJSON(w, http.StatusOK, out)
}

func (d *discoverAPI) profileErr(w http.ResponseWriter, err error, what string) {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		writeErr(w, http.StatusConflict, "A quality profile with that name already exists.")
		return
	}
	d.dbFail(w, err, what)
}

// createProfile is POST /qualityprofile. The first profile of a kind becomes its default.
func (d *discoverAPI) createProfile(w http.ResponseWriter, r *http.Request) {
	var in profileIn
	if !decode(w, r, &in) {
		return
	}
	name, ok := profileName(in.Name)
	if !validKind(in.MediaType) || !ok {
		writeErr(w, http.StatusBadRequest, "A quality profile needs a name (up to 100 characters) and a media type.")
		return
	}
	var id int64
	err := d.db.QueryRow(r.Context(), `INSERT INTO quality_profiles(media_type, name, is_default)
		VALUES($1,$2, NOT EXISTS(SELECT 1 FROM quality_profiles WHERE media_type=$1)) RETURNING id`, in.MediaType, name).Scan(&id)
	if err != nil {
		d.profileErr(w, err, "create the quality profile")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// updateProfile is PUT /qualityprofile/{id}: rename.
func (d *discoverAPI) updateProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var in profileIn
	if !decode(w, r, &in) {
		return
	}
	name, valid := profileName(in.Name)
	if !valid {
		writeErr(w, http.StatusBadRequest, "A quality profile needs a name (up to 100 characters).")
		return
	}
	tag, err := d.db.Exec(r.Context(), `UPDATE quality_profiles SET name=$2, updated_at=now() WHERE id=$1`, id, name)
	if err != nil {
		d.profileErr(w, err, "update the quality profile")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "Quality profile not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// defaultProfile is POST /qualityprofile/{id}/default: the profile new requests of its kind get.
func (d *discoverAPI) defaultProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := d.db.Begin(ctx)
	if err != nil {
		d.dbFail(w, err, "set the default profile")
		return
	}
	defer tx.Rollback(ctx)
	var kind string
	if err := tx.QueryRow(ctx, `SELECT media_type FROM quality_profiles WHERE id=$1`, id).Scan(&kind); err != nil {
		writeErr(w, http.StatusNotFound, "Quality profile not found.")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE quality_profiles SET is_default = false WHERE media_type=$1 AND is_default`, kind); err != nil {
		d.dbFail(w, err, "set the default profile")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE quality_profiles SET is_default = true, updated_at=now() WHERE id=$1`, id); err != nil {
		d.dbFail(w, err, "set the default profile")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		d.dbFail(w, err, "set the default profile")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// deleteProfile is DELETE /qualityprofile/{id}. Requests that used it keep no profile; if it was the default,
// another profile of the kind takes over.
func (d *discoverAPI) deleteProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := d.db.Begin(ctx)
	if err != nil {
		d.dbFail(w, err, "delete the quality profile")
		return
	}
	defer tx.Rollback(ctx)
	var kind string
	var wasDefault bool
	if err := tx.QueryRow(ctx, `DELETE FROM quality_profiles WHERE id=$1 RETURNING media_type, is_default`, id).Scan(&kind, &wasDefault); err != nil {
		writeErr(w, http.StatusNotFound, "Quality profile not found.")
		return
	}
	if wasDefault {
		if _, err := tx.Exec(ctx, `UPDATE quality_profiles SET is_default = true WHERE id = (SELECT id FROM quality_profiles WHERE media_type=$1 ORDER BY lower(name) LIMIT 1)`, kind); err != nil {
			d.dbFail(w, err, "delete the quality profile")
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		d.dbFail(w, err, "delete the quality profile")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// profileFor picks the profile for a request: the one asked for (which must exist for the kind) or the
// kind's default. 0 means none.
func (d *discoverAPI) profileFor(ctx context.Context, kind string, asked int64) (int64, bool, error) {
	var id int64
	var err error
	if asked > 0 {
		err = d.db.QueryRow(ctx, `SELECT id FROM quality_profiles WHERE id=$1 AND media_type=$2`, asked, kind).Scan(&id)
	} else {
		err = d.db.QueryRow(ctx, `SELECT id FROM quality_profiles WHERE media_type=$1 AND is_default`, kind).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, true, nil
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// canChooseProfile is Seerr's rule for the advanced request fields.
func canChooseProfile(perms int64) bool { return auth.HasAny(perms, auth.ManageRequests, auth.RequestAdvanced) }

// checkProfile is the message for a profile id that a library edit or import names and that does not exist
// for the kind ("tv" or "movie"); "" when it is fine or none is named.
func (d *discoverAPI) checkProfile(ctx context.Context, kind string, id int64) (string, error) {
	if id <= 0 {
		return "", nil
	}
	_, found, err := d.profileFor(ctx, kind, id)
	if err != nil {
		return "", err
	}
	if !found {
		return "That quality profile does not exist.", nil
	}
	return "", nil
}

// copyRequestProfile gives a library item that was just added from requests the profile its request asked for.
func (d *discoverAPI) copyRequestProfile(ctx context.Context, table, kind string, tmdbID, itemID int64) {
	_, _ = d.db.Exec(ctx, `UPDATE `+table+` SET profile_id = COALESCE((SELECT profile_id FROM media_requests WHERE media_type=$1 AND tmdb_id=$2
		AND status IN (2,5) AND profile_id IS NOT NULL ORDER BY id DESC LIMIT 1), profile_id) WHERE id=$3`, kind, tmdbID, itemID)
}

func nilIfZero(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
