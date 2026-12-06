package render

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eduardomedina230/zplstudio/internal/parser"
)

// BenchmarkExamples renders each example the way /v1/render does: parse,
// draw, and encode as PDF. The parallel variant shows whether renders on
// different cores slow each other down.
func BenchmarkExamples(b *testing.B) {
	examples, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.zpl"))
	if err != nil || len(examples) == 0 {
		b.Fatalf("no examples: %v", err)
	}
	for _, path := range examples {
		raw, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		zpl := string(raw)
		name := strings.TrimSuffix(filepath.Base(path), ".zpl")
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				renderPDF(b, zpl)
			}
		})
		b.Run(name+"/parallel", func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					renderPDF(b, zpl)
				}
			})
		})
	}
}

func renderPDF(b *testing.B, zpl string) {
	parsed := parser.Parse(zpl)
	imgs, _, err := Render(context.Background(), parsed.Labels, Options{DPMM: 8})
	if err != nil {
		b.Fatal(err)
	}
	pages := make([]image.Image, len(imgs))
	for i, img := range imgs {
		pages[i] = img
	}
	if _, err := EncodePDF(pages, 8); err != nil {
		b.Fatal(err)
	}
}
