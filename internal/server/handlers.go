package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/eduardomedina230/zplstudio/internal/parser"
	"github.com/eduardomedina230/zplstudio/internal/render"
	"github.com/eduardomedina230/zplstudio/web"
)

type errorBody struct {
	Error   string `json:"error"`
	Details string `json:"details"`
}

type renderBody struct {
	ZPL    string  `json:"zpl"`
	Format string  `json:"format"`
	DPMM   int     `json:"dpmm"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type lintBody struct {
	ZPL string `json:"zpl"`
}

type job struct {
	zpl      string
	format   string
	dpmm     int
	width    float64
	height   float64
	index    int
	warnJSON bool
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": s.version,
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": s.version})
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	data, err := web.Files.ReadFile("index.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "preview page is missing")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; style-src 'self'; script-src 'self'; base-uri 'none'")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) handleAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		data, err := web.Files.ReadFile(name)
		if err != nil {
			writeError(w, http.StatusNotFound, "not found", "asset not found")
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

func (s *Server) handleRender(w http.ResponseWriter, r *http.Request) {
	if err := r.Context().Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "timeout", "request exceeded the time limit")
		return
	}
	body, ok := s.readBody(w, r)
	if !ok {
		return
	}
	job, ok := s.decodeRender(w, r, body)
	if !ok {
		return
	}
	if strings.TrimSpace(job.zpl) == "" {
		writeError(w, http.StatusBadRequest, "bad input", "zpl is empty")
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-r.Context().Done():
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "busy", "the server is rendering other labels; retry shortly")
		return
	}
	parsed := parser.Parse(job.zpl)
	if len(parsed.Labels) == 0 {
		writeError(w, http.StatusBadRequest, "bad input", "no label found; a label starts with ^XA and ends with ^XZ")
		return
	}
	if len(parsed.Labels) > s.cfg.MaxLabels {
		writeError(w, http.StatusBadRequest, "bad input", "too many labels")
		return
	}
	imgs, warns, err := render.Render(r.Context(), parsed.Labels, render.Options{
		DPMM:           job.dpmm,
		WidthInch:      job.width,
		HeightInch:     job.height,
		MaxTotalPixels: s.cfg.MaxPixels,
	})
	warns = append(parsed.Warnings, warns...)
	if err != nil {
		s.writeRenderError(w, err)
		return
	}
	w.Header().Set("X-ZPLStudio-Warnings", strconv.Itoa(len(warns)))
	w.Header().Set("Cache-Control", "no-store")
	if job.warnJSON {
		writeJSON(w, http.StatusOK, map[string]any{
			"warnings": warns,
			"labels":   len(parsed.Labels),
		})
		return
	}
	if job.format == "pdf" {
		pdf, err := render.EncodePDF(asImages(imgs), job.dpmm)
		if err != nil {
			s.writeRenderError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="label.pdf"`)
		_, _ = w.Write(pdf)
		return
	}
	if job.index >= len(imgs) {
		writeError(w, http.StatusBadRequest, "bad input", "label index is out of range")
		return
	}
	png, err := render.EncodePNG(imgs[job.index])
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "could not encode png")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", `inline; filename="label.png"`)
	_, _ = w.Write(png)
}

func (s *Server) handleLint(w http.ResponseWriter, r *http.Request) {
	body, ok := s.readBody(w, r)
	if !ok {
		return
	}
	zpl, ok := s.decodeLint(w, r, body)
	if !ok {
		return
	}
	parsed := parser.Parse(zpl)
	if len(parsed.Labels) > s.cfg.MaxLabels {
		writeError(w, http.StatusBadRequest, "bad input", "too many labels")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"labels":   len(parsed.Labels),
		"commands": parsed.Commands,
		"warnings": parsed.Warnings,
	})
}

func (s *Server) readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
	data, err := io.ReadAll(r.Body)
	if st := statsFrom(r); st != nil {
		sum := sha256.Sum256(data)
		st.Bytes = len(data)
		st.SHA256 = hex.EncodeToString(sum[:])
	}
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, "too large", "request body exceeds the configured limit")
			return nil, false
		}
		writeError(w, http.StatusBadRequest, "bad input", "could not read the request body")
		return nil, false
	}
	return data, true
}

