package geometry

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"os"

	"github.com/fogleman/gg"
	"github.com/github/gh-skyline/internal/errors"
	"github.com/github/gh-skyline/internal/types"
)

const (
	baseWidthVoxelResolution = 2000 // Number of voxels across the skyline face
	voxelDepth               = 1.0  // Distance to come out of face

	logoScale     = 0.4  // Percent
	logoTopOffset = 0.15 // Percent
	frontFaceGap  = 0.03 // Fraction of the base width

	usernameFontSize = 120.0
	yearFontSize     = 100.0
)

// textRenderConfig specifies the font and inset from the aligned edge of the face.
type textRenderConfig struct {
	fontSize      float64
	insetFraction float64
	rightAligned  bool
}

// Create3DText generates 3D text geometry for the username and year.
func Create3DText(username string, year string, baseWidth float64, baseHeight float64) ([]types.Triangle, error) {
	if username == "" {
		username = "anonymous"
	}

	logoRight, err := logoRightEdgeFraction()
	if err != nil {
		return nil, err
	}

	usernameTriangles, err := renderText(
		username,
		textRenderConfig{fontSize: usernameFontSize, insetFraction: logoRight + frontFaceGap},
		baseWidth,
		baseHeight,
	)
	if err != nil {
		return nil, err
	}

	yearTriangles, err := renderText(
		year,
		textRenderConfig{fontSize: yearFontSize, insetFraction: frontFaceGap, rightAligned: true},
		baseWidth,
		baseHeight,
	)
	if err != nil {
		return nil, err
	}

	return append(usernameTriangles, yearTriangles...), nil
}

// logoRightEdgeFraction returns the horizontal extent of the embossed logo,
// including the last image column's voxel width.
func logoRightEdgeFraction() (float64, error) {
	logo, err := embeddedAssets.ReadFile("assets/invertocat.png")
	if err != nil {
		return 0, errors.New(errors.IOError, "failed to open embedded logo", err)
	}
	dimensions, err := png.DecodeConfig(bytes.NewReader(logo))
	if err != nil {
		return 0, errors.New(errors.IOError, "failed to read logo dimensions", err)
	}
	return frontFaceGap + (float64(dimensions.Width-1)*logoScale+1)/baseWidthVoxelResolution, nil
}

// renderText places vertically centered text at the configured horizontal inset.
func renderText(text string, config textRenderConfig, baseWidth float64, baseHeight float64) ([]types.Triangle, error) {
	// Create a rendering context for the face of the skyline
	faceWidthRes := baseWidthVoxelResolution
	faceHeightRes := int(float64(faceWidthRes) * baseHeight / baseWidth)

	// Create image representing the skyline face
	dc := gg.NewContext(faceWidthRes, faceHeightRes)
	dc.SetRGB(0, 0, 0)
	dc.Clear()
	dc.SetRGB(1, 1, 1)

	// Load font into context
	fontPath, cleanup, err := writeTempFont(PrimaryFont)
	if err != nil {
		// Try fallback font
		fontPath, cleanup, err = writeTempFont(FallbackFont)
		if err != nil {
			return nil, errors.New(errors.IOError, "failed to load any fonts", err)
		}
	}
	if err := dc.LoadFontFace(fontPath, config.fontSize); err != nil {
		return nil, errors.New(errors.IOError, "failed to load font", err)
	}

	inset := int(math.Round(float64(faceWidthRes) * config.insetFraction))
	anchor, alignment := inset, 0.0
	if config.rightAligned {
		anchor, alignment = faceWidthRes-inset, 1.0
	}
	dc.DrawStringAnchored(text, float64(anchor), float64(faceHeightRes)*0.5, alignment, 0.5)
	shift := textEdgeShift(dc, anchor, config.rightAligned)

	// Convert context image pixels into voxels
	var triangles []types.Triangle
	for x := 0; x < faceWidthRes; x++ {
		faceX := x + shift
		if faceX < 0 || faceX >= faceWidthRes {
			continue
		}
		for y := 0; y < faceHeightRes; y++ {
			if isPixelActive(dc, x, y) {
				voxel, err := createVoxelOnFace(
					float64(faceX),
					float64(y),
					voxelDepth,
					baseWidth,
					baseHeight,
				)
				if err != nil {
					return nil, errors.New(errors.STLError, "failed to create cube", err)
				}

				triangles = append(triangles, voxel...)
			}
		}
	}

	defer cleanup()

	return triangles, nil
}

