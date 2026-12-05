package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// Resume errors, mapped to client messages by the HTTP adapter.
var (
	ErrUnsupportedResume = errors.New("unsupported resume file type")
	ErrUnreadableResume  = errors.New("resume file could not be read")
	ErrNoSkillsFound     = errors.New("no skills recognized in the resume")
	ErrResumeTooLarge    = errors.New("resume file is too large")
	ErrUnknownSkill      = errors.New("unknown skill")
	ErrNoSkillsLeft      = errors.New("an edit may not remove every skill")
)

// MaxResumeBytes caps an uploaded resume file.
const MaxResumeBytes = 10 << 20

// ResumeService uploads, reads and deletes the one saved resume interpretation.
type ResumeService struct {
	store   ResumeStore
	extract TextExtractor
	now     Clock
	log     *slog.Logger
}

// ResumeDeps are ResumeService's dependencies.
type ResumeDeps struct {
	Store   ResumeStore
	Extract TextExtractor
	Now     Clock
	Log     *slog.Logger
}

// NewResumeService builds the resume use case.
func NewResumeService(d ResumeDeps) *ResumeService {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &ResumeService{store: d.Store, extract: d.Extract, now: d.Now, log: d.Log}
}

// Upload interprets a resume file and saves the interpretation (skills and
// the ATS report, plus the fit for targetRole when it isn't empty), replacing
// any earlier one. It also returns the ATS view,
// the parsed text and contact values, which is never saved. Nothing is saved
// when no skills are recognized.
func (s *ResumeService) Upload(ctx context.Context, filename string, content []byte, targetRole string) (StoredResume, domain.ATSView, error) {
	if len(content) > MaxResumeBytes {
		return StoredResume{}, domain.ATSView{}, fmt.Errorf("resume is %d bytes: %w", len(content), ErrResumeTooLarge)
	}
	if len(content) == 0 {
		return StoredResume{}, domain.ATSView{}, fmt.Errorf("resume is empty: %w", ErrUnreadableResume)
	}
	ex, err := s.extract.Extract(filename, content)
	if err != nil {
		return StoredResume{}, domain.ATSView{}, err
	}
	profile := domain.InterpretResume(ex.Text)
	if len(profile.Skills) == 0 {
		return StoredResume{}, domain.ATSView{}, ErrNoSkillsFound
	}
	report, view := domain.AnalyzeATS(ex.Text, ex.Facts, len(profile.Skills))
	profile.ATS = report
	if targetRole != "" {
		fit := domain.AnalyzeTarget(targetRole, profile)
		profile.Target = &fit
	}
	r := StoredResume{Filename: filename, UploadedAt: s.now(), InterpreterVersion: domain.InterpreterVersion, Profile: profile}
	if err := s.store.Save(ctx, r); err != nil {
		return StoredResume{}, domain.ATSView{}, fmt.Errorf("saving resume: %w", err)
	}
	s.log.Info("resume interpreted", "skills", len(profile.Skills), "roles", strings.Join(profile.Roles, ","), "atsScore", report.Score)
	return r, view, nil
}

// Retarget scores the saved resume against a new job title, or clears the
// target when title is empty. It needs no file: the fit reads only the saved
// interpretation. ok is false when no resume is saved.
func (s *ResumeService) Retarget(ctx context.Context, title string) (StoredResume, bool, error) {
	r, ok, err := s.store.Load(ctx)
	if err != nil || !ok {
		return StoredResume{}, false, err
	}
	r.Profile.Target = nil
	if title != "" {
		fit := domain.AnalyzeTarget(title, r.Profile)
		r.Profile.Target = &fit
	}
	if err := s.store.Save(ctx, r); err != nil {
		return StoredResume{}, false, fmt.Errorf("saving resume: %w", err)
	}
	return r, true, nil
}

// EditSkills corrects the saved resume's skills (catalog names only), then
// re-runs the skill-dependent ATS check and score, and the target fit if
// any, so they reflect the change. ok is false
// when no resume is saved.
func (s *ResumeService) EditSkills(ctx context.Context, add, remove []string) (StoredResume, bool, error) {
	r, ok, err := s.store.Load(ctx)
	if err != nil || !ok {
		return StoredResume{}, false, err
	}
	p, bad, valid := r.Profile.EditSkills(add, remove)
	if !valid && bad == "" {
		return StoredResume{}, true, ErrNoSkillsLeft
	}
	if !valid {
		return StoredResume{}, true, fmt.Errorf("%q: %w", bad, ErrUnknownSkill)
	}
	p.ATS = p.ATS.WithSkillCount(len(p.Skills))
	if p.Target != nil {
		fit := domain.AnalyzeTarget(p.Target.Title, p)
		p.Target = &fit
	}
	r.Profile = p
	if err := s.store.Save(ctx, r); err != nil {
		return StoredResume{}, false, fmt.Errorf("saving resume: %w", err)
	}
	return r, true, nil
}

// Get returns the saved interpretation; ok is false when there is none.
func (s *ResumeService) Get(ctx context.Context) (StoredResume, bool, error) {
	return s.store.Load(ctx)
}

// Delete removes the saved interpretation.
func (s *ResumeService) Delete(ctx context.Context) (bool, error) {
	return s.store.Delete(ctx)
}

// IsStale reports whether a saved interpretation predates the current rules.
func IsStale(r StoredResume) bool { return r.InterpreterVersion < domain.InterpreterVersion }

// resumeProfile returns the saved resume's profile, or nil when there is none.
// A storage error only drops match scores; the search still succeeds.
func (s *BoardSearch) resumeProfile(ctx context.Context) *domain.ResumeProfile {
	if s.resumes == nil {
		return nil
	}
	r, ok, err := s.resumes.Load(ctx)
	if err != nil {
		s.log.Warn("loading resume for match scores failed", "err", err)
		return nil
	}
	if !ok {
		return nil
	}
	return &r.Profile
}

// scoreMatches sets each job's match with the resume profile. Scores are
// computed after the cache (per page, or per segment for the "match" sort),
// so a new resume never forces a refetch.
func scoreMatches(jobs []domain.RankedJob, p *domain.ResumeProfile) {
	if p == nil {
		return
	}
	for i := range jobs {
		if m, ok := domain.MatchJob(jobs[i].Job, *p); ok {
			jobs[i].Match = &m
		}
	}
}
