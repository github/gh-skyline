package skyline

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/github/gh-skyline/internal/github"
	"github.com/github/gh-skyline/internal/tags"
	"github.com/github/gh-skyline/internal/testutil/fixtures"
	"github.com/github/gh-skyline/internal/testutil/mocks"
	"github.com/github/gh-skyline/internal/types"
)

func TestGenerateSkyline(t *testing.T) {
	// Save original initializer
	originalInit := github.InitializeGitHubClient
	defer func() {
		github.InitializeGitHubClient = originalInit
	}()

	tests := []struct {
		name       string
		startYear  int
		endYear    int
		targetUser string
		full       bool
		mockClient *mocks.MockGitHubClient
		wantErr    bool
	}{
		{
			name:       "single year",
			startYear:  2024,
			endYear:    2024,
			targetUser: "testuser",
			full:       false,
			mockClient: &mocks.MockGitHubClient{
				Username: "testuser",
				JoinYear: 2020,
				MockData: fixtures.GenerateContributionsResponse("testuser", 2024),
			},
			wantErr: false,
		},
		{
			name:       "year range",
			startYear:  2020,
			endYear:    2024,
			targetUser: "testuser",
			full:       false,
			mockClient: &mocks.MockGitHubClient{
				Username: "testuser",
				JoinYear: 2020,
				MockData: fixtures.GenerateContributionsResponse("testuser", 2024),
			},
			wantErr: false,
		},
		{
			name:       "full range",
			startYear:  2008,
			endYear:    2024,
			targetUser: "testuser",
			full:       true,
			mockClient: &mocks.MockGitHubClient{
				Username: "testuser",
				JoinYear: 2008,
				MockData: fixtures.GenerateContributionsResponse("testuser", 2024),
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a closure that returns our mock client
			github.InitializeGitHubClient = func() (*github.Client, error) {
				return github.NewClient(tt.mockClient), nil
			}

			err := GenerateSkyline(tt.startYear, tt.endYear, tt.targetUser, tt.full, "", false, nil)
			if (err != nil) != tt.wantErr {
				t.Errorf("GenerateSkyline() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGenerateSkylineWithTags(t *testing.T) {
	originalInit := github.InitializeGitHubClient
	defer func() {
		github.InitializeGitHubClient = originalInit
	}()

	year := time.Now().Year()
	group := types.RepositoryContributionGroup{Repository: types.RepositoryRef{NameWithOwner: "testuser/thesis"}}
	for day := time.Date(year, 1, 2, 8, 0, 0, 0, time.UTC); day.Year() == year; day = day.AddDate(0, 0, 3) {
		group.Contributions.Nodes = append(group.Contributions.Nodes, types.RepositoryContributionNode{OccurredAt: day.Format(time.RFC3339), CommitCount: 3})
	}
	repoData := &types.RepositoryContributionsResponse{}
	repoData.User.ContributionsCollection.Commits = []types.RepositoryContributionGroup{group}
	github.InitializeGitHubClient = func() (*github.Client, error) {
		return github.NewClient(&mocks.MockGitHubClient{Username: "testuser", RepoData: repoData}), nil
	}

	tagList, err := tags.Parse([]string{"Thesis=thesis"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := GenerateSkyline(year, year, "testuser", false, filepath.Join(dir, "tagged"), false, tagList); err != nil {
		t.Fatalf("GenerateSkyline() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tagged.3mf")); err != nil {
		t.Errorf("expected a 3MF file: %v", err)
	}
	if err := GenerateSkyline(year, year, "testuser", false, filepath.Join(dir, "tagged.stl"), false, tagList); err == nil {
		t.Error("expected an error for tags with STL output")
	}
}
