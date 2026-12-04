package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T, cfg Config) (*Server, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	if cfg.Timeout == 0 {
		cfg.Timeout = time.Second
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = 1 << 20
	}
	if cfg.MaxLabels == 0 {
		cfg.MaxLabels = 5
	}
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	return New(cfg, log), &buf
}

func TestHealthAndVersion(t *testing.T) {
	srv, _ := testServer(t, Config{})
	rr := do(srv, http.MethodGet, "/healthz", "", "")
	if rr.Code != http.StatusOK {
		t.Fatal(rr.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["version"] == "" {
		t.Fatalf("health: %+v", body)
	}
	rr = do(srv, http.MethodGet, "/version", "", "")
	if !strings.Contains(rr.Body.String(), body["version"]) {
		t.Fatal(rr.Body.String())
	}
	if rr.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing request id")
	}
}

func TestRenderPNGAndPDF(t *testing.T) {
	srv, logs := testServer(t, Config{})
	zpl := "^XA^PW80^LL40^FO2,2^A0N,20,20^FDSecret Address^FS^XZ"
	rr := do(srv, http.MethodPost, "/v1/render?format=png&dpmm=8", "text/plain", zpl)
	if rr.Code != http.StatusOK {
		t.Fatal(rr.Body.String())
	}
	if rr.Header().Get("Content-Type") != "image/png" {
		t.Fatal(rr.Header().Get("Content-Type"))
	}
	if _, err := png.Decode(bytes.NewReader(rr.Body.Bytes())); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "Secret Address") {
		t.Fatal("request log included the ZPL body")
	}
	if !strings.Contains(logs.String(), "body_sha256") {
		t.Fatal(logs.String())
	}
	rr = do(srv, http.MethodPost, "/v1/render?format=pdf", "application/x-www-form-urlencoded", "^XA^PW40^LL20^XZ^XA^PW40^LL20^XZ")
	if rr.Code != http.StatusOK || !bytes.HasPrefix(rr.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("pdf status %d body %q", rr.Code, rr.Body.Bytes()[:min(20, rr.Body.Len())])
	}
}

