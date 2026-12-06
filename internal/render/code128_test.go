package render

import (
	"slices"
	"testing"

	"github.com/boombuler/barcode/code128"
)

func TestCode128ModeNStaysInSubsetB(t *testing.T) {
	// Decoded from a Zebra-compatible render of a Paquetexpress label:
	// ^BC mode N keeps "25557" in subset B instead of switching to C.
	values, human, err := encodeCode128("MTY01WE0A25557", 'N')
	if err != nil {
		t.Fatal(err)
	}
	want := []int{104, 45, 52, 57, 16, 17, 55, 37, 16, 33, 18, 21, 21, 21, 23}
	if !slices.Equal(values, want) || human != "MTY01WE0A25557" {
		t.Fatalf("values %v human %q, want %v", values, human, want)
	}
	if got := code128Checksum(values); got != 64 {
		t.Fatalf("check symbol %d, want 64", got)
	}
}

func TestCode128InvocationCodes(t *testing.T) {
	cases := []struct {
		data  string
		want  []int
		human string
	}{
		{"12345678", []int{104, 17, 18, 19, 20, 21, 22, 23, 24}, "12345678"}, // N does not optimize
		{">;382436", []int{105, 38, 24, 36}, "382436"},
		{">:AB>512", []int{104, 33, 34, 99, 12}, "AB12"},
		{">;12>6AB", []int{105, 12, 100, 33, 34}, "12AB"},
		{">;123", []int{105, 12, 100, 19}, "123"}, // a lone digit leaves subset C
		{"A>0B", []int{104, 33, 30, 34}, "A>B"},
		{">;>812345678", []int{105, 102, 12, 34, 56, 78}, "12345678"},
	}
	for _, c := range cases {
		values, human, err := encodeCode128(c.data, 'N')
		if err != nil {
			t.Fatalf("%q: %v", c.data, err)
		}
		if !slices.Equal(values, c.want) || human != c.human {
			t.Errorf("%q: values %v human %q, want %v %q", c.data, values, human, c.want, c.human)
		}
	}
}

func TestCode128AutomaticModes(t *testing.T) {
	cases := []struct {
		data string
		mode byte
		want []int
	}{
		{"12345678", 'A', []int{105, 12, 34, 56, 78}},
		{"AB123456", 'A', []int{104, 33, 34, 99, 12, 34, 56}},
		{"AB12C", 'A', []int{104, 33, 34, 17, 18, 35}},
		{"12345", 'A', []int{105, 12, 34, 100, 21}},
		{"(01)12345678901231", 'D', []int{105, 102, 1, 12, 34, 56, 78, 90, 12, 31}},
	}
	for _, c := range cases {
		values, _, err := encodeCode128(c.data, c.mode)
		if err != nil {
			t.Fatalf("%q: %v", c.data, err)
		}
		if !slices.Equal(values, c.want) {
			t.Errorf("%q mode %c: values %v, want %v", c.data, c.mode, values, c.want)
		}
	}
}

func TestCode128BarsMatchReferenceEncoder(t *testing.T) {
	// Where both encoders pick the same subsets, the bars must be identical,
	// which checks the width table, the check symbol, and the stop pattern.
	for _, data := range []string{"12345678", "HELLO world", "Zebra-128"} {
		values, _, err := encodeCode128(data, 'A')
		if err != nil {
			t.Fatal(err)
		}
		ours := code128Image(values)
		ref, err := code128.Encode(data)
		if err != nil {
			t.Fatal(err)
		}
		if ours.Bounds().Dx() != ref.Bounds().Dx() {
			t.Fatalf("%q: %d modules, reference %d", data, ours.Bounds().Dx(), ref.Bounds().Dx())
		}
		for x := range ours.Bounds().Dx() {
			if (ours.ColorIndexAt(x, 0) == 1) != dark(ref.At(x, 0)) {
				t.Fatalf("%q: module %d differs", data, x)
			}
		}
	}
}

func TestCode128RejectsNonASCII(t *testing.T) {
	if _, _, err := encodeCode128("ÑU", 'N'); err == nil {
		t.Fatal("Ñ is not in Code 128 and should fail")
	}
}
