package sqlite

import (
	"context"
	"reflect"
	"testing"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

func TestResumeSaveLoadReplaceDelete(t *testing.T) {
	c := newClock()
	db := openMem(t, c)
	store, ctx := db.Resumes(), context.Background()

	if _, ok, err := store.Load(ctx); ok || err != nil {
		t.Fatalf("empty store: ok=%v err=%v", ok, err)
	}
	first := usecase.StoredResume{Filename: "cv.docx", UploadedAt: c.now(), InterpreterVersion: 1,
		Profile: domain.ResumeProfile{Skills: []domain.SkillHit{{Name: "Go", Category: domain.CatLanguage, Mentions: 3}},
			Roles: []string{domain.RoleBackend}, YearsExperience: 7, Seniority: "Senior"}}
	if err := store.Save(ctx, first); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Load(ctx)
	if err != nil || !ok || !reflect.DeepEqual(got, first) {
		t.Fatalf("load = %+v, %v, %v; want %+v", got, ok, err, first)
	}

	c.advance(1)
	second := usecase.StoredResume{Filename: "new.txt", UploadedAt: c.now(), InterpreterVersion: 2,
		Profile: domain.ResumeProfile{Skills: []domain.SkillHit{{Name: "Rust", Category: domain.CatLanguage, Mentions: 1}}}}
	if err := store.Save(ctx, second); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := store.Load(ctx); got.Filename != "new.txt" || got.Profile.Skills[0].Name != "Rust" {
		t.Fatalf("replace: got %+v", got)
	}

	// Clearing the cache leaves the resume alone.
	if _, err := db.Cache().Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if deleted, err := store.Delete(ctx); !deleted || err != nil {
		t.Fatalf("delete = %v, %v", deleted, err)
	}
	if deleted, _ := store.Delete(ctx); deleted {
		t.Fatal("second delete should report nothing deleted")
	}
	if _, ok, _ := store.Load(ctx); ok {
		t.Fatal("resume should be gone")
	}
}
