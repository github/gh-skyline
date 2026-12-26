package stl

import (
	"archive/zip"
	"encoding/xml"
	"math"
	"path/filepath"
	"testing"

	"github.com/github/gh-skyline/internal/tags"
	"github.com/github/gh-skyline/internal/types"
)

type modelXML struct {
	Materials []struct {
		Name  string `xml:"name,attr"`
		Color string `xml:"displaycolor,attr"`
	} `xml:"resources>basematerials>base"`
	Objects []struct {
		ID       int    `xml:"id,attr"`
		Name     string `xml:"name,attr"`
		Material int    `xml:"pindex,attr"`
		Vertices []struct {
			X float64 `xml:"x,attr"`
			Y float64 `xml:"y,attr"`
			Z float64 `xml:"z,attr"`
		} `xml:"mesh>vertices>vertex"`
		Triangles []struct {
			V1 int `xml:"v1,attr"`
			V2 int `xml:"v2,attr"`
			V3 int `xml:"v3,attr"`
		} `xml:"mesh>triangles>triangle"`
		Components []struct {
			ID int `xml:"objectid,attr"`
		} `xml:"components>component"`
	} `xml:"resources>object"`
	Item struct {
		ID int `xml:"objectid,attr"`
	} `xml:"build>item"`
}

func read3MF(t *testing.T, path string) modelXML {
	t.Helper()
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("failed to open 3MF: %v", err)
	}
	defer func() { _ = archive.Close() }()
	file, err := archive.Open("3D/3dmodel.model")
	if err != nil {
		t.Fatalf("failed to open model: %v", err)
	}
	defer func() { _ = file.Close() }()
	var model modelXML
	if err := xml.NewDecoder(file).Decode(&model); err != nil {
		t.Fatalf("failed to decode model: %v", err)
	}
	return model
}

func TestGenerate3MFRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skyline.3mf")
	contributions := [][][]types.ContributionDay{
		{{{Date: "2023-01-01", ContributionCount: 4}}},
		{{{Date: "2024-01-01", ContributionCount: 4}, {Date: "2024-01-02", ContributionCount: 1}, {Date: "2024-01-03"}}},
	}
	tagList := []tags.Tag{{Name: `R&D "x"`, Color: "#E63946"}, {Name: "Unused", Color: "#1F78B4"}}
	counts := tags.DayCounts{"2023-01-01": {4, 0}, "2024-01-01": {1, 0}}

	if err := Generate3MFRange(contributions, tagList, counts, path, "mona", 2023, 2024); err != nil {
		t.Fatalf("Generate3MFRange() error = %v", err)
	}
	model := read3MF(t, path)

	// Unused has no geometry and is left out; the last object joins the others.
	wantNames := []string{"Base", "Text", "Contributions", `R&D "x"`, "GitHub Skyline"}
	if len(model.Objects) != len(wantNames) {
		t.Fatalf("got %d objects, want %d", len(model.Objects), len(wantNames))
	}
	for i, object := range model.Objects {
		if object.Name != wantNames[i] {
			t.Errorf("object %d is named %q, want %q", i, object.Name, wantNames[i])
		}
	}
	tagged := model.Objects[3]
	if got := model.Materials[tagged.Material].Color; got != "#E63946" {
		t.Errorf("tag color = %s", got)
	}
	if assembly := model.Objects[4]; len(assembly.Components) != 4 || model.Item.ID != assembly.ID {
		t.Errorf("parts are not joined by the built object: %+v", assembly)
	}

	// 2023 is a full-height tagged column, 2024 is tagged in its top quarter only.
	if len(tagged.Vertices) != 16 || len(tagged.Triangles) != 24 {
		t.Fatalf("got %d vertices and %d triangles, want 16 and 24", len(tagged.Vertices), len(tagged.Triangles))
	}
	lowest, highest := math.Inf(1), math.Inf(-1)
	for _, vertex := range tagged.Vertices[8:] {
		lowest, highest = min(lowest, vertex.Z), max(highest, vertex.Z)
	}
	if lowest != 18.75 || highest != 25 {
		t.Errorf("tagged segment spans %v to %v, want 18.75 to 25", lowest, highest)
	}

	// Every edge must be used once in each direction, or slicers report a broken mesh.
	for _, object := range model.Objects[:4] {
		edges := make(map[[2]int]int)
		for _, tri := range object.Triangles {
			edges[[2]int{tri.V1, tri.V2}]++
			edges[[2]int{tri.V2, tri.V3}]++
			edges[[2]int{tri.V3, tri.V1}]++
		}
		for edge, count := range edges {
			if count != 1 || edges[[2]int{edge[1], edge[0]}] != 1 {
				t.Fatalf("%s: edge %v is not manifold", object.Name, edge)
			}
		}
	}
}

func TestWrite3MFErrors(t *testing.T) {
	if err := Write3MF("", nil); err == nil {
		t.Error("expected an error for an empty filename")
	}
	if err := Write3MF(filepath.Join(t.TempDir(), "missing", "x.3mf"), nil); err == nil {
		t.Error("expected an error for a missing directory")
	}
}
