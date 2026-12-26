package stl

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/github/gh-skyline/internal/errors"
	"github.com/github/gh-skyline/internal/types"
)

// Part is a named, single-colored piece of a 3MF model.
type Part struct {
	Name      string
	Color     string // #RRGGBB
	Triangles []types.Triangle
}

const (
	// trianglesPerSolid is the number of triangles of a box. All model geometry is made of boxes.
	trianglesPerSolid = 12

	contentTypesXML = xml.Header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
 <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
 <Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/>
</Types>
`
	relationshipsXML = xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
 <Relationship Target="/3D/3dmodel.model" Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/>
</Relationships>
`
)

// Write3MF writes the parts to a 3MF file as one object, so slicers keep them aligned
// while still allowing a filament to be assigned to each part. Empty parts are skipped.
func Write3MF(filename string, parts []Part) (err error) {
	if filename == "" {
		return errors.New(errors.ValidationError, "3MF filename cannot be empty", nil)
	}

	file, err := os.Create(filename)
	if err != nil {
		return errors.New(errors.IOError, "failed to create 3MF file", err)
	}
	defer func() {
		if cerr := file.Close(); cerr != nil && err == nil {
			err = errors.New(errors.IOError, "failed to close 3MF file", cerr)
		}
	}()

	if err := write3MFPackage(file, parts); err != nil {
		return errors.New(errors.IOError, "failed to write 3MF file", err)
	}
	return nil
}

// write3MFPackage writes the zip container with its metadata and the model itself.
func write3MFPackage(w io.Writer, parts []Part) error {
	archive := zip.NewWriter(w)
	for _, entry := range []struct{ name, content string }{
		{"[Content_Types].xml", contentTypesXML},
		{"_rels/.rels", relationshipsXML},
	} {
		entryWriter, err := archive.Create(entry.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entryWriter, entry.content); err != nil {
			return err
		}
	}

	modelWriter, err := archive.Create("3D/3dmodel.model")
	if err != nil {
		return err
	}
	// bufio.Writer remembers the first write error and returns it from Flush.
	buffered := bufio.NewWriterSize(modelWriter, bufferSize)
	writeModelXML(buffered, parts)
	if err := buffered.Flush(); err != nil {
		return err
	}
	return archive.Close()
}

// writeModelXML writes the 3MF model: one material and mesh per part, joined by a single object.
func writeModelXML(w *bufio.Writer, parts []Part) {
	const materialsID = 1

	var used []Part
	for _, part := range parts {
		if len(part.Triangles) > 0 {
			used = append(used, part)
		}
	}

	print3MF(w, xml.Header+`<model unit="millimeter" xml:lang="en-US" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02">
 <metadata name="Title">GitHub Skyline</metadata>
 <resources>
  <basematerials id="%d">
`, materialsID)
	for _, part := range used {
		print3MF(w, "   <base name=\"%s\" displaycolor=\"%s\"/>\n", escapeXML(part.Name), escapeXML(part.Color))
	}
	print3MF(w, "  </basematerials>\n")

	firstObjectID := materialsID + 1
	for i, part := range used {
		print3MF(w, "  <object id=\"%d\" type=\"model\" name=\"%s\" pid=\"%d\" pindex=\"%d\">\n",
			firstObjectID+i, escapeXML(part.Name), materialsID, i)
		writeMeshXML(w, part.Triangles)
		print3MF(w, "  </object>\n")
	}

	assemblyID := firstObjectID + len(used)
	print3MF(w, "  <object id=\"%d\" type=\"model\" name=\"GitHub Skyline\">\n   <components>\n", assemblyID)
	for i := range used {
		print3MF(w, "    <component objectid=\"%d\"/>\n", firstObjectID+i)
	}
	// 3MF requires positive coordinates for printing, but the model extends below zero.
	offset := positiveOffset(used)
	print3MF(w, "   </components>\n  </object>\n </resources>\n <build>\n  <item objectid=\"%d\" transform=\"1 0 0 0 1 0 0 0 1 %s %s %s\"/>\n </build>\n</model>\n",
		assemblyID, formatCoordinate(offset.X), formatCoordinate(offset.Y), formatCoordinate(offset.Z))
}

// writeMeshXML writes a mesh. Vertices are shared within each box but not between boxes:
// touching boxes would otherwise share edges, which slicers report as non-manifold.
func writeMeshXML(w *bufio.Writer, triangles []types.Triangle) {
	print3MF(w, "   <mesh>\n    <vertices>\n")
	indices := make([]int, 0, len(triangles)*3)
	vertexCount := 0
	solid := make(map[types.Point3D]int, 8)
	for i, triangle := range triangles {
		if i%trianglesPerSolid == 0 {
			clear(solid)
		}
		for _, vertex := range [3]types.Point3D{triangle.V1, triangle.V2, triangle.V3} {
			index, ok := solid[vertex]
			if !ok {
				index = vertexCount
				solid[vertex] = index
				vertexCount++
				print3MF(w, "<vertex x=\"%s\" y=\"%s\" z=\"%s\"/>\n",
					formatCoordinate(vertex.X), formatCoordinate(vertex.Y), formatCoordinate(vertex.Z))
			}
			indices = append(indices, index)
		}
	}
	print3MF(w, "    </vertices>\n    <triangles>\n")
	for i := 0; i+2 < len(indices); i += 3 {
		print3MF(w, "<triangle v1=\"%d\" v2=\"%d\" v3=\"%d\"/>\n", indices[i], indices[i+1], indices[i+2])
	}
	print3MF(w, "    </triangles>\n   </mesh>\n")
}

// positiveOffset returns the translation that moves the model's lowest corner to the origin.
func positiveOffset(parts []Part) types.Point3D {
	var lowest types.Point3D
	for _, part := range parts {
		for _, triangle := range part.Triangles {
			for _, vertex := range [3]types.Point3D{triangle.V1, triangle.V2, triangle.V3} {
				lowest.X = min(lowest.X, vertex.X)
				lowest.Y = min(lowest.Y, vertex.Y)
				lowest.Z = min(lowest.Z, vertex.Z)
			}
		}
	}
	return types.Point3D{X: 0 - lowest.X, Y: 0 - lowest.Y, Z: 0 - lowest.Z}
}

// print3MF formats to the buffered writer. Its errors are sticky and reported by the final Flush.
func print3MF(w *bufio.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// formatCoordinate formats a coordinate with 32-bit precision, like the STL output.
func formatCoordinate(value float64) string {
	return strconv.FormatFloat(float64(float32(value)), 'f', -1, 32)
}

func escapeXML(text string) string {
	var buffer bytes.Buffer
	// Writing to a bytes.Buffer cannot fail.
	_ = xml.EscapeText(&buffer, []byte(text))
	return buffer.String()
}
