package db

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrExternalMountExists is returned by AddExternalMount for a name
// already registered.
var ErrExternalMountExists = errors.New("external mount already exists")

// AddExternalMount registers a new host-folder mapping. Returns
// ErrExternalMountExists if name is already taken.
func AddExternalMount(ctx context.Context, pool *pgxpool.Pool, m models.ExternalMount) (models.ExternalMount, error) {
	var out models.ExternalMount
	err := pool.QueryRow(ctx,
		`INSERT INTO external_mount (name, host_path, mount_app, mount_qbittorrent)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, name, host_path, mount_app, mount_qbittorrent`,
		m.Name, m.HostPath, m.MountApp, m.MountQbittorrent,
	).Scan(&out.ID, &out.Name, &out.HostPath, &out.MountApp, &out.MountQbittorrent)
	if isUniqueViolation(err) {
		return models.ExternalMount{}, ErrExternalMountExists
	}
	return out, err
}

// ListExternalMounts returns every registered host-folder mapping.
func ListExternalMounts(ctx context.Context, pool *pgxpool.Pool) ([]models.ExternalMount, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, name, host_path, mount_app, mount_qbittorrent FROM external_mount ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ExternalMount
	for rows.Next() {
		var m models.ExternalMount
		if err := rows.Scan(&m.ID, &m.Name, &m.HostPath, &m.MountApp, &m.MountQbittorrent); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetExternalMount returns a single mapping by id, for RemoveExternalMount
// callers that need to know which container(s) it was applied to before
// it's deleted (so they know what to recreate).
func GetExternalMount(ctx context.Context, pool *pgxpool.Pool, id int) (models.ExternalMount, error) {
	var m models.ExternalMount
	err := pool.QueryRow(ctx,
		`SELECT id, name, host_path, mount_app, mount_qbittorrent FROM external_mount WHERE id = $1`, id,
	).Scan(&m.ID, &m.Name, &m.HostPath, &m.MountApp, &m.MountQbittorrent)
	return m, err
}

// RemoveExternalMount deletes a registered mapping (does not touch
// anything on disk).
func RemoveExternalMount(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM external_mount WHERE id = $1`, id)
	return err
}

// upsertExternalMountFromEnv inserts a mapping if name doesn't exist yet,
// or does nothing if it does — never overwrites one the admin has since
// changed via the Settings page.
func upsertExternalMountFromEnv(ctx context.Context, pool *pgxpool.Pool, m models.ExternalMount) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO external_mount (name, host_path, mount_app, mount_qbittorrent)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (name) DO NOTHING`,
		m.Name, m.HostPath, m.MountApp, m.MountQbittorrent,
	)
	return err
}

// SyncExternalMountsFromEnv seeds mappings from CASTRARIUM_EXTERNAL_MOUNTS
// (see install.sh and .env.example), called once on every server startup
// (cmd/server/main.go). The format is semicolon-separated entries of
// name=hostpath=scope, where scope is "app", "qbittorrent", or
// "app,qbittorrent" — e.g.:
//
//	movies=/mnt/TB10a/movies=app,qbittorrent;music=/mnt/TB5a/music=qbittorrent
//
// Safe to re-run: existing mappings (by name) are left exactly as the
// admin last saved them in the Settings page, matching this project's
// "every run keeps it current, without clobbering what's already there"
// convention for env-seeded config (see CASTRARIUM_HOST_DIR in
// install.sh). An empty or unset env var is a no-op, not an error.
func SyncExternalMountsFromEnv(ctx context.Context, pool *pgxpool.Pool) error {
	raw := strings.TrimSpace(os.Getenv("CASTRARIUM_EXTERNAL_MOUNTS"))
	if raw == "" {
		return nil
	}
	for _, entry := range strings.Split(raw, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, "=", 3)
		if len(parts) != 3 {
			continue
		}
		name, hostPath, scope := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
		if name == "" || hostPath == "" {
			continue
		}
		m := models.ExternalMount{Name: name, HostPath: hostPath}
		for _, s := range strings.Split(scope, ",") {
			switch strings.TrimSpace(s) {
			case "app":
				m.MountApp = true
			case "qbittorrent":
				m.MountQbittorrent = true
			}
		}
		if !m.MountApp && !m.MountQbittorrent {
			continue
		}
		if err := upsertExternalMountFromEnv(ctx, pool, m); err != nil {
			return err
		}
	}
	return nil
}
