package render

import (
	"bytes"
	"fmt"
	"image"
	"time"

	"github.com/go-pdf/fpdf"
)

// EncodePDF builds one page per image. Page size matches the label at the
// requested density. The creation date is fixed so repeated calls stay stable
// aside from library metadata that does not affect the page image.
func EncodePDF(images []image.Image, dpmm int) ([]byte, error) {
	if len(images) == 0 {
		return nil, fmt.Errorf("%w: pdf has no pages", ErrSize)
	}
	dpi, ok := DPI(dpmm)
	if !ok {
		if dpmm == 0 {
			dpi = 203
		} else {
			return nil, fmt.Errorf("%w: %d", ErrDPMM, dpmm)
		}
	}
	firstW, firstH := pagePoints(images[0], dpi)
	pdf := fpdf.NewCustom(&fpdf.InitType{
		OrientationStr: "P",
		UnitStr:        "pt",
		Size:           fpdf.SizeType{Wd: firstW, Ht: firstH},
	})
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetMargins(0, 0, 0)
	pdf.SetCreationDate(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	for i, img := range images {
		pw, ph := pagePoints(img, dpi)
		pdf.AddPageFormat("P", fpdf.SizeType{Wd: pw, Ht: ph})
		pngBytes, err := EncodePNG(img)
		if err != nil {
			return nil, err
		}
		name := fmt.Sprintf("label-%d", i)
		opt := fpdf.ImageOptions{ImageType: "png", ReadDpi: false}
		info := pdf.RegisterImageOptionsReader(name, opt, bytes.NewReader(pngBytes))
		if pdf.Err() {
			return nil, pdf.Error()
		}
		if info == nil {
			return nil, fmt.Errorf("pdf image %s was not registered", name)
		}
		pdf.ImageOptions(name, 0, 0, pw, ph, false, opt, 0, "")
		if pdf.Err() {
			return nil, pdf.Error()
		}
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func pagePoints(img image.Image, dpi int) (float64, float64) {
	b := img.Bounds()
	if dpi < 1 {
		dpi = 203
	}
	return float64(b.Dx()) / float64(dpi) * 72, float64(b.Dy()) / float64(dpi) * 72
}
