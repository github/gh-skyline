// Package skyline provides the entry point for the GitHub Skyline Generator.
// It generates a 3D model of GitHub contributions in STL or 3MF format.
package skyline

import (
	"fmt"
	"maps"
	"time"

	"github.com/github/gh-skyline/internal/ascii"
	"github.com/github/gh-skyline/internal/errors"
	"github.com/github/gh-skyline/internal/github"
	"github.com/github/gh-skyline/internal/logger"
	"github.com/github/gh-skyline/internal/stl"
	"github.com/github/gh-skyline/internal/tags"
	"github.com/github/gh-skyline/internal/types"
	"github.com/github/gh-skyline/internal/utils"
)

// GitHubClientInterface defines the methods for interacting with GitHub API
type GitHubClientInterface interface {
	GetAuthenticatedUser() (string, error)
	GetUserJoinYear(username string) (int, error)
	FetchContributions(username string, year int) (*types.ContributionsResponse, error)
}

// GenerateSkyline creates a 3D model with ASCII art preview of GitHub contributions for the specified year range, or "full lifetime" of the user.
// Contributions to repositories covered by tagList become separately colored parts, which requires 3MF output.
func GenerateSkyline(startYear, endYear int, targetUser string, full bool, output string, artOnly bool, tagList []tags.Tag) error {
	defaultExtension := utils.ExtensionSTL
	if len(tagList) > 0 {
		if utils.HasExtension(output, utils.ExtensionSTL) {
			return errors.New(errors.ValidationError, "STL files cannot store colors: use a .3mf output file with --tag", nil)
		}
		defaultExtension = utils.Extension3MF
	}

	log := logger.GetLogger()

	client, err := github.InitializeGitHubClient()
	if err != nil {
		return errors.New(errors.NetworkError, "failed to initialize GitHub client", err)
	}

	if targetUser == "" {
		if err := log.Debug("No target user specified, using authenticated user"); err != nil {
			return err
		}
		username, err := client.GetAuthenticatedUser()
		if err != nil {
			return errors.New(errors.NetworkError, "failed to get authenticated user", err)
		}
		targetUser = username
	}

	if full {
		joinYear, err := client.GetUserJoinYear(targetUser)
		if err != nil {
			return errors.New(errors.NetworkError, "failed to get user join year", err)
		}
		startYear = joinYear
		endYear = time.Now().Year()
	}

	var allContributions [][][]types.ContributionDay
	tagCounts := make(tags.DayCounts)
	for year := startYear; year <= endYear; year++ {
		contributions, err := fetchContributionData(client, targetUser, year)
		if err != nil {
			return err
		}
		allContributions = append(allContributions, contributions)

		if len(tagList) > 0 {
			repositoryContributions, err := client.FetchRepositoryContributions(targetUser, year)
			if err != nil {
				return err
			}
			maps.Copy(tagCounts, tags.CountByDay(tagList, targetUser, repositoryContributions, contributions))
		}

		// Generate ASCII art for each year
		asciiArt, err := ascii.GenerateASCII(contributions, targetUser, year, (year == startYear) && !artOnly, !artOnly)
		if err != nil {
			if warnErr := log.Warning("Failed to generate ASCII preview: %v", err); warnErr != nil {
				return warnErr
			}
		} else {
			fmt.Println(asciiArt)
		}
	}

	printTagSummary(tagList, tagCounts)

	if !artOnly {
		// Generate filename
		outputPath := utils.GenerateOutputFilename(targetUser, startYear, endYear, output, defaultExtension)

		if utils.HasExtension(outputPath, utils.Extension3MF) {
			return stl.Generate3MFRange(allContributions, tagList, tagCounts, outputPath, targetUser, startYear, endYear)
		}

		// Generate the STL file
		if len(allContributions) == 1 {
			return stl.GenerateSTL(allContributions[0], outputPath, targetUser, startYear)
		}
		return stl.GenerateSTLRange(allContributions, outputPath, targetUser, startYear, endYear)
	}

	return nil
}

// printTagSummary lists how many contributions were found for each tag.
func printTagSummary(tagList []tags.Tag, tagCounts tags.DayCounts) {
	for i, tag := range tagList {
		total := 0
		for _, counts := range tagCounts {
			total += counts[i]
		}
		hint := ""
		if total == 0 {
			hint = " - check the repository names and your access to them"
		}
		fmt.Printf("Tag %s (%s): %d contributions%s\n", tag.Name, tag.Color, total, hint)
	}
}

// fetchContributionData retrieves and formats the contribution data for the specified year.
func fetchContributionData(client *github.Client, username string, year int) ([][]types.ContributionDay, error) {
	response, err := client.FetchContributions(username, year)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch contributions: %w", err)
	}

	// Convert weeks data to 2D array for STL generation
	weeks := response.User.ContributionsCollection.ContributionCalendar.Weeks
	contributionGrid := make([][]types.ContributionDay, len(weeks))
	for i, week := range weeks {
		contributionGrid[i] = week.ContributionDays
	}

	return contributionGrid, nil
}
