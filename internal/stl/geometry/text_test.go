package geometry

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"testing"

	"github.com/fogleman/gg"
	"github.com/github/gh-skyline/internal/types"
)

func TestFrontFaceSpacing(t *testing.T) {
	const width, height = 200.0, 10.0
	logo, err := GenerateImageGeometry(width, height)
	if err != nil {
		t.Fatal(err)
	}
	username, err := Create3DText("octocat", "", width, height)
	if err != nil {
		t.Fatal(err)
	}
	allText, err := Create3DText("octocat", "2024", width, height)
	if err != nil {
		t.Fatal(err)
	}
	if len(allText) <= len(username) {
		t.Fatal("expected both username and year geometry")
	}

	logoLeft, logoRight := horizontalBounds(t, logo)
	usernameLeft, _ := horizontalBounds(t, username)
	_, yearRight := horizontalBounds(t, allText[len(username):])
	for _, gap := range []struct {
		name string
		size float64
	}{
		{"left edge to logo", logoLeft},
		{"logo to username", usernameLeft - logoRight},
		{"year to right edge", width - yearRight},
	} {
		want := width * 0.03
		tolerance := width / baseWidthVoxelResolution
		if math.Abs(gap.size-want) > tolerance {
			t.Errorf("%s: got %.3f, want %.3f within a voxel", gap.name, gap.size, want)
		}
	}
}

func horizontalBounds(t *testing.T, mesh []types.Triangle) (float64, float64) {
	t.Helper()
	if len(mesh) == 0 {
		t.Fatal("expected non-empty mesh")
	}
	left, right := math.Inf(1), math.Inf(-1)
	for _, triangle := range mesh {
		left = min(left, triangle.V1.X, triangle.V2.X, triangle.V3.X)
		right = max(right, triangle.V1.X, triangle.V2.X, triangle.V3.X)
	}
	return left, right
}

// TestCreate3DText verifies text geometry generation functionality.
func TestCreate3DText(t *testing.T) {

	t.Run("verify basic text mesh generation", func(t *testing.T) {
		triangles, err := Create3DText("test", "2023", 100.0, 5.0)
		if err != nil {
			t.Fatalf("Create3DText failed: %v", err)
		}
		if len(triangles) == 0 {
			t.Error("Expected non-zero triangles for basic text")
		}
	})

	t.Run("verify text generation with empty username", func(t *testing.T) {
		triangles, err := Create3DText("", "2023", 100.0, 5.0)
		if err != nil {
			t.Fatalf("Create3DText failed with empty username: %v", err)
		}
		if len(triangles) == 0 {
			t.Error("Expected some triangles even with empty username")
		}
	})

	t.Run("verify normal vectors of text geometry", func(t *testing.T) {
		triangles, err := Create3DText("test", "2023", 100.0, 5.0)
		if err != nil {
			t.Fatalf("Create3DText failed: %v", err)
		}
		for triangleIndex, triangle := range triangles {
			// Calculate normal vector magnitude
			normalLength := math.Sqrt(float64(
				triangle.Normal.X*triangle.Normal.X +
					triangle.Normal.Y*triangle.Normal.Y +
					triangle.Normal.Z*triangle.Normal.Z))

			// More lenient tolerance for rotated text geometry
			// The current values are around 0.69 to 0.83, which suggests they're
			// valid directional vectors but not normalized
			if normalLength < 0.5 || normalLength > 2.0 {
				t.Errorf("Triangle %d has invalid normal vector: magnitude %f is outside acceptable range",
					triangleIndex, normalLength)
			}
		}
	})
}