func TestRenderJSONAndWarnings(t *testing.T) {
	srv, _ := testServer(t, Config{})
	payload := `{"zpl":"^XA^QQ^FO0,0^FDHi^FS^XZ","format":"png","dpmm":8}`
	rr := do(srv, http.MethodPost, "/v1/render?warnings=json&format=pdf", "application/json", payload)
	if rr.Code != http.StatusOK {
		t.Fatal(rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatal(ct)
	}
	var body struct {
		Labels   int `json:"labels"`
		Warnings []struct {
			Message string `json:"message"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Labels != 1 || len(body.Warnings) == 0 {
		t.Fatalf("body: %+v", body)
	}
	if rr.Header().Get("X-ZPLStudio-Warnings") == "0" {
		t.Fatal("warnings header")
	}
}

func TestLint(t *testing.T) {
	srv, _ := testServer(t, Config{})
	rr := do(srv, http.MethodPost, "/v1/lint", "text/plain", "^XA^FO1,2^FDHi^FS^XZ")
	if rr.Code != http.StatusOK {
		t.Fatal(rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "^FD") || !strings.Contains(rr.Body.String(), `"labels":1`) {
		t.Fatal(rr.Body.String())
	}
	empty := do(srv, http.MethodPost, "/v1/lint", "text/plain", "")
	if empty.Code != http.StatusOK {
		t.Fatal(empty.Body.String())
	}
}

func TestRenderErrors(t *testing.T) {
	srv, _ := testServer(t, Config{MaxBodyBytes: 32, MaxLabels: 1})
	cases := []struct {
		name   string
		path   string
		ctype  string
		body   string
		status int
		code   string
	}{
		{"empty", "/v1/render", "text/plain", "   ", http.StatusBadRequest, "bad input"},
		{"dpmm", "/v1/render?dpmm=7", "text/plain", "^XA^XZ", http.StatusBadRequest, "bad input"},
		{"type", "/v1/render", "image/png", "^XA^XZ", http.StatusUnsupportedMediaType, "unsupported type"},
		{"json", "/v1/render", "application/json", "{", http.StatusBadRequest, "bad input"},
		{"index", "/v1/render?index=3", "text/plain", "^XA^XZ", http.StatusBadRequest, "bad input"},
		{"labels", "/v1/render", "text/plain", "^XA^XZ^XA^XZ", http.StatusBadRequest, "bad input"},
		{"format", "/v1/render?format=gif", "text/plain", "^XA^XZ", http.StatusBadRequest, "bad input"},
		{"large", "/v1/render", "text/plain", strings.Repeat("A", 64), http.StatusRequestEntityTooLarge, "too large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := do(srv, http.MethodPost, tc.path, tc.ctype, tc.body)
			if rr.Code != tc.status {
				t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
			}
			var body errorBody
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error != tc.code || body.Details == "" {
				t.Fatalf("error body: %+v", body)
			}
		})
	}
}

func TestIndexPage(t *testing.T) {
	srv, _ := testServer(t, Config{})
	rr := do(srv, http.MethodGet, "/", "", "")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("status %d type %s", rr.Code, rr.Header().Get("Content-Type"))
	}
	example, err := os.ReadFile("../../examples/shipping-4x6.zpl")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(rr.Body.Bytes(), example) {
		t.Fatal("preview page is missing the shipping example")
	}
	js := do(srv, http.MethodGet, "/app.js", "", "")
	if js.Code != http.StatusOK || !strings.Contains(js.Body.String(), "400") {
		t.Fatal("app.js missing debounce")
	}
	css := do(srv, http.MethodGet, "/style.css", "", "")
	if css.Code != http.StatusOK || !strings.Contains(css.Body.String(), "textarea") {
		t.Fatal("css missing")
	}
}

func TestCORSAndPanic(t *testing.T) {
	srv, _ := testServer(t, Config{CORSOrigins: []string{"https://labels.example"}})
	req := httptest.NewRequest(http.MethodOptions, "/v1/render", nil)
	req.Header.Set("Origin", "https://labels.example")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatal(rr.Code)
	}
	if rr.Header().Get("Access-Control-Allow-Origin") != "https://labels.example" {
		t.Fatal(rr.Header().Get("Access-Control-Allow-Origin"))
	}
	blocked := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	blocked.Header.Set("Origin", "https://evil.example")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, blocked)
	if rr.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("cors should stay disabled for unknown origins")
	}

	var logs bytes.Buffer
	h := recoveryMiddleware(slog.New(slog.NewJSONHandler(&logs, nil)), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	if rr.Code != http.StatusInternalServerError || !strings.Contains(rr.Body.String(), "internal") {
		t.Fatalf("panic response: %d %s", rr.Code, rr.Body.String())
	}
	if strings.Contains(logs.String(), "boom") == false {
		t.Fatal("panic was not logged")
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("ZPLSTUDIO_PORT", "9090")
	t.Setenv("ZPLSTUDIO_MAX_BODY_BYTES", "2MB")
	t.Setenv("ZPLSTUDIO_TIMEOUT", "3s")
	t.Setenv("ZPLSTUDIO_MAX_LABELS", "4")
	t.Setenv("ZPLSTUDIO_CORS_ORIGINS", "https://a.example, https://b.example")
	t.Setenv("ZPLSTUDIO_LOG_LEVEL", "warn")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9090 || cfg.MaxBodyBytes != 2<<20 || cfg.Timeout != 3*time.Second || cfg.MaxLabels != 4 {
		t.Fatalf("cfg: %+v", cfg)
	}
	if len(cfg.CORSOrigins) != 2 || cfg.LogLevel != slog.LevelWarn {
		t.Fatalf("cfg extras: %+v", cfg)
	}
	t.Setenv("ZPLSTUDIO_PORT", "nope")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("expected invalid port")
	}
}

func TestCanceledRender(t *testing.T) {
	srv, _ := testServer(t, Config{Timeout: time.Second})
	req := httptest.NewRequest(http.MethodPost, "/v1/render", strings.NewReader("^XA^FO0,0^A0N,20,20^FDHi^FS^XZ"))
	req.Header.Set("Content-Type", "text/plain")
	ctx, cancel := context.WithCancel(req.Context())
	cancel()
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req.WithContext(ctx))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d %s", rr.Code, rr.Body.String())
	}
}

func do(srv *Server, method, path, contentType, body string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" || method == http.MethodPost {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	return rr
}

func TestRenderRejectsBatchOverPixelBudget(t *testing.T) {
	srv, _ := testServer(t, Config{MaxPixels: 1000})
	rr := do(srv, http.MethodPost, "/v1/render", "text/plain", "^XA^PW40^LL20^XZ^XA^PW40^LL20^XZ")
	if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "add up") {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	rr = do(srv, http.MethodPost, "/v1/render", "text/plain", "^XA^PW40^LL20^XZ")
	if rr.Code != http.StatusOK {
		t.Fatalf("one label under the budget: status %d body %s", rr.Code, rr.Body.String())
	}
}

func TestRenderWaitsForASlotThenGivesUp(t *testing.T) {
	srv, _ := testServer(t, Config{MaxConcurrency: 1, Timeout: 50 * time.Millisecond})
	srv.slots <- struct{}{} // another render holds the only slot
	rr := do(srv, http.MethodPost, "/v1/render", "text/plain", "^XA^PW40^LL20^XZ")
	if rr.Code != http.StatusServiceUnavailable || rr.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d headers %v body %s", rr.Code, rr.Header(), rr.Body.String())
	}
	<-srv.slots
	rr = do(srv, http.MethodPost, "/v1/render", "text/plain", "^XA^PW40^LL20^XZ")
	if rr.Code != http.StatusOK {
		t.Fatalf("after the slot frees: status %d body %s", rr.Code, rr.Body.String())
	}
}
