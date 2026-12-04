package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// Resumes implements usecase.ResumeStore: one row holding the interpretation
// of the uploaded resume (never the file or its text). It is untouched by
// cache clears; the service deletes it on every start (cmd/jobboard).
type Resumes struct{ d *DB }

var _ usecase.ResumeStore = (*Resumes)(nil)

// Load returns the saved resume; ok is false when none is saved.
func (r *Resumes) Load(ctx context.Context) (usecase.StoredResume, bool, error) {
	var (
		out            usecase.StoredResume
		uploadedAt     int64
		interpretation string
	)
	err := r.d.db.QueryRowContext(ctx,
		`SELECT filename, uploaded_at, interpreter_version, interpretation FROM resume WHERE id = 1`).
		Scan(&out.Filename, &uploadedAt, &out.InterpreterVersion, &interpretation)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.StoredResume{}, false, nil
	}
	if err != nil {
		return usecase.StoredResume{}, false, fmt.Errorf("loading resume: %w", err)
	}
	var p domain.ResumeProfile
	if err := json.Unmarshal([]byte(interpretation), &p); err != nil {
		return usecase.StoredResume{}, false, fmt.Errorf("decoding resume interpretation: %w", err)
	}
	out.Profile, out.UploadedAt = p, time.UnixMilli(uploadedAt).UTC()
	return out, true, nil
}

// Save stores the resume, replacing any earlier one.
func (r *Resumes) Save(ctx context.Context, s usecase.StoredResume) error {
	interpretation, err := json.Marshal(s.Profile)
	if err != nil {
		return fmt.Errorf("encoding resume interpretation: %w", err)
	}
	_, err = r.d.db.ExecContext(ctx, `INSERT INTO resume (id, filename, uploaded_at, interpreter_version, interpretation)
VALUES (1, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET filename = excluded.filename, uploaded_at = excluded.uploaded_at,
  interpreter_version = excluded.interpreter_version, interpretation = excluded.interpretation`,
		s.Filename, s.UploadedAt.UnixMilli(), s.InterpreterVersion, string(interpretation))
	if err != nil {
		return fmt.Errorf("saving resume: %w", err)
	}
	return nil
}

// Delete removes the saved resume.
func (r *Resumes) Delete(ctx context.Context) (bool, error) {
	n, err := rowsAffected(r.d.db.ExecContext(ctx, `DELETE FROM resume WHERE id = 1`))
	if err != nil {
		return false, fmt.Errorf("deleting resume: %w", err)
	}
	return n > 0, nil
}
