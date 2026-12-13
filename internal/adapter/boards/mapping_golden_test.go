package boards

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/protometheus/job-board-backend/internal/golden"
)

func fixture(t *testing.T, name string) func(string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return static(string(b))
}

// TestGoldenBoardMapping maps each provider's recorded response (made-up
// jobs in the board's real shape) to domain jobs and compares the result with
// testdata/golden/mapping_<board>.json.
func TestGoldenBoardMapping(t *testing.T) {
	hn := fixture(t, "hackernews_thread.json")
	search := fixture(t, "hackernews_search.json")
	f := &fakeFetcher{bodies: map[string]func(string) string{
		"remoteok.com":       fixture(t, "remoteok.json"),
		"himalayas.app":      fixture(t, "himalayas.json"),
		"jobicy.com":         fixture(t, "jobicy.json"),
		"weworkremotely.com": fixture(t, "weworkremotely.xml"),
		"hn.algolia.com": func(raw string) string {
			if strings.Contains(raw, "/search_by_date") {
				return search(raw)
			}
			return hn(raw)
		},
	}}
	for _, src := range All(f) {
		id := src.Board().ID
		t.Run(id, func(t *testing.T) {
			b := fetchBatch(t, f, id, "", "")
			if len(b.Jobs) == 0 {
				t.Fatal("the fixture produced no jobs")
			}
			golden.JSON(t, "mapping_"+id, b)
		})
	}
}
