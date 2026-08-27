package store

import (
	"database/sql"

	"semver-resolver/internal/domain"
)

// ResolutionRepo handles resolution records and items.
type ResolutionRepo struct {
	db *DB
}

// NewResolutionRepo builds a ResolutionRepo.
func NewResolutionRepo(db *DB) *ResolutionRepo { return &ResolutionRepo{db: db} }

// Create inserts a resolution record (optimistically, keyed by manifest hash).
func (r *ResolutionRepo) Create(rec domain.ResolutionRecord) (domain.ResolutionRecord, error) {
	res, err := r.db.Exec(
		`INSERT INTO resolution_records(manifest_hash, manifest_json, status, error_code, error_message, resolved_json, created_at)
		 VALUES(?,?,?,?,?,?,?)`,
		rec.ManifestHash, rec.ManifestJSON, rec.Status, rec.ErrorCode, rec.ErrorMessage, rec.ResolvedJSON, domain.NowISO())
	if err != nil {
		return rec, err
	}
	rec.ID, _ = res.LastInsertId()
	return rec, nil
}

// ByHash fetches a record by manifest hash.
func (r *ResolutionRepo) ByHash(hash string) (domain.ResolutionRecord, error) {
	row := r.db.QueryRow(
		`SELECT id, manifest_hash, manifest_json, status, error_code, error_message, resolved_json, created_at
		 FROM resolution_records WHERE manifest_hash = ?`, hash)
	return scanResolution(row)
}

// UpdateStatus updates status/error fields of a record.
func (r *ResolutionRepo) UpdateStatus(id int64, status, code, msg, resolved string) error {
	_, err := r.db.Exec(
		`UPDATE resolution_records SET status=?, error_code=?, error_message=?, resolved_json=? WHERE id=?`,
		status, code, msg, resolved, id)
	return err
}

func scanResolution(row *sql.Row) (domain.ResolutionRecord, error) {
	var rec domain.ResolutionRecord
	var created string
	err := row.Scan(&rec.ID, &rec.ManifestHash, &rec.ManifestJSON, &rec.Status,
		&rec.ErrorCode, &rec.ErrorMessage, &rec.ResolvedJSON, &created)
	if err != nil {
		return rec, err
	}
	rec.CreatedAt = domain.ParseTime(created)
	return rec, nil
}

// AddItem inserts a resolution item.
func (r *ResolutionRepo) AddItem(item domain.ResolutionItem) error {
	_, err := r.db.Exec(
		`INSERT INTO resolution_items(resolution_id, package_name, selected_version, source) VALUES(?,?,?,?)`,
		item.ResolutionID, item.PackageName, item.SelectedVersion, item.Source)
	return err
}

// List returns a page of resolution records.
func (r *ResolutionRepo) List(limit, cursor int64) ([]domain.ResolutionRecord, error) {
	rows, err := r.db.Query(
		`SELECT id, manifest_hash, manifest_json, status, error_code, error_message, resolved_json, created_at
		 FROM resolution_records WHERE id > ? ORDER BY id LIMIT ?`, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ResolutionRecord
	for rows.Next() {
		var rec domain.ResolutionRecord
		var created string
		if err := rows.Scan(&rec.ID, &rec.ManifestHash, &rec.ManifestJSON, &rec.Status,
			&rec.ErrorCode, &rec.ErrorMessage, &rec.ResolvedJSON, &created); err != nil {
			return nil, err
		}
		rec.CreatedAt = domain.ParseTime(created)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ByID fetches a resolution record and its items.
func (r *ResolutionRepo) ByID(id int64) (domain.ResolutionRecord, error) {
	row := r.db.QueryRow(
		`SELECT id, manifest_hash, manifest_json, status, error_code, error_message, resolved_json, created_at
		 FROM resolution_records WHERE id = ?`, id)
	rec, err := scanResolution(row)
	if err != nil {
		return rec, err
	}
	items, err := r.Items(id)
	if err != nil {
		return rec, err
	}
	rec.Items = items
	return rec, nil
}

// Items loads resolution items.
func (r *ResolutionRepo) Items(resID int64) ([]domain.ResolutionItem, error) {
	rows, err := r.db.Query(
		`SELECT id, resolution_id, package_name, selected_version, source FROM resolution_items WHERE resolution_id = ? ORDER BY id`,
		resID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ResolutionItem
	for rows.Next() {
		var it domain.ResolutionItem
		if err := rows.Scan(&it.ID, &it.ResolutionID, &it.PackageName, &it.SelectedVersion, &it.Source); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
