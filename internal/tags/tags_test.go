package tags

import (
	"reflect"
	"testing"

	"github.com/github/gh-skyline/internal/types"
)

func TestParse(t *testing.T) {
	got, err := Parse([]string{"Thesis:#e63946=Mona/Thesis, thesis-*", "Work=my-company/*"})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	want := []Tag{
		{Name: "Thesis", Color: "#E63946", Patterns: []string{"mona/thesis", "thesis-*"}},
		{Name: "Work", Color: defaultColors[1], Patterns: []string{"my-company/*"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() = %+v, want %+v", got, want)
	}
}

func TestParseErrors(t *testing.T) {
	tests := map[string][]string{
		"no repositories":    {"Thesis"},
		"empty repositories": {"Thesis= ,"},
		"empty name":         {"=repo"},
		"bad color":          {"Thesis:red=repo"},
		"bad pattern":        {"Thesis=repo["},
		"too many slashes":   {"Thesis=github.com/mona/repo"},
		"duplicate name":     {"Thesis=a", "thesis=b"},
	}
	for name, specs := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(specs); err == nil {
				t.Errorf("Parse(%q) expected an error", specs)
			}
		})
	}
}

func TestMatches(t *testing.T) {
	tests := []struct {
		pattern, repository string
		want                bool
	}{
		{"thesis", "Mona/Thesis", true},
		{"thesis", "other/thesis", false},
		{"thesis-*", "mona/thesis-data", true},
		{"org/*", "org/anything", true},
		{"org/*", "org2/anything", false},
		{"*/thesis", "other/thesis", true},
	}
	for _, tt := range tests {
		tag := Tag{Patterns: []string{tt.pattern}}
		if got := tag.matches(tt.repository, "Mona"); got != tt.want {
			t.Errorf("%q matches %q = %v, want %v", tt.pattern, tt.repository, got, tt.want)
		}
	}
}

func TestCountByDay(t *testing.T) {
	tagList := []Tag{{Patterns: []string{"thesis"}}, {Patterns: []string{"mona/*"}}}
	grid := [][]types.ContributionDay{{
		{Date: "2024-01-01", ContributionCount: 10},
		{Date: "2024-01-02", ContributionCount: 3},
		{Date: "2024-01-03", ContributionCount: 5},
	}}
	contributions := []types.RepositoryContribution{
		{Repository: "mona/thesis", Date: "2024-01-01", Count: 2}, // first matching tag wins
		{Repository: "mona/thesis", Date: "2024-01-01", Count: 1},
		{Repository: "mona/other", Date: "2024-01-01", Count: 4},
		{Repository: "mona/thesis", Date: "2024-01-02", Count: 2},
		{Repository: "mona/other", Date: "2024-01-02", Count: 9},  // capped to the day's total
		{Repository: "octo/other", Date: "2024-01-03", Count: 5},  // untagged
		{Repository: "mona/thesis", Date: "2023-12-31", Count: 5}, // not in the grid
	}
	want := DayCounts{"2024-01-01": {3, 4}, "2024-01-02": {2, 1}}
	if got := CountByDay(tagList, "mona", contributions, grid); !reflect.DeepEqual(got, want) {
		t.Errorf("CountByDay() = %v, want %v", got, want)
	}
}
