package parser

import "testing"

func FuzzParse(f *testing.F) {
	f.Add("")
	f.Add("^XA^XZ")
	f.Add("^XA^FO50,50^A0N,30,30^FDHello^FS^XZ")
	f.Add("^XA^CI28^FH^FDJos_C3_A9^FS^XZ")
	f.Add("^XA^GFA,8,8,1,FF818181818181FF^FS^XZ")
	f.Add("^XA^CC##FO1,2#FDZ#FS#XZ")
	f.Add("^XA^BQN,2,4^FDQA,hello^FS^BCN,40,Y,N,N^FD123^FS^XZ")
	f.Fuzz(func(t *testing.T, input string) {
		res := Parse(input)
		_ = res.Labels
		_ = res.Warnings
		_ = res.Commands
	})
}
