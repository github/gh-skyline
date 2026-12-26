package stl

import (
	"fmt"

	"github.com/github/gh-skyline/internal/errors"
	"github.com/github/gh-skyline/internal/logger"
	"github.com/github/gh-skyline/internal/stl/geometry"
	"github.com/github/gh-skyline/internal/tags"
	"github.com/github/gh-skyline/internal/types"
)

// untaggedColor is the color of everything that does not belong to a tag.
const untaggedColor = "#D0D7DE"

// Generate3MFRange creates a 3D model like GenerateSTLRange, but writes it to a 3MF file in which
// the contributions of every tag form a separate part with the tag's color.
func Generate3MFRange(contributions [][][]types.ContributionDay, tagList []tags.Tag, tagCounts tags.DayCounts, outputPath, username string, startYear, endYear int) error {
	if err := validateRange(contributions, outputPath, username); err != nil {
		return err
	}
	dimensions, err := calculateDimensions(len(contributions))
	if err != nil {
		return errors.Wrap(err, "failed to calculate dimensions")
	}

	parts, err := generateParts(contributions, tagList, tagCounts, dimensions, username, startYear, endYear)
	if err != nil {
		return errors.Wrap(err, "failed to generate geometry")
	}
	if err := Write3MF(outputPath, parts); err != nil {
		return errors.Wrap(err, "failed to write 3MF file")
	}

	if err := logger.GetLogger().Info("3MF file written successfully to: %s", outputPath); err != nil {
		return errors.Wrap(err, "failed to log info message")
	}
	return nil
}

// generateParts builds the base, text, untagged contributions, and one part per tag.
func generateParts(contributions [][][]types.ContributionDay, tagList []tags.Tag, tagCounts tags.DayCounts, dims modelDimensions, username string, startYear, endYear int) ([]Part, error) {
	base := make(chan geometryResult, 1)
	text := make(chan geometryResult, 1)
	logo := make(chan geometryResult, 1)
	go generateBase(dims, base)
	go generateText(username, startYear, endYear, dims, text)
	go generateLogo(dims, logo)

	parts := []Part{{Name: "Base", Color: untaggedColor}, {Name: "Text", Color: untaggedColor}, {Name: "Contributions", Color: untaggedColor}}
	for _, component := range []struct {
		part int
		ch   <-chan geometryResult
	}{{0, base}, {1, text}, {1, logo}} {
		result := <-component.ch
		if result.err != nil {
			return nil, result.err
		}
		parts[component.part].Triangles = append(parts[component.part].Triangles, result.triangles...)
	}

	for _, tag := range tagList {
		parts = append(parts, Part{Name: tag.Name, Color: tag.Color})
	}
	maxContribution := findMaxContributionsAcrossYears(contributions)
	for i, year := range contributions {
		// The most recent year is at the front
		yearOffset := len(contributions) - 1 - i
		groups, err := geometry.CreateTaggedContributionGeometry(year, tagCounts, len(tagList), yearOffset, maxContribution)
		if err != nil {
			return nil, errors.Wrap(err, fmt.Sprintf("failed to generate columns for year index %d", i))
		}
		for j, triangles := range groups {
			parts[2+j].Triangles = append(parts[2+j].Triangles, triangles...)
		}
	}
	return parts, nil
}
