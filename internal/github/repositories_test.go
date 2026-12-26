package github

import (
	"errors"
	"testing"
	"time"

	"github.com/github/gh-skyline/internal/types"
)

// pagedAPI serves one commit day per date and claims truncation for windows longer than maxDays.
// Like GitHub might, it also returns the day after the window.
type pagedAPI struct {
	maxDays int
	calls   int
	err     error
}

func (p *pagedAPI) Do(_ string, variables map[string]interface{}, response interface{}) error {
	p.calls++
	if p.err != nil {
		return p.err
	}
	from, err := time.Parse(time.RFC3339, variables["from"].(string))
	if err != nil {
		return err
	}
	to, err := time.Parse(time.RFC3339, variables["to"].(string))
	if err != nil {
		return err
	}

	group := types.RepositoryContributionGroup{Repository: types.RepositoryRef{NameWithOwner: "mona/thesis"}}
	days := 0
	for day := from; !day.After(to.AddDate(0, 0, 1)); day = day.AddDate(0, 0, 1) {
		group.Contributions.Nodes = append(group.Contributions.Nodes, types.RepositoryContributionNode{
			OccurredAt: day.Format(dateFormat) + "T08:00:00Z", CommitCount: 2,
		})
		days++
	}
	group.Contributions.PageInfo.HasNextPage = days-1 > p.maxDays
	response.(*types.RepositoryContributionsResponse).User.ContributionsCollection.Commits = []types.RepositoryContributionGroup{group}
	return nil
}

func TestFetchRepositoryContributionsCoversEveryDayOnce(t *testing.T) {
	for _, maxDays := range []int{100, 20, 1} {
		api := &pagedAPI{maxDays: maxDays}
		got, err := NewClient(api).FetchRepositoryContributions("mona", 2024)
		if err != nil {
			t.Fatalf("FetchRepositoryContributions() error = %v", err)
		}
		seen := make(map[string]bool)
		for _, contribution := range got {
			if seen[contribution.Date] {
				t.Errorf("maxDays %d: %s was counted twice", maxDays, contribution.Date)
			}
			seen[contribution.Date] = true
			if contribution.Count != 2 || contribution.Repository != "mona/thesis" {
				t.Fatalf("unexpected contribution %+v", contribution)
			}
		}
		if len(seen) != 366 {
			t.Errorf("maxDays %d: got %d days, want 366", maxDays, len(seen))
		}
		if maxDays == 100 && api.calls != 4 {
			t.Errorf("got %d requests, want 4", api.calls)
		}
	}
}

func TestFetchRepositoryContributionsAllKinds(t *testing.T) {
	response := &types.RepositoryContributionsResponse{}
	page := types.RepositoryContributionPage{Nodes: []types.RepositoryContributionNode{
		{OccurredAt: "2024-01-01T10:00:00Z", Repository: types.RepositoryRef{NameWithOwner: "a/b"}},
	}}
	groups := []types.RepositoryContributionGroup{{Repository: types.RepositoryRef{NameWithOwner: "a/b"}, Contributions: page}}
	collection := &response.User.ContributionsCollection
	collection.Issues, collection.PullRequests, collection.Reviews, collection.Created = groups, groups, groups, page

	got, truncated := flattenRepositoryContributions(response, "2024-01-01", "2024-03-31")
	if truncated || len(got) != 4 {
		t.Fatalf("got %d contributions (truncated %v), want 4", len(got), truncated)
	}
	for _, contribution := range got {
		if want := (types.RepositoryContribution{Repository: "a/b", Date: "2024-01-01", Count: 1}); contribution != want {
			t.Errorf("got %+v, want %+v", contribution, want)
		}
	}
}

func TestFetchRepositoryContributionsErrors(t *testing.T) {
	if _, err := NewClient(&pagedAPI{}).FetchRepositoryContributions("", 2024); err == nil {
		t.Error("expected an error for an empty username")
	}
	if _, err := NewClient(&pagedAPI{err: errors.New("offline")}).FetchRepositoryContributions("mona", 2024); err == nil {
		t.Error("expected the API error to be returned")
	}
}
