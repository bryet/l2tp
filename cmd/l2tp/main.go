// Command l2tp starts the standalone L2TP/IPsec server.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
)

var version = "dev"

const usage = `Usage:
  l2tp -config FILE   run the L2TP/IPsec server
  l2tp version        print build information
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "version", "-version", "--version":
		fmt.Fprintf(stdout, "l2tp %s (%s)\n", version, runtime.Version())
		return 0
	default:
		if !strings.HasPrefix(args[0], "-") {
			fmt.Fprintf(stderr, "l2tp: unknown command %q\n%s", args[0], usage)
			return 2
		}
	}
	if err := runServe(args, stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stderr, "l2tp:", err)
		return 1
	}
	return 0
}
