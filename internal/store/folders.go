package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Folder kinds shared by root folders and external mounts.
const (
	FolderMovie = "movie"
	FolderTV    = "tv"
	FolderMusic = "music"
	FolderOther = "other"
)

// ValidFolderType reports whether s is a media type a folder can be tagged with.
func ValidFolderType(s string) bool {
	return s == FolderMovie || s == FolderTV || s == FolderMusic || s == FolderOther
}

var (
	ErrFolderExists   = errors.New("folder already exists")
	ErrFolderNotFound = errors.New("folder not found")
)

// RootFolder is a folder the library lives in; Path is where the app sees it (under /data).
type RootFolder struct {
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	MediaType string `json:"mediaType"`
	Label     string `json:"label"`
}

// RootFolders stores the root_folders table.
type RootFolders struct{ db *pgxpool.Pool }

func NewRootFolders(db *pgxpool.Pool) *RootFolders { return &RootFolders{db: db} }

const rootCols = `id, path, media_type, label`

func scanRoot(row pgx.Row) (RootFolder, error) {
	var f RootFolder
	err := row.Scan(&f.ID, &f.Path, &f.MediaType, &f.Label)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, ErrFolderNotFound
	}
	return f, err
}

// List returns every root folder, or only those of mediaType when it is not empty.
func (s *RootFolders) List(ctx context.Context, mediaType string) ([]RootFolder, error) {
	rows, err := s.db.Query(ctx, `SELECT `+rootCols+` FROM root_folders WHERE ($1 = '' OR media_type = $1) ORDER BY path`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RootFolder{}
	for rows.Next() {
		f, err := scanRoot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *RootFolders) Get(ctx context.Context, id int64) (RootFolder, error) {
	return scanRoot(s.db.QueryRow(ctx, `SELECT `+rootCols+` FROM root_folders WHERE id=$1`, id))
}

func (s *RootFolders) ByPath(ctx context.Context, path string) (RootFolder, error) {
	return scanRoot(s.db.QueryRow(ctx, `SELECT `+rootCols+` FROM root_folders WHERE path=$1`, path))
}

// Add inserts a folder; ErrFolderExists when the path is registered already.
func (s *RootFolders) Add(ctx context.Context, path, mediaType, label string) (RootFolder, error) {
	f, err := scanRoot(s.db.QueryRow(ctx, `INSERT INTO root_folders(path, media_type, label) VALUES($1,$2,$3) RETURNING `+rootCols, path, mediaType, label))
	if isUnique(err) {
		return f, ErrFolderExists
	}
	return f, err
}

func (s *RootFolders) Update(ctx context.Context, id int64, mediaType, label string) (RootFolder, error) {
	return scanRoot(s.db.QueryRow(ctx, `UPDATE root_folders SET media_type=$2, label=$3 WHERE id=$1 RETURNING `+rootCols, id, mediaType, label))
}

func (s *RootFolders) Delete(ctx context.Context, id int64) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM root_folders WHERE id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrFolderNotFound
	}
	return err
}

// DeleteByPath removes the folder at path; it is not an error when there is none.
func (s *RootFolders) DeleteByPath(ctx context.Context, path string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM root_folders WHERE path=$1`, path)
	return err
}

// Upsert registers path or re-tags the folder already there.
func (s *RootFolders) Upsert(ctx context.Context, path, mediaType, label string) (RootFolder, error) {
	return scanRoot(s.db.QueryRow(ctx, `INSERT INTO root_folders(path, media_type, label) VALUES($1,$2,$3)
		ON CONFLICT (path) DO UPDATE SET media_type=EXCLUDED.media_type RETURNING `+rootCols, path, mediaType, label))
}

// ExternalMount maps a host folder to /data/<Name> inside the app container.
type ExternalMount struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	HostPath  string    `json:"hostPath"`
	MediaType string    `json:"mediaType"`
	CreatedAt time.Time `json:"createdAt"`
}

// ExternalMounts stores the external_mounts table.
type ExternalMounts struct{ db *pgxpool.Pool }

func NewExternalMounts(db *pgxpool.Pool) *ExternalMounts { return &ExternalMounts{db: db} }

const mountCols = `id, name, host_path, media_type, created_at`

func scanMount(row pgx.Row) (ExternalMount, error) {
	var m ExternalMount
	err := row.Scan(&m.ID, &m.Name, &m.HostPath, &m.MediaType, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrFolderNotFound
	}
	return m, err
}

func (s *ExternalMounts) List(ctx context.Context) ([]ExternalMount, error) {
	rows, err := s.db.Query(ctx, `SELECT `+mountCols+` FROM external_mounts ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExternalMount{}
	for rows.Next() {
		m, err := scanMount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *ExternalMounts) Get(ctx context.Context, id int64) (ExternalMount, error) {
	return scanMount(s.db.QueryRow(ctx, `SELECT `+mountCols+` FROM external_mounts WHERE id=$1`, id))
}

func (s *ExternalMounts) Add(ctx context.Context, name, hostPath, mediaType string) (ExternalMount, error) {
	m, err := scanMount(s.db.QueryRow(ctx, `INSERT INTO external_mounts(name, host_path, media_type) VALUES($1,$2,$3) RETURNING `+mountCols, name, hostPath, mediaType))
	if isUnique(err) {
		return m, ErrFolderExists
	}
	return m, err
}

func (s *ExternalMounts) Update(ctx context.Context, id int64, hostPath, mediaType string) (ExternalMount, error) {
	return scanMount(s.db.QueryRow(ctx, `UPDATE external_mounts SET host_path=$2, media_type=$3 WHERE id=$1 RETURNING `+mountCols, id, hostPath, mediaType))
}

func (s *ExternalMounts) Delete(ctx context.Context, id int64) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM external_mounts WHERE id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrFolderNotFound
	}
	return err
}
