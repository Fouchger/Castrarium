package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ListQualityProfiles returns every quality profile, the default (if any)
// first.
func ListQualityProfiles(ctx context.Context, pool *pgxpool.Pool) ([]models.QualityProfile, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, name, cutoff, is_default FROM quality_profile
		ORDER BY is_default DESC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.QualityProfile
	for rows.Next() {
		var p models.QualityProfile
		if err := rows.Scan(&p.ID, &p.Name, &p.Cutoff, &p.IsDefault); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetQualityProfile looks up a single profile by id.
func GetQualityProfile(ctx context.Context, pool *pgxpool.Pool, id int) (models.QualityProfile, error) {
	var p models.QualityProfile
	err := pool.QueryRow(ctx, `SELECT id, name, cutoff, is_default FROM quality_profile WHERE id = $1`, id).
		Scan(&p.ID, &p.Name, &p.Cutoff, &p.IsDefault)
	if err == pgx.ErrNoRows {
		return models.QualityProfile{}, ErrNotFound
	}
	return p, err
}

// DefaultQualityProfileID returns the id of the profile marked is_default,
// or the first profile if none is marked (the migration always seeds one
// default, so this is a defensive fallback only).
func DefaultQualityProfileID(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var id int
	err := pool.QueryRow(ctx, `
		SELECT id FROM quality_profile ORDER BY is_default DESC, id ASC LIMIT 1
	`).Scan(&id)
	return id, err
}
