package cli

import "flag"

func init() {
	flag.Bool("update", false, "rewrite golden PNG files")
}
