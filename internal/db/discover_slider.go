package db

import (
	"context"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSliderNotEditable mirrors upstream's refusal to change a built-in
// slider's type/title/data, or to update/delete a slider that doesn't exist.
var ErrSliderNotEditable = errors.New("slider not found or cannot be modified")

// BootstrapDiscoverSliders seeds the built-in sliders on first run, the Go
// equivalent of DiscoverSlider.bootstrapSliders. Safe to call on every
// startup: it only inserts a built-in slider type that isn't present yet.
func BootstrapDiscoverSliders(ctx context.Context, pool *pgxpool.Pool) error {
	for order, sliderType := range models.DefaultDiscoverSliders {
		var exists bool
		err := pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM discover_slider WHERE type = $1 AND is_built_in = true)`,
			sliderType,
		).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO discover_slider (type, "order", is_built_in, enabled)
			VALUES ($1, $2, true, true)`,
			sliderType, order,
		); err != nil {
			return err
		}
	}
	return nil
}

func scanDiscoverSlider(row pgx.Row) (models.DiscoverSlider, error) {
	var s models.DiscoverSlider
	err := row.Scan(&s.ID, &s.Type, &s.Order, &s.IsBuiltIn, &s.Enabled, &s.Title, &s.Data, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

const discoverSliderColumns = `id, type, "order", is_built_in, enabled, title, data, created_at, updated_at`

// ListDiscoverSliders returns every slider ordered the way the Discover
// page and the admin editor render them.
func ListDiscoverSliders(ctx context.Context, pool *pgxpool.Pool) ([]models.DiscoverSlider, error) {
	rows, err := pool.Query(ctx, `SELECT `+discoverSliderColumns+` FROM discover_slider ORDER BY "order" ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.DiscoverSlider
	for rows.Next() {
		s, err := scanDiscoverSlider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SaveDiscoverSliders applies the admin editor's full reordered list, the Go
// equivalent of discoverSettingRoutes.post('/'): existing sliders (matched
// by id) get their order and enabled flag updated, and for non-built-in
// ones also their title/data/type; anything without an id is inserted as a
// new custom slider.
func SaveDiscoverSliders(ctx context.Context, pool *pgxpool.Pool, sliders []models.DiscoverSlider) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for order, slider := range sliders {
		if slider.ID != 0 {
			var isBuiltIn bool
			err := tx.QueryRow(ctx, `SELECT is_built_in FROM discover_slider WHERE id = $1`, slider.ID).Scan(&isBuiltIn)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if isBuiltIn {
				if _, err := tx.Exec(ctx, `UPDATE discover_slider SET enabled = $1, "order" = $2, updated_at = now() WHERE id = $3`,
					slider.Enabled, order, slider.ID); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `
					UPDATE discover_slider
					SET enabled = $1, "order" = $2, title = $3, data = $4, type = $5, updated_at = now()
					WHERE id = $6`,
					slider.Enabled, order, slider.Title, slider.Data, slider.Type, slider.ID); err != nil {
					return err
				}
			}
		} else {
			if _, err := tx.Exec(ctx, `
				INSERT INTO discover_slider (type, "order", is_built_in, enabled, title, data)
				VALUES ($1, $2, false, $3, $4, $5)`,
				slider.Type, order, slider.Enabled, slider.Title, slider.Data); err != nil {
				return err
			}
		}
	}

	return tx.Commit(ctx)
}

// AddDiscoverSlider creates a new custom slider, disabled and placed last,
// the Go equivalent of discoverSettingRoutes.post('/add').
func AddDiscoverSlider(ctx context.Context, pool *pgxpool.Pool, sliderType int, title, data *string) (models.DiscoverSlider, error) {
	row := pool.QueryRow(ctx, `
		INSERT INTO discover_slider (type, "order", is_built_in, enabled, title, data)
		VALUES ($1, -1, false, false, $2, $3)
		RETURNING `+discoverSliderColumns,
		sliderType, title, data)
	return scanDiscoverSlider(row)
}

// UpdateDiscoverSlider edits one non-built-in slider's type/title/data, the
// Go equivalent of discoverSettingRoutes.put('/:sliderId').
func UpdateDiscoverSlider(ctx context.Context, pool *pgxpool.Pool, id, sliderType int, title, data *string) (models.DiscoverSlider, error) {
	row := pool.QueryRow(ctx, `
		UPDATE discover_slider
		SET type = $1, title = $2, data = $3, updated_at = now()
		WHERE id = $4 AND is_built_in = false
		RETURNING `+discoverSliderColumns,
		sliderType, title, data, id)
	s, err := scanDiscoverSlider(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.DiscoverSlider{}, ErrSliderNotEditable
	}
	return s, err
}

// DeleteDiscoverSlider removes one non-built-in slider, the Go equivalent
// of discoverSettingRoutes.delete('/:sliderId').
func DeleteDiscoverSlider(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM discover_slider WHERE id = $1 AND is_built_in = false`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrSliderNotEditable
	}
	return nil
}

// ResetDiscoverSliders clears every slider (built-in and custom) and
// re-seeds the defaults, the Go equivalent of
// discoverSettingRoutes.get('/reset').
func ResetDiscoverSliders(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `DELETE FROM discover_slider`); err != nil {
		return err
	}
	return BootstrapDiscoverSliders(ctx, pool)
}
