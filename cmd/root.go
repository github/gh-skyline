// Package cmd is a package that contains the root command (entrypoint) for the GitHub Skyline CLI tool.
package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/cli/go-gh/v2/pkg/auth"
	"github.com/cli/go-gh/v2/pkg/browser"
	"github.com/github/gh-skyline/cmd/skyline"
	"github.com/github/gh-skyline/internal/errors"
	"github.com/github/gh-skyline/internal/github"
	"github.com/github/gh-skyline/internal/logger"
	"github.com/github/gh-skyline/internal/tags"
	"github.com/github/gh-skyline/internal/utils"
	"github.com/spf13/cobra"
)

// Command line variables and root command configuration
var (
	yearRange string
	user      string
	full      bool
	debug     bool
	web       bool
	artOnly   bool
	output    string // new output path flag
	tagSpecs  []string
)

// rootCmd is the root command for the GitHub Skyline CLI tool.
var rootCmd = &cobra.Command{
	Use:   "skyline",
	Short: "Generate a 3D model of a user's GitHub contribution history",
	Long: `GitHub Skyline creates 3D printable STL or 3MF files from GitHub contribution data.
It can generate models for specific years or year ranges for the authenticated user or an optional specified user.

Use --tag to give repositories, or groups of repositories, their own color. Repositories are
written as "owner/repo", or "repo" for the user's own, and may contain wildcards ("owner/*"):
  gh skyline --tag "Thesis:#E63946=thesis,thesis-*" --tag "Work=my-company/*"

While the model file is being generated, an ASCII preview will be displayed in the terminal.

ASCII Preview Legend:
  ' ' Empty/Sky     - No contributions
  '.' Future dates  - What contributions could you make?
  '░' Low level     - Light contribution activity
  '▒' Medium level  - Moderate contribution activity
  '▓' High level    - Heavy contribution activity
  '╻┃╽' Top level   - Last block with contributions in the week (Low, Medium, High)

Layout:
Each column represents one week. Days within each week are reordered vertically
to create a "building" effect, with empty spaces (no contributions) at the top.`,
	RunE: handleSkylineCommand,
}

// init initializes command line flags for the skyline CLI tool.
func init() {
	initFlags()
}

// Execute initializes and executes the root command for the GitHub Skyline CLI.
func Execute(_ context.Context) error {
	if err := rootCmd.Execute(); err != nil {
		return err
	}
	return nil
}

// initFlags sets up command line flags for the skyline CLI tool.
func initFlags() {
	flags := rootCmd.Flags()
	flags.StringVarP(&yearRange, "year", "y", fmt.Sprintf("%d", time.Now().Year()), "Year or year range (e.g., 2024 or 2014-2024)")
	flags.StringVarP(&user, "user", "u", "", "GitHub username (optional, defaults to authenticated user)")
	flags.BoolVarP(&full, "full", "f", false, "Generate contribution graph from join year to current year")
	flags.BoolVarP(&debug, "debug", "d", false, "Enable debug logging")
	flags.BoolVarP(&web, "web", "w", false, "Open GitHub profile (authenticated or specified user).")
	flags.BoolVarP(&artOnly, "art-only", "a", false, "Generate only ASCII preview")
	flags.StringVarP(&output, "output", "o", "", "Output file path, ending in .stl or .3mf (optional)")
	// StringArray rather than StringSlice: commas separate repositories within a tag.
	flags.StringArrayVarP(&tagSpecs, "tag", "t", nil, "Color repositories separately, as NAME[:#RRGGBB]=REPO[,REPO...] (repeatable, generates a 3MF file)")
}

// executeRootCmd is the main execution function for the root command.
func handleSkylineCommand(_ *cobra.Command, _ []string) error {
	log := logger.GetLogger()
	if debug {
		log.SetLevel(logger.DEBUG)
		if err := log.Debug("Debug logging enabled"); err != nil {
			return err
		}
	}

	client, err := github.InitializeGitHubClient()
	if err != nil {
		return errors.New(errors.NetworkError, "failed to initialize GitHub client", err)
	}

	if web {
		b := browser.New("", os.Stdout, os.Stderr)
		if err := openGitHubProfile(user, client, b); err != nil {
			return err
		}
		return nil
	}

	startYear, endYear, err := utils.ParseYearRange(yearRange)
	if err != nil {
		return fmt.Errorf("invalid year range: %v", err)
	}

	tagList, err := tags.Parse(tagSpecs)
	if err != nil {
		return err
	}

	return skyline.GenerateSkyline(startYear, endYear, user, full, output, artOnly, tagList)
}

// Browser interface matches browser.Browser functionality.
type Browser interface {
	Browse(url string) error
}

// openGitHubProfile opens the GitHub profile page for the specified user or authenticated user.
func openGitHubProfile(targetUser string, client skyline.GitHubClientInterface, b Browser) error {
	if targetUser == "" {
		username, err := client.GetAuthenticatedUser()
		if err != nil {
			return errors.New(errors.NetworkError, "failed to get authenticated user", err)
		}
		targetUser = username
	}

	hostname, _ := auth.DefaultHost()
	profileURL := fmt.Sprintf("https://%s/%s", hostname, targetUser)
	return b.Browse(profileURL)
}
