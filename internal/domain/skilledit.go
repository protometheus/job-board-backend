package domain

import "strings"

// Corrections to a resume's skills: the user adds a catalog skill the reader
// missed or removes a false positive. Only catalog skills can be added, so
// matching and the target fit keep working on known names.

// MaxSkillEdits caps how many names one edit may add or remove.
const MaxSkillEdits = 50

// CatalogSkills lists every skill the catalog knows, by category order then name.
func CatalogSkills() []SkillHit {
	out := make([]SkillHit, 0, len(skillCatalog))
	for _, cat := range SkillCategories {
		for _, d := range skillCatalog {
			if d.category == cat {
				out = append(out, SkillHit{Name: d.name, Category: d.category})
			}
		}
	}
	return out
}

// CatalogSkill finds a catalog skill by name, ignoring case.
func CatalogSkill(name string) (SkillHit, bool) {
	name = strings.TrimSpace(name)
	for _, d := range skillCatalog {
		if strings.EqualFold(d.name, name) {
			return SkillHit{Name: d.name, Category: d.category}, true
		}
	}
	return SkillHit{}, false
}

// EditSkills removes and then adds skills by catalog name. Added skills count
// one mention at normal strength and go last; ones already listed are left as they are. ok is
// false, and the profile unchanged, when a name isn't in the catalog or the
// edit would leave no skills (an upload with none is refused too); bad then
// names the skill, or is "" for an empty result.
func (p ResumeProfile) EditSkills(add, remove []string) (out ResumeProfile, bad string, ok bool) {
	var adds []SkillHit
	for _, n := range add {
		s, found := CatalogSkill(n)
		if !found {
			return p, n, false
		}
		adds = append(adds, s)
	}
	drop := map[string]bool{}
	for _, n := range remove {
		s, found := CatalogSkill(n)
		if !found {
			return p, n, false
		}
		drop[s.Name] = true
	}
	out = p
	out.Skills = []SkillHit{}
	for _, s := range p.Skills {
		if !drop[s.Name] {
			out.Skills = append(out.Skills, s)
		}
	}
	for _, s := range adds {
		if !out.HasSkill(s.Name) {
			s.Mentions, s.Strength = 1, StrengthNormal
			out.Skills = append(out.Skills, s)
		}
	}
	if len(out.Skills) == 0 {
		return p, "", false
	}
	return out, "", true
}
