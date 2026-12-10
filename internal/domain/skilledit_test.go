package domain

import "testing"

func TestEditSkills(t *testing.T) {
	p := ResumeProfile{Skills: []SkillHit{{Name: "Go", Category: CatLanguage, Mentions: 3}, {Name: "Java", Category: CatLanguage, Mentions: 1}}}
	out, bad, ok := p.EditSkills([]string{"kubernetes", "go"}, []string{"JAVA"})
	if !ok || bad != "" {
		t.Fatalf("ok %v, bad %q", ok, bad)
	}
	if len(out.Skills) != 2 || out.Skills[0].Mentions != 3 || out.Skills[1].Name != "Kubernetes" || out.Skills[1].Mentions != 1 ||
		out.Skills[1].Strength != StrengthNormal {
		t.Fatalf("skills %+v (Go kept with its mentions, Java removed, Kubernetes added)", out.Skills)
	}
	if len(p.Skills) != 2 || p.Skills[1].Name != "Java" {
		t.Error("the original profile must not change")
	}
	if out, bad, ok := p.EditSkills(nil, []string{"Go", "Java"}); ok || bad != "" || len(out.Skills) != 2 {
		t.Errorf("removing every skill must be refused: ok %v, bad %q, %d skills", ok, bad, len(out.Skills))
	}
	if _, bad, ok := p.EditSkills([]string{"Underwater basket weaving"}, nil); ok || bad != "Underwater basket weaving" {
		t.Errorf("unknown skill: ok %v, bad %q", ok, bad)
	}
}

func TestCatalogSkills(t *testing.T) {
	all := CatalogSkills()
	if len(all) != len(skillCatalog) || all[0].Category != SkillCategories[0] {
		t.Fatalf("%d skills, first %+v", len(all), all[0])
	}
	if s, ok := CatalogSkill(" typescript "); !ok || s.Name != "TypeScript" {
		t.Errorf("lookup %+v %v", s, ok)
	}
}
