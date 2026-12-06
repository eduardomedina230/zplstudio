// Package model holds the label description produced by the parser and
// consumed by the renderer.
package model

// Kind identifies a printable field.
type Kind int

const (
	KindText Kind = iota + 1
	KindBox
	KindCircle
	KindDiagonal
	KindBarcode
	KindGraphic
)

// Orientation is a clockwise ZPL field rotation.
type Orientation int

const (
	// OrientN is 0 degrees, left to right.
	OrientN Orientation = iota
	// OrientR is 90 degrees clockwise, top to bottom.
	OrientR
	// OrientI is 180 degrees.
	OrientI
	// OrientB is 270 degrees clockwise, bottom to top.
	OrientB
)

// Justify is the alignment of a ^FB text block.
type Justify int

const (
	JustifyLeft Justify = iota
	JustifyCenter
	JustifyRight
	JustifyJustified
)

// Symbology is a barcode family the renderer can draw.
type Symbology int

const (
	SymCode128 Symbology = iota + 1
	SymCode39
	SymEAN13
	SymQR
)

// FieldBlock is the ^FB text box.
type FieldBlock struct {
	Width         int
	MaxLines      int
	LineSpacing   int
	Justify       Justify
	HangingIndent int
}

// Element is one field. X and Y are in dots and already include ^LH.
type Element struct {
	Kind     Kind
	X        int
	Y        int
	Typeset  bool
	Orient   Orientation
	Reverse  bool
	Command  string
	Position int

	Text       string
	FontID     string
	FontHeight int
	FontWidth  int
	Block      *FieldBlock

	Width     int
	Height    int
	Thickness int
	Black     bool
	Rounding  int
	RightLean bool

	Symbology      Symbology
	ModuleWidth    int
	Ratio          float64
	BarHeight      int
	Interpret      bool
	InterpretAbove bool
	CheckDigit     bool
	// Code128Mode is the ^BC mode: 'N' (or 0), 'U', 'A', or 'D'.
	Code128Mode     byte
	Magnification   int
	ErrorCorrection byte
	QRModel         int

	RowBytes int
	Graphic  []byte

	// Serial makes Text change from one ^PQ copy to the next (^SN, ^SF).
	Serial *Serial
}

// Serial says how a field's data advances on each printed copy.
type Serial struct {
	// Numbered is ^SN: the trailing digits of the data count by Step.
	Numbered     bool
	Step         int
	LeadingZeros bool
	// Mask and Increment are ^SF: Increment is added to the data positions
	// the mask covers, right-aligned, each position in the base its mask
	// character names.
	Mask      string
	Increment string
}

// Label is one ^XA … ^XZ format.
type Label struct {
	PrintWidth  int
	LabelLength int
	HomeX       int
	HomeY       int
	Elements    []Element
}

// Warning is a problem that did not stop parsing or drawing.
type Warning struct {
	Command  string `json:"command"`
	Position int    `json:"position"`
	Message  string `json:"message"`
}
