// Command render copies a template tree, applying go-goth tag markers.
//
//	go run ./scripts/render -tags a,b -set KEY=VAL,K2=V2 [-n] <srcDir> <dstDir>
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

type setFlag map[string]string

func (s setFlag) String() string { return "" }
func (s setFlag) Set(v string) error {
	for _, kv := range strings.Split(v, ",") {
		k, val, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			return fmt.Errorf("bad KEY=VAL: %q", kv)
		}
		s[k] = val
	}
	return nil
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	tagList := fs.String("tags", "", "comma-separated tags")
	dry := fs.Bool("n", false, "dry run: print output paths only")
	set := setFlag{}
	fs.Var(set, "set", "KEY=VAL[,KEY=VAL] placeholder (repeatable)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: render [-tags a,b] [-set K=V,...] [-n] <srcDir> <dstDir>")
		return 2
	}
	tags := map[string]bool{}
	for _, t := range strings.Split(*tagList, ",") {
		if t != "" {
			tags[t] = true
		}
	}
	src, dst := fs.Arg(0), fs.Arg(1)
	n, err := Render(src, dst, tags, set, *dry, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		var c ConflictError
		if errors.As(err, &c) {
			return 2
		}
	}
	if !*dry {
		fmt.Printf("rendered %d files to %s\n", n, dst)
	}
	if err != nil {
		return 1
	}
	return 0
}
