package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderAndLint(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "label.zpl")
	out := filepath.Join(dir, "label.png")
	pdfOut := filepath.Join(dir, "label.pdf")
	zpl := "^XA^PW60^LL30^FO0,0^A0N,20,20^FDHi^FS^XZ\n"
	if err := os.WriteFile(in, []byte(zpl), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"render", "-in", in, "-out", out, "-dpmm", "8"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code %d stderr %s", code, stderr.String())
	}
	png, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if png[0] != 0x89 {
		t.Fatal("expected png")
	}
	stdout.Reset()
	stderr.Reset()
	if code := execute([]string{"render", "-in", in, "-out", pdfOut}, &stdout, &stderr); code != 0 {
		t.Fatalf("pdf code %d %s", code, stderr.String())
	}
	got, err := os.ReadFile(pdfOut)
	if err != nil || !bytes.HasPrefix(got, []byte("%PDF")) {
		t.Fatalf("pdf: %v %q", err, got)
	}
	stdout.Reset()
	if code := execute([]string{"lint", "-in", in}, &stdout, &stderr); code != 0 {
		t.Fatal(stderr.String())
	}
	if !strings.Contains(stdout.String(), "^FD") || !strings.Contains(stdout.String(), "labels: 1") {
		t.Fatal(stdout.String())
	}
}

func TestUsageAndMissingFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "zplstudio render") {
		t.Fatalf("help %d %s", code, stdout.String())
	}
	stdout.Reset()
	if code := execute([]string{"version"}, &stdout, &stderr); code != 0 || strings.TrimSpace(stdout.String()) == "" {
		t.Fatal(stdout.String())
	}
	if code := execute([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Fatal(code)
	}
	if code := execute([]string{"render", "-in", "missing.zpl", "-out", "x.png"}, &stdout, &stderr); code != 1 {
		t.Fatal(code)
	}
	if code := execute([]string{"lint"}, &stdout, &stderr); code != 2 {
		t.Fatal(code)
	}
}
