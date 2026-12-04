package render

import (
	"context"
	"testing"

	"github.com/eduardomedina230/zplstudio/internal/parser"
)

// FuzzRender parses and draws arbitrary input on a small fixed canvas. It must
// not panic, and huge declared sizes must not exhaust memory.
func FuzzRender(f *testing.F) {
	f.Add("^XA^FO10,10^A0N,30,30^FDHello^FS^XZ")
	f.Add("^XA^FO0,0^GC32000,1^FS^GB32000,32000,9^FS^GD32000,32000,3,B,L^FS^XZ")
	f.Add("^XA^FT0,99^FR^GB50,50,50^FS^LRY^XZ")
	f.Add("^XA^BY10^FO0,0^BCN,32000^FD123456^FS^BQN,2,10^FDQA,hello^FS^XZ")
	f.Add("^XA^FO0,0^FB32000,9999,32000,J^A0R,100,32000^FDa b c d^FS^XZ")
	f.Add("^XA^GFA,8,8,1,FF818181818181FF^FS^XZ")
	f.Fuzz(func(t *testing.T, input string) {
		parsed := parser.Parse(input)
		_, _, _ = Render(context.Background(), parsed.Labels, Options{DPMM: 8, WidthInch: 1, HeightInch: 1})
	})
}
