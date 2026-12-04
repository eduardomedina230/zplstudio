package server

import (
	"encoding/json"
	"image"
	"net/http"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, details string) {
	writeJSON(w, status, errorBody{Error: code, Details: details})
}

func asImages(imgs []*image.Paletted) []image.Image {
	out := make([]image.Image, len(imgs))
	for i := range imgs {
		out[i] = imgs[i]
	}
	return out
}
