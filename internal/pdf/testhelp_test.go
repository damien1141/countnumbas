package pdf

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
	"testing"
)

type textRunProbe struct {
	x, y     float64
	size     float64
	text     string
	rightEnd float64
}

var reProbe = regexp.MustCompile(`/(F\d+) ([\d.-]+) Tf 1 0 0 1 ([\d.-]+) ([\d.-]+) Tm \(((?:[^()\\]|\\.)*)\) Tj`)

// parseTextRuns extracts positioned text from the document's content streams so
// geometry can be asserted directly instead of inferred.
func parseTextRuns(t *testing.T, body []byte) []textRunProbe {
	t.Helper()
	var out []textRunProbe
	rest := body
	for {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			break
		}
		start := i + len("stream\n")
		end := bytes.Index(rest[start:], []byte("\nendstream"))
		if end < 0 {
			break
		}
		raw := rest[start : start+end]
		rest = rest[start+end:]
		zr, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			continue
		}
		plain, _ := io.ReadAll(zr)
		zr.Close()
		for _, m := range reProbe.FindAllStringSubmatch(string(plain), -1) {
			size, _ := strconv.ParseFloat(m[2], 64)
			x, _ := strconv.ParseFloat(m[3], 64)
			y, _ := strconv.ParseFloat(m[4], 64)
			text := m[5]
			face := Helvetica
			if m[1] == "F5" || m[1] == "F6" || m[1] == "F7" || m[1] == "F8" {
				face = Times
			}
			out = append(out, textRunProbe{
				x: x, y: y, size: size, text: text,
				rightEnd: x + WidthOf(text, face, size),
			})
		}
	}
	return out
}
