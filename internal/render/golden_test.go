package render

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// TestConcurrentRendersMatch renders an example from many goroutines at once.
// Faces are pooled and shared across renders, so every copy must still come
// out identical.
func TestConcurrentRendersMatch(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "examples", "shipping-4x6.zpl"))
	if err != nil {
		t.Fatal(err)
	}
	labels := parser.Parse(string(raw)).Labels
	render := func() []byte {
		imgs, _, err := Render(context.Background(), labels, Options{DPMM: 8})
		if err != nil {
			t.Error(err)
			return nil
		}
		png, err := EncodePNG(imgs[0])
		if err != nil {
			t.Error(err)
		}
		return png
	}
	want := render()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 4 {
				if got := render(); !bytes.Equal(got, want) {
					t.Error("a concurrent render differs")
					return
				}
			}
		})
	}
	wg.Wait()
}
