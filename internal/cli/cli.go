// Package cli implements the zplstudio commands.
package cli

import (
	"context"
	"flag"
	"fmt"
	"image"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/eduardomedina230/zplstudio/internal/model"
	"github.com/eduardomedina230/zplstudio/internal/parser"
	"github.com/eduardomedina230/zplstudio/internal/render"
	"github.com/eduardomedina230/zplstudio/internal/server"
	"github.com/eduardomedina230/zplstudio/internal/version"
)

// Run executes a CLI invocation and returns a process exit code.
func Run(args []string) int {
	return execute(args, os.Stdout, os.Stderr)
}

func execute(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "serve" {
		rest := args
		if len(args) > 0 {
			rest = args[1:]
		}
		return serve(rest, stdout, stderr)
	}
	switch args[0] {
	case "render":
		return renderCmd(args[1:], stdout, stderr)
	case "lint":
		return lintCmd(args[1:], stdout, stderr)
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, version.Version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

const usage = `zplstudio — self-hosted ZPL to PNG/PDF

Usage:
  zplstudio serve
  zplstudio render -in label.zpl -out label.png [-format png|pdf] [-dpmm 8] [-width 4] [-height 6]
  zplstudio lint -in label.zpl
  zplstudio version

serve is the default when no command is given. Its configuration comes from
the environment:

  ZPLSTUDIO_PORT             listen port (default 8080)
  ZPLSTUDIO_MAX_BODY_BYTES   request limit, bytes or a 5MB-style suffix (default 5242880)
  ZPLSTUDIO_TIMEOUT          request timeout (default 10s)
  ZPLSTUDIO_MAX_LABELS       maximum labels per request, counting ^PQ serial copies (default 50)
  ZPLSTUDIO_CORS_ORIGINS     comma-separated allowed origins; empty disables CORS
  ZPLSTUDIO_LOG_LEVEL        debug, info, warn, or error (default info)

Orchestrators should probe GET /healthz. The process stops on SIGINT and SIGTERM.
`

func serve(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := server.ConfigFromEnv()
	if err != nil {
		fmt.Fprintf(stderr, "zplstudio: %s\n", err)
		return 1
	}
	logger := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	fmt.Fprintf(stderr, "zplstudio %s listening on :%d\n", version.Version, cfg.Port)
	if err := server.New(cfg, logger).Run(ctx); err != nil {
		fmt.Fprintf(stderr, "zplstudio: %s\n", err)
		return 1
	}
	return 0
}

func renderCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "", "input ZPL file")
	out := fs.String("out", "", "output PNG or PDF file")
	format := fs.String("format", "", "png or pdf; defaults from -out")
	dpmm := fs.Int("dpmm", 8, "print density: 6, 8, 12, or 24")
	width := fs.Float64("width", 0, "label width in inches; 0 uses ^PW or 4")
	height := fs.Float64("height", 0, "label height in inches; 0 uses ^LL or 6")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" || *out == "" {
		fmt.Fprintln(stderr, "render requires -in and -out")
		return 2
	}
	chosen := *format
	if chosen == "" {
		chosen = formatFromName(*out)
	}
	if chosen != "png" && chosen != "pdf" {
		fmt.Fprintln(stderr, "format must be png or pdf")
		return 2
	}
	if _, ok := render.DPI(*dpmm); !ok {
		fmt.Fprintln(stderr, "dpmm must be 6, 8, 12, or 24")
		return 2
	}
	data, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintf(stderr, "zplstudio: %s\n", err)
		return 1
	}
	parsed := parser.Parse(string(data))
	printWarnings(stderr, parsed.Warnings)
	if len(parsed.Labels) == 0 {
		fmt.Fprintln(stderr, "no label found")
		return 1
	}
	imgs, warns, err := render.Render(context.Background(), parsed.Labels, render.Options{
		DPMM: *dpmm, WidthInch: *width, HeightInch: *height,
	})
	printWarnings(stderr, warns)
	if err != nil {
		fmt.Fprintf(stderr, "zplstudio: %s\n", err)
		return 1
	}
	var encoded []byte
	if chosen == "pdf" {
		encoded, err = render.EncodePDF(imagesOf(imgs), *dpmm)
	} else {
		encoded, err = render.EncodePNG(imgs[0])
	}
	if err != nil {
		fmt.Fprintf(stderr, "zplstudio: %s\n", err)
		return 1
	}
	if err := os.WriteFile(*out, encoded, 0o644); err != nil {
		fmt.Fprintf(stderr, "zplstudio: %s\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s (%d bytes, %d labels)\n", *out, len(encoded), len(imgs))
	return 0
}

func lintCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "", "input ZPL file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" {
		fmt.Fprintln(stderr, "lint requires -in")
		return 2
	}
	data, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintf(stderr, "zplstudio: %s\n", err)
		return 1
	}
	parsed := parser.Parse(string(data))
	fmt.Fprintf(stdout, "labels: %d\ncommands:\n", len(parsed.Labels))
	for _, cmd := range parsed.Commands {
		fmt.Fprintf(stdout, "  %s at %d\n", cmd.Name, cmd.Position)
	}
	if len(parsed.Warnings) == 0 {
		fmt.Fprintln(stdout, "warnings:\n  none")
		return 0
	}
	fmt.Fprintln(stdout, "warnings:")
	for _, w := range parsed.Warnings {
		fmt.Fprintf(stdout, "  %s at %d: %s\n", w.Command, w.Position, w.Message)
	}
	return 0
}

func formatFromName(name string) string {
	if len(name) >= 4 && (name[len(name)-4:] == ".pdf" || name[len(name)-4:] == ".PDF") {
		return "pdf"
	}
	return "png"
}

func printWarnings(stderr io.Writer, warnings []model.Warning) {
	for _, w := range warnings {
		fmt.Fprintf(stderr, "warning: %s at %d: %s\n", w.Command, w.Position, w.Message)
	}
}

func imagesOf(imgs []*image.Paletted) []image.Image {
	out := make([]image.Image, len(imgs))
	for i := range imgs {
		out[i] = imgs[i]
	}
	return out
}
