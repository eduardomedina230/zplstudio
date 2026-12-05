package parser

import (
	"strings"
	"testing"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

type modelSerial = model.Serial

func TestSerialCopiesCountPerCopy(t *testing.T) {
	// The package label from a Paquetexpress shipment: two copies, a ^SN
	// counter, and ^SF on the QR and Code 128 data.
	res := Parse("^XA" +
		"^FO460,25^BQ,2,10^FDpqtMTY01WE0A25557002001^SFnnnnnnnnnnnnnnnnndddddd,1^FS" +
		"^FM240,1030^BY1^BCN,95,N,N^FDMTY01WE0A25557002001^SFnnnnnnnnnnnnnnnnnddd,1^FS" +
		"^FO240,400^A0R,150,60^SN001,1,Y^FS" +
		"^FO240,500^A0R,150,60^FD002^FS" +
		"^PQ002,0,0,Y^XZ")
	if len(res.Labels) != 2 {
		t.Fatalf("got %d labels, want 2 copies; warnings %+v", len(res.Labels), res.Warnings)
	}
	want := [][]string{
		{"pqtMTY01WE0A25557002001", "MTY01WE0A25557002001", "001", "002"},
		{"pqtMTY01WE0A25557002002", "MTY01WE0A25557002002", "002", "002"},
	}
	for i, label := range res.Labels {
		for j, el := range label.Elements {
			if el.Text != want[i][j] {
				t.Errorf("copy %d field %d = %q, want %q", i+1, j, el.Text, want[i][j])
			}
		}
	}
	if hasWarning(res, "unsupported") {
		t.Fatalf("^SN, ^SF and ^PQ should be supported: %+v", res.Warnings)
	}
}

func TestIdenticalCopiesDrawOnce(t *testing.T) {
	res := Parse("^XA^FO10,10^FDHELLO^FS^PQ5^XZ")
	if len(res.Labels) != 1 {
		t.Fatalf("got %d labels, want one page for identical copies", len(res.Labels))
	}
}

func TestSerialCopiesAreCapped(t *testing.T) {
	res := Parse("^XA^FO10,10^SN1,1^FS^PQ500^XZ")
	if len(res.Labels) != maxSerialCopies || !hasWarning(res, "serialized copies") {
		t.Fatalf("got %d labels, want %d and a warning", len(res.Labels), maxSerialCopies)
	}
	if got := res.Labels[maxSerialCopies-1].Elements[0].Text; got != "50" {
		t.Fatalf("last copy = %q, want 50", got)
	}
}

func TestSerialArithmetic(t *testing.T) {
	cases := []struct {
		data, mask, inc string
		steps           int
		want            string
	}{
		{"A09", "DD", "1", 1, "A10"},
		{"99", "DD", "1", 1, "00"},       // the field wraps
		{"0F", "HH", "1", 1, "10"},       // hex
		{"0f", "hh", "1", 1, "10"},       // lowercase hex
		{"AZ", "AA", "1", 1, "BA"},       // letters
		{"09", "NN", "1", 1, "0A"},       // digits then letters
		{"X5", "%D", "1", 1, "X6"},       // skipped position
		{"100", "DDD", "10", 3, "130"},   // a larger increment
		{"ID-07", "DD", "5", 2, "ID-17"}, // mask covers the end only
	}
	for _, c := range cases {
		s := &modelSerial{Mask: c.mask, Increment: c.inc}
		if got := advanceSerial(c.data, s, c.steps); got != c.want {
			t.Errorf("%q mask %q +%q ×%d = %q, want %q", c.data, c.mask, c.inc, c.steps, got, c.want)
		}
	}
	numbered := []struct {
		data  string
		step  int
		zeros bool
		want  string
	}{
		{"001", 1, true, "002"},
		{"001", 1, false, "2"},
		{"BOX099", 1, true, "BOX100"},
		{"010", -1, true, "009"},
	}
	for _, c := range numbered {
		s := &modelSerial{Numbered: true, Step: c.step, LeadingZeros: c.zeros}
		if got := advanceSerial(c.data, s, 1); got != c.want {
			t.Errorf("^SN %q step %d = %q, want %q", c.data, c.step, got, c.want)
		}
	}
}

func TestSerialCopiesHaveAGlobalBudget(t *testing.T) {
	var b strings.Builder
	for range 100 {
		b.WriteString("^XA^FO1,1^SN1^FS^PQ50^XZ")
	}
	res := Parse(b.String())
	if len(res.Labels) != 100+maxExtraCopies || !hasWarning(res, "serialized copies; the rest") {
		t.Fatalf("got %d labels, want %d and a warning", len(res.Labels), 100+maxExtraCopies)
	}
}
