package render

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eduardomedina230/zplstudio/internal/parser"
)

func TestGoldenExamples(t *testing.T) {
	examples, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.zpl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(examples) == 0 {
		t.Fatal("no examples")
	}
	for _, path := range examples {
		path := path
		name := strings.TrimSuffix(filepath.Base(path), ".zpl")
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			parsed := parser.Parse(string(raw))
			if len(parsed.Labels) != 1 {
				t.Fatalf("labels: %d warnings: %+v", len(parsed.Labels), parsed.Warnings)
			}
			imgs, _, err := Render(context.Background(), parsed.Labels, Options{DPMM: 8})
			if err != nil {
				t.Fatal(err)
			}
			got, err := EncodePNG(imgs[0])
			if err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join("..", "..", "testdata", "golden", name+".png")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("read golden: %v (run make golden)", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("golden mismatch for %s (%d bytes vs %d); run make golden", name, len(got), len(want))
			}
		})
	}
}
