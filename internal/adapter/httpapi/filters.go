package httpapi

import (
	"net/url"
	"sort"
	"strings"
	"unicode"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

const (
	maxExcludedCompanies = 20
	maxCompanyRunes      = 80
)

// parseFilters reads the optional result filters into p:
// remote=full, salary=listed, level=junior,mid,senior,staff, exclude=Acme,Globex.
// It returns a client message when one is invalid.
func parseFilters(q url.Values, p *usecase.SearchParams) string {
	remote, ok1 := single(q, "remote", "any", 10)
	salary, ok2 := single(q, "salary", "any", 10)
	levels, ok3 := single(q, "level", "", 40)
	exclude, ok4 := single(q, "exclude", "", maxExcludedCompanies*(maxCompanyRunes+1))
	if !(ok1 && ok2 && ok3 && ok4) {
		return "remote, salary, level and exclude must each be given once, within their length limits"
	}
	if remote != "any" && remote != "full" {
		return "remote must be any or full"
	}
	if salary != "any" && salary != "listed" {
		return "salary must be any or listed"
	}
	p.FullyRemote, p.SalaryListed = remote == "full", salary == "listed"
	for _, l := range splitList(levels) {
		if _, ok := domain.LevelOptions[l]; !ok {
			keys := make([]string, 0, len(domain.LevelOptions))
			for k := range domain.LevelOptions {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return "level must be a comma-separated subset of: " + strings.Join(keys, ", ")
		}
		p.Levels = append(p.Levels, l)
	}
	companies := splitList(exclude)
	if len(companies) > maxExcludedCompanies {
		return "exclude may list at most 20 companies"
	}
	for _, c := range companies {
		if len([]rune(c)) > maxCompanyRunes || strings.IndexFunc(c, unicode.IsControl) >= 0 {
			return "each excluded company must be a name of at most 80 characters"
		}
	}
	p.ExcludeCompanies = companies
	return ""
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