func (s *Server) decodeRender(w http.ResponseWriter, r *http.Request, body []byte) (job, bool) {
	var out job
	out.format = "png"
	out.dpmm = 8
	kind, err := bodyKind(r)
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported type", err.Error())
		return job{}, false
	}
	if kind == kindJSON {
		var payload renderBody
		if err := json.Unmarshal(body, &payload); err != nil {
			writeError(w, http.StatusBadRequest, "bad input", "request JSON is invalid")
			return job{}, false
		}
		out.zpl = payload.ZPL
		if payload.Format != "" {
			out.format = payload.Format
		}
		if payload.DPMM != 0 {
			out.dpmm = payload.DPMM
		}
		out.width = payload.Width
		out.height = payload.Height
	} else {
		out.zpl = string(body)
	}
	q := r.URL.Query()
	if q.Has("format") {
		out.format = q.Get("format")
	}
	format, err := normalizeFormat(out.format)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad input", err.Error())
		return job{}, false
	}
	out.format = format
	if q.Has("dpmm") {
		n, err := strconv.Atoi(q.Get("dpmm"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad input", "dpmm must be 6, 8, 12 or 24")
			return job{}, false
		}
		out.dpmm = n
	}
	if _, ok := render.DPI(out.dpmm); !ok {
		writeError(w, http.StatusBadRequest, "bad input", "dpmm must be 6, 8, 12 or 24")
		return job{}, false
	}
	if q.Has("width") && q.Get("width") != "" {
		n, err := strconv.ParseFloat(q.Get("width"), 64)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "bad input", "width must be a positive number of inches")
			return job{}, false
		}
		out.width = n
	}
	if q.Has("height") && q.Get("height") != "" {
		n, err := strconv.ParseFloat(q.Get("height"), 64)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "bad input", "height must be a positive number of inches")
			return job{}, false
		}
		out.height = n
	}
	if out.width < 0 || out.height < 0 {
		writeError(w, http.StatusBadRequest, "bad input", "width and height must be positive")
		return job{}, false
	}
	if q.Has("index") {
		n, err := strconv.Atoi(q.Get("index"))
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "bad input", "index must be a non-negative integer")
			return job{}, false
		}
		out.index = n
	}
	out.warnJSON = strings.EqualFold(q.Get("warnings"), "json")
	return out, true
}

func (s *Server) decodeLint(w http.ResponseWriter, r *http.Request, body []byte) (string, bool) {
	kind, err := bodyKind(r)
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported type", err.Error())
		return "", false
	}
	if kind != kindJSON {
		return string(body), true
	}
	var payload lintBody
	if len(strings.TrimSpace(string(body))) == 0 {
		return "", true
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "bad input", "request JSON is invalid")
		return "", false
	}
	return payload.ZPL, true
}

type contentKind int

const (
	kindRaw contentKind = iota
	kindJSON
)

func bodyKind(r *http.Request) (contentKind, error) {
	ct := r.Header.Get("Content-Type")
	if strings.TrimSpace(ct) == "" {
		return kindRaw, nil
	}
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return 0, errors.New("content type is not recognized")
	}
	switch mt {
	case "application/json":
		return kindJSON, nil
	case "text/plain", "text/x-zpl", "application/octet-stream", "application/x-www-form-urlencoded":
		return kindRaw, nil
	default:
		if strings.HasPrefix(mt, "text/") {
			return kindRaw, nil
		}
		return 0, errors.New("content type is not supported; use text/plain or application/json")
	}
}

func normalizeFormat(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "png":
		return "png", nil
	case "pdf":
		return "pdf", nil
	default:
		return "", errors.New("format must be png or pdf")
	}
}

func (s *Server) writeRenderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, render.ErrDPMM):
		writeError(w, http.StatusBadRequest, "bad input", "dpmm must be 6, 8, 12 or 24")
	case errors.Is(err, render.ErrSize):
		writeError(w, http.StatusBadRequest, "bad input", err.Error())
	case errors.Is(err, render.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusServiceUnavailable, "timeout", "request exceeded the time limit")
	default:
		writeError(w, http.StatusInternalServerError, "internal", "could not render the label")
	}
}
