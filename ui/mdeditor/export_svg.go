package mdeditor

import (
	"bytes"
	"regexp"
)

var (
	svgGradient    = regexp.MustCompile(`(?s)<(?:linear|radial)Gradient\b[^>]*\bid="([^"]+)"[^>]*>.*?</(?:linear|radial)Gradient>`)
	svgStop        = regexp.MustCompile(`<stop\b[^>]*>`)
	svgStopOpacity = regexp.MustCompile(`\s+stop-opacity="([0-9.]+)"`)
)

// dataURI is dataURI of a picture as the page needs it.
func (x *exporter) dataURI(data []byte) string {
	if x.o.Print && bytes.Contains(data[:min(len(data), 1024)], []byte("<svg")) {
		data = printableSVG(data)
	}
	return dataURI(data)
}

// printableSVG gives what a gradient paints the opacity its stops share.
// WebKit prints gradients to PDF without the opacity of their stops, which made
// the faint gloss of a badge cover its colors.
func printableSVG(data []byte) []byte {
	for _, found := range svgGradient.FindAllSubmatch(data, -1) {
		opacity, shared := "", true
		for _, stop := range svgStop.FindAll(found[0], -1) {
			own := svgStopOpacity.FindSubmatch(stop)
			if own == nil || opacity != "" && opacity != string(own[1]) {
				shared = false
				break
			}
			opacity = string(own[1])
		}
		fill := []byte(`fill="url(#` + string(found[1]) + `)"`)
		if !shared || opacity == "" || !bytes.Contains(data, fill) {
			continue
		}
		data = bytes.Replace(data, found[0], svgStopOpacity.ReplaceAll(found[0], nil), 1)
		data = bytes.ReplaceAll(data, fill, []byte(string(fill)+` fill-opacity="`+opacity+`"`))
	}
	return data
}
