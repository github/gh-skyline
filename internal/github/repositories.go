package github

import (
	"fmt"
	"time"

	"github.com/github/gh-skyline/internal/errors"
	"github.com/github/gh-skyline/internal/logger"
	"github.com/github/gh-skyline/internal/types"
)

const (
	dateFormat = "2006-01-02"

	// maxPageSize is the largest page (and repository count) the GraphQL API returns.
	maxPageSize = 100
)

// repositoryContributionsQuery fetches contributions broken down by repository.
// Commit contributions are aggregated by GitHub to one node per repository and day.
const repositoryContributionsQuery = `
    query RepositoryContributions($username: String!, $from: DateTime!, $to: DateTime!) {
        user(login: $username) {
            contributionsCollection(from: $from, to: $to) {
                commits: commitContributionsByRepository(maxRepositories: 100) {
                    repository { nameWithOwner }
                    contributions(first: 100) {
                        pageInfo { hasNextPage }
                        nodes { occurredAt commitCount }
                    }
                }
                issues: issueContributionsByRepository(maxRepositories: 100) {
                    repository { nameWithOwner }
                    contributions(first: 100) {
                        pageInfo { hasNextPage }
                        nodes { occurredAt }
                    }
                }
                pullRequests: pullRequestContributionsByRepository(maxRepositories: 100) {
                    repository { nameWithOwner }
                    contributions(first: 100) {
                        pageInfo { hasNextPage }
                        nodes { occurredAt }
                    }
                }
                reviews: pullRequestReviewContributionsByRepository(maxRepositories: 100) {
                    repository { nameWithOwner }
                    contributions(first: 100) {
                        pageInfo { hasNextPage }
                        nodes { occurredAt }
                    }
                }
                created: repositoryContributions(first: 100) {
                    pageInfo { hasNextPage }
                    nodes { occurredAt repository { nameWithOwner } }
                }
            }
        }
    }`

// FetchRepositoryContributions retrieves a user's contributions for a year, broken down by repository and day.
// Contributions the authenticated user has no access to are not included.
func (c *Client) FetchRepositoryContributions(username string, year int) ([]types.RepositoryContribution, error) {
	if username == "" {
		return nil, errors.New(errors.ValidationError, "username cannot be empty", nil)
	}

	var result []types.RepositoryContribution
	now := time.Now().UTC()
	// A quarter has fewer than 100 days, so its daily commit nodes always fit on one page.
	for month := time.January; month <= time.December; month += 3 {
		from := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
		// The extra day covers users whose time zone is ahead of UTC.
		if from.After(now.AddDate(0, 0, 1)) {
			break
		}
		contributions, err := c.fetchRepositoryWindow(username, from, from.AddDate(0, 3, -1))
		if err != nil {
			return nil, err
		}
		result = append(result, contributions...)
	}
	return result, nil
}

// fetchRepositoryWindow fetches the inclusive range of days from first to last.
// If GitHub truncated the response, the range is halved and both parts are fetched separately.
func (c *Client) fetchRepositoryWindow(username string, first, last time.Time) ([]types.RepositoryContribution, error) {
	variables := map[string]interface{}{
		"username": username,
		"from":     first.Format(dateFormat) + "T00:00:00Z",
		"to":       last.Format(dateFormat) + "T23:59:59Z",
	}

	var response types.RepositoryContributionsResponse
	if err := c.api.Do(repositoryContributionsQuery, variables, &response); err != nil {
		return nil, errors.New(errors.NetworkError, "failed to fetch contributions by repository", err)
	}

	contributions, truncated := flattenRepositoryContributions(&response, first.Format(dateFormat), last.Format(dateFormat))
	if !truncated {
		return contributions, nil
	}

	days := int(last.Sub(first).Hours()/24) + 1
	if days <= 1 {
		msg := fmt.Sprintf("Too many contributions on %s to attribute all of them to a repository", first.Format(dateFormat))
		if err := logger.GetLogger().Warning("%s", msg); err != nil {
			return nil, err
		}
		return contributions, nil
	}

	middle := first.AddDate(0, 0, days/2)
	left, err := c.fetchRepositoryWindow(username, first, middle.AddDate(0, 0, -1))
	if err != nil {
		return nil, err
	}
	right, err := c.fetchRepositoryWindow(username, middle, last)
	if err != nil {
		return nil, err
	}
	return append(left, right...), nil
}

// flattenRepositoryContributions converts a response to a flat list and reports whether it was truncated.
// Entries outside of the requested dates are dropped so adjacent windows never count a day twice.
func flattenRepositoryContributions(response *types.RepositoryContributionsResponse, firstDate, lastDate string) ([]types.RepositoryContribution, bool) {
	var result []types.RepositoryContribution
	add := func(repository, occurredAt string, count int) {
		if len(occurredAt) < len(dateFormat) {
			return
		}
		date := occurredAt[:len(dateFormat)]
		if date < firstDate || date > lastDate {
			return
		}
		result = append(result, types.RepositoryContribution{Repository: repository, Date: date, Count: count})
	}

	collection := response.User.ContributionsCollection
	truncated := collection.Created.PageInfo.HasNextPage
	for _, node := range collection.Created.Nodes {
		add(node.Repository.NameWithOwner, node.OccurredAt, 1)
	}
	for _, repositories := range [][]types.RepositoryContributionGroup{collection.Issues, collection.PullRequests, collection.Reviews} {
		truncated = truncated || len(repositories) >= maxPageSize
		for _, group := range repositories {
			truncated = truncated || group.Contributions.PageInfo.HasNextPage
			for _, node := range group.Contributions.Nodes {
				add(group.Repository.NameWithOwner, node.OccurredAt, 1)
			}
		}
	}
	truncated = truncated || len(collection.Commits) >= maxPageSize
	for _, group := range collection.Commits {
		truncated = truncated || group.Contributions.PageInfo.HasNextPage
		for _, node := range group.Contributions.Nodes {
			add(group.Repository.NameWithOwner, node.OccurredAt, node.CommitCount)
		}
	}
	return result, truncated
}
