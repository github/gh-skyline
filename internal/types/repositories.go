package types //nolint:revive // package name is appropriate for this internal module

// RepositoryContribution is a number of contributions made to one repository on one day.
type RepositoryContribution struct {
	Repository string // "owner/repo"
	Date       string // YYYY-MM-DD
	Count      int
}

// RepositoryRef identifies a repository in GitHub API responses.
type RepositoryRef struct {
	NameWithOwner string `json:"nameWithOwner"`
}

// RepositoryContributionNode is a single contribution, or a day of commits, in GitHub API responses.
type RepositoryContributionNode struct {
	OccurredAt  string        `json:"occurredAt"`
	CommitCount int           `json:"commitCount"` // Only set for commit contributions
	Repository  RepositoryRef `json:"repository"`  // Only set for created repositories
}

// RepositoryContributionPage is a page of contributions in GitHub API responses.
type RepositoryContributionPage struct {
	PageInfo struct {
		HasNextPage bool `json:"hasNextPage"`
	} `json:"pageInfo"`
	Nodes []RepositoryContributionNode `json:"nodes"`
}

// RepositoryContributionGroup holds the contributions made to one repository.
type RepositoryContributionGroup struct {
	Repository    RepositoryRef              `json:"repository"`
	Contributions RepositoryContributionPage `json:"contributions"`
}

// RepositoryContributionsResponse represents contributions by repository as returned by the GitHub API.
type RepositoryContributionsResponse struct {
	User struct {
		ContributionsCollection struct {
			Commits      []RepositoryContributionGroup `json:"commits"`
			Issues       []RepositoryContributionGroup `json:"issues"`
			PullRequests []RepositoryContributionGroup `json:"pullRequests"`
			Reviews      []RepositoryContributionGroup `json:"reviews"`
			Created      RepositoryContributionPage    `json:"created"`
		} `json:"contributionsCollection"`
	} `json:"user"`
}