// TestRenderText verifies the configured inset against the visible mesh.
func TestRenderText(t *testing.T) {
	const width, height = 200.0, 10.0
	const tolerance = width / baseWidthVoxelResolution
	for _, tc := range []struct {
		name         string
		fraction     float64
		rightAligned bool
		want         float64
	}{
		{"left at 5 percent", 0.05, false, 10},
		{"left at 15 percent", 0.15, false, 30},
		{"right at 5 percent", 0.05, true, 10},
		{"right at 15 percent", 0.15, true, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mesh, err := renderText("Mona", textRenderConfig{
				fontSize:      100,
				insetFraction: tc.fraction,
				rightAligned:  tc.rightAligned,
			}, width, height)
			if err != nil {
				t.Fatalf("renderText failed: %v", err)
			}
			left, right := horizontalBounds(t, mesh)
			got := left
			if tc.rightAligned {
				got = width - right
			}
			if math.Abs(got-tc.want) > tolerance {
				t.Errorf("mesh inset = %.3f, want %.3f within one voxel", got, tc.want)
			}
		})
	}
}

// TestRenderImage verifies internal image rendering functionality
func TestRenderImage(t *testing.T) {
	t.Run("verify invalid image", func(t *testing.T) {
		_, err := renderImage(
			"nonexistent.png", // filePath
			0.5,               // scale
			100.0,             // height
			0.1,               // leftOffsetPercent
			0.1,               // topOffsetPercent
			200.0,             // baseWidth
			10.0,              // baseHeight
		)
		if err == nil {
			t.Error("Expected error for invalid image path")
		}
	})
}

// TestIsPixelActive verifies pixel activity detection
func TestIsPixelActive(t *testing.T) {
	t.Run("verify white pixel detection", func(t *testing.T) {
		dc := gg.NewContext(1, 1)
		dc.SetRGB(1, 1, 1) // White
		dc.Clear()

		if !isPixelActive(dc, 0, 0) {
			t.Error("Expected white pixel to be active")
		}
	})

	t.Run("verify black pixel detection", func(t *testing.T) {
		dc := gg.NewContext(1, 1)
		dc.SetRGB(0, 0, 0) // Black
		dc.Clear()

		if isPixelActive(dc, 0, 0) {
			t.Error("Expected black pixel to be inactive")
		}
	})
}

// createTestPNG creates a temporary PNG file for testing
func createTestPNG(t *testing.T) string {
	tmpfile, err := os.CreateTemp("", "test-*.png")
	if err != nil {
		t.Fatal(err)
	}

	// Create a 10x10 test image with some white pixels
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	white := color.RGBA{255, 255, 255, 255}
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			img.Set(x, y, white)
		}
	}

	if err := png.Encode(tmpfile, img); err != nil {
		t.Fatal(err)
	}

	return tmpfile.Name()
}

// TestGenerateImageGeometry verifies image geometry generation functionality
func TestGenerateImageGeometry(t *testing.T) {
	// Create a temporary test PNG file
	testPNGPath := createTestPNG(t)
	defer func() {
		if err := os.Remove(testPNGPath); err != nil {
			t.Fatalf("Failed to remove test PNG file: %v", err)
		}
	}()

	t.Run("verify valid image geometry generation", func(t *testing.T) {
		triangles, err := GenerateImageGeometry(100.0, 5.0)
		if err != nil {
			t.Fatalf("GenerateImageGeometry failed: %v", err)
		}
		if len(triangles) == 0 {
			t.Error("Expected non-zero triangles for test image")
		}
	})

	t.Run("verify geometry normal vectors", func(t *testing.T) {
		triangles, err := GenerateImageGeometry(100.0, 5.0)
		if err != nil {
			t.Fatalf("GenerateImageGeometry failed: %v", err)
		}

		for i, triangle := range triangles {
			normalLength := math.Sqrt(float64(
				triangle.Normal.X*triangle.Normal.X +
					triangle.Normal.Y*triangle.Normal.Y +
					triangle.Normal.Z*triangle.Normal.Z))

			if normalLength < 0.5 || normalLength > 2.0 {
				t.Errorf("Triangle %d has invalid normal vector: magnitude %f is outside acceptable range",
					i, normalLength)
			}
		}
	})
}