// textEdgeShift accounts for the space between the font anchor and visible ink.
func textEdgeShift(dc *gg.Context, anchor int, rightAligned bool) int {
	start, step, target := 0, 1, anchor
	if rightAligned {
		start, step, target = dc.Width()-1, -1, anchor-1
	}
	for x := start; x >= 0 && x < dc.Width(); x += step {
		for y := 0; y < dc.Height(); y++ {
			if isPixelActive(dc, x, y) {
				return target - x
			}
		}
	}
	return 0
}

// createVoxelOnFace creates a voxel on the face of a skyline by generating a cube at the specified coordinates.
// The function takes in the x, y coordinates and height.
// It returns a slice of types.Triangle representing the cube and an error if the cube creation fails.
//
// Parameters:
//
//	x (float64): The x-coordinate on the skyline face (left to right).
//	y (float64): The y-coordinate on the skyline face (top to bottom).
//	height (float64): Distance coming out of the face.
//
// Returns:
//
//	([]types.Triangle, error): A slice of triangles representing the cube and an error if any.
func createVoxelOnFace(x float64, y float64, height float64, baseWidth float64, baseHeight float64) ([]types.Triangle, error) {
	// Mapping resolution
	xResolution := float64(baseWidthVoxelResolution)
	yResolution := xResolution * baseHeight / baseWidth

	// Pixel size
	voxelSize := 1.0

	// Scale coordinate to face resolution
	x = (x / xResolution) * baseWidth
	y = (y / yResolution) * baseHeight
	voxelSizeX := (voxelSize / xResolution) * baseWidth
	voxelSizeY := (voxelSize / yResolution) * baseHeight

	cube, err := CreateCube(
		// Location (from top left corner of skyline face)
		x,             // x - Left to right
		-height,       // y - Negative comes out of face. Positive goes into face.
		-voxelSizeY-y, // z - Bottom to top

		// Size
		voxelSizeX, // x length - left to right from specified point
		height,     // thickness - distance coming out of face
		voxelSizeY, // y length - bottom to top from specified point
	)

	return cube, err
}

// GenerateImageGeometry creates 3D geometry from the embedded logo image.
func GenerateImageGeometry(baseWidth float64, baseHeight float64) ([]types.Triangle, error) {
	// Get temporary image file
	imgPath, cleanup, err := getEmbeddedImage()
	if err != nil {
		return nil, err
	}

	defer cleanup()

	return renderImage(
		imgPath,
		logoScale,
		voxelDepth,
		frontFaceGap,
		logoTopOffset,
		baseWidth,
		baseHeight,
	)
}

// renderImage generates 3D geometry for the given image configuration.
func renderImage(filePath string, scale float64, height float64, leftOffsetPercent float64, topOffsetPercent float64, baseWidth float64, baseHeight float64) ([]types.Triangle, error) {

	// Get voxel resolution of base face
	faceWidthRes := baseWidthVoxelResolution
	faceHeightRes := int(float64(faceWidthRes) * baseHeight / baseWidth)

	// Load image from file
	reader, err := os.Open(filePath)
	if err != nil {
		return nil, errors.New(errors.IOError, "failed to open image", err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			closeErr := errors.New(errors.IOError, "failed to close reader", err)
			// Log the error or handle it appropriately
			fmt.Println(closeErr)
		}
	}()
	img, err := png.Decode(reader)
	if err != nil {
		return nil, errors.New(errors.IOError, "failed to decode PNG", err)
	}

	// Get image size
	bounds := img.Bounds()
	logoWidth := bounds.Max.X
	logoHeight := bounds.Max.Y

	// Transfer image pixels onto face of skyline as voxels
	var triangles []types.Triangle
	for x := 0; x < logoWidth; x++ {
		for y := logoHeight - 1; y >= 0; y-- {
			// Get pixel color and alpha
			r, _, _, a := img.At(x, y).RGBA()

			// If pixel is active (white) and not fully transparent, create a voxel
			if a > 32768 && r > 32768 {

				voxel, err := createVoxelOnFace(
					(leftOffsetPercent*float64(faceWidthRes))+float64(x)*scale,
					(topOffsetPercent*float64(faceHeightRes))+float64(y)*scale,
					height,
					baseWidth,
					baseHeight,
				)

				if err != nil {
					return nil, errors.New(errors.STLError, "failed to create cube", err)
				}

				triangles = append(triangles, voxel...)
			}
		}
	}

	return triangles, nil
}

// isPixelActive checks if a pixel is active (white) in the given context.
func isPixelActive(dc *gg.Context, x, y int) bool {
	r, _, _, _ := dc.Image().At(x, y).RGBA()
	return r > 32768
}
