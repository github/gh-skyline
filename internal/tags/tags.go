// Package tags lets users group repositories under a named, colored tag so their
// contributions can be told apart in the generated 3D model.
package tags

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/github/gh-skyline/internal/errors"
	"github.com/github/gh-skyline/internal/types"
)

// defaultColors are assigned, in order, to tags declared without an explicit color.
var defaultColors = []string{"#E63946", "#1F78B4", "#FF9F1C", "#7B2CBF", "#2A9D8F", "#F15BB5"}

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Tag is a named group of repositories that share one color.
type Tag struct {
	Name     string
	Color    string   // #RRGGBB
	Patterns []string // lower-case "owner/repo" globs, or "repo" for the skyline user's own repositories
}

// DayCounts maps a date (YYYY-MM-DD) to the number of contributions per tag, indexed like the tag list.
type DayCounts map[string][]int

// Parse converts specs of the form NAME[:#RRGGBB]=REPO[,REPO...] into tags.
// Tags without a color are given a distinct default color.
func Parse(specs []string) ([]Tag, error) {
	result := make([]Tag, 0, len(specs))
	seen := make(map[string]bool, len(specs))
	for i, spec := range specs {
		tag, err := parseSpec(spec)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(tag.Name)
		if seen[key] {
			return nil, invalid(spec, "tag name is used more than once")
		}
		seen[key] = true
		if tag.Color == "" {
			tag.Color = defaultColors[i%len(defaultColors)]
		}
		result = append(result, tag)
	}
	return result, nil
}

// parseSpec parses a single tag spec, leaving Color empty when none was given.
func parseSpec(spec string) (Tag, error) {
	label, repos, found := strings.Cut(spec, "=")
	if !found {
		return Tag{}, invalid(spec, "expected NAME[:#RRGGBB]=REPO[,REPO...]")
	}

	tag := Tag{Name: strings.TrimSpace(label)}
	if idx := strings.LastIndex(label, ":"); idx >= 0 {
		tag.Name = strings.TrimSpace(label[:idx])
		tag.Color = strings.ToUpper(strings.TrimSpace(label[idx+1:]))
		if !hexColor.MatchString(tag.Color) {
			return Tag{}, invalid(spec, "color must look like #RRGGBB")
		}
	}
	if tag.Name == "" {
		return Tag{}, invalid(spec, "name cannot be empty")
	}

	for _, repo := range strings.Split(repos, ",") {
		pattern := strings.ToLower(strings.TrimSpace(repo))
		if pattern == "" {
			continue
		}
		if _, err := path.Match(pattern, ""); err != nil || strings.Count(pattern, "/") > 1 {
			return Tag{}, invalid(spec, fmt.Sprintf("invalid repository %q", repo))
		}
		tag.Patterns = append(tag.Patterns, pattern)
	}
	if len(tag.Patterns) == 0 {
		return Tag{}, invalid(spec, "at least one repository is required")
	}
	return tag, nil
}

func invalid(spec, reason string) error {
	return errors.New(errors.ValidationError, fmt.Sprintf("invalid tag %q: %s", spec, reason), nil)
}

// matches reports whether the tag covers the repository, given as "owner/repo".
// Patterns without an owner refer to repositories of defaultOwner.
func (t Tag) matches(repository, defaultOwner string) bool {
	repository = strings.ToLower(repository)
	for _, pattern := range t.Patterns {
		if !strings.Contains(pattern, "/") {
			pattern = strings.ToLower(defaultOwner) + "/" + pattern
		}
		// Patterns were validated by Parse, so an error can only mean "no match".
		if ok, err := path.Match(pattern, repository); err == nil && ok {
			return true
		}
	}
	return false
}

// CountByDay attributes repository contributions to tags for every day of the calendar grid.
// A repository matching several tags counts towards the first one only. Counts are capped so that
// the tags of a day never add up to more than the calendar's total for that day.
func CountByDay(tagList []Tag, defaultOwner string, contributions []types.RepositoryContribution, grid [][]types.ContributionDay) DayCounts {
	counts := make(DayCounts)
	for _, contribution := range contributions {
		for i, tag := range tagList {
			if !tag.matches(contribution.Repository, defaultOwner) {
				continue
			}
			if counts[contribution.Date] == nil {
				counts[contribution.Date] = make([]int, len(tagList))
			}
			counts[contribution.Date][i] += contribution.Count
			break
		}
	}

	result := make(DayCounts, len(counts))
	for _, week := range grid {
		for _, day := range week {
			dayCounts, ok := counts[day.Date]
			if !ok {
				continue
			}
			remaining := day.ContributionCount
			for i := range dayCounts {
				dayCounts[i] = min(dayCounts[i], remaining)
				remaining -= dayCounts[i]
			}
			result[day.Date] = dayCounts
		}
	}
	return result
}
