// Command release builds a portable, verified Windows distribution without publishing it.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
)

func run(ctx context.Context, args []string, w io.Writer) int {
	f := flag.NewFlagSet("release", flag.ContinueOnError)
	f.SetOutput(w)
	out := f.String("out", "", "parent for a new unique output folder (default: system temp)")
	allow := f.Bool("allow-dirty", false, "explicitly package from a modified checkout and mark the manifest dirty")
	verify := f.String("verify", "", "verify an existing ZIP, SHA256 sidecar, entries and PE subsystems; no writes")
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if f.NArg() != 0 || *verify != "" && (*out != "" || *allow) {
		fmt.Fprintln(w, "invalid argument combination; use -help")
		return 2
	}
	if *verify != "" {
		m, e := verifyRelease(*verify)
		if e != nil {
			fmt.Fprintln(w, e)
			return 1
		}
		fmt.Fprintf(w, "Verified %s for %s; %d payload files, commit %s (dirty=%v), SHA256, ZIP CRC and PE x64 subsystems OK.\n", m.GameVersion, m.Target, len(m.Files), m.Commit, m.Dirty)
		return 0
	}
	path, e := buildRelease(ctx, ".", *out, *allow)
	if e != nil {
		fmt.Fprintln(w, e)
		return 1
	}
	fmt.Fprintln(w, "Verified portable Windows release:", path)
	fmt.Fprintln(w, "Archive checksum:", path+".sha256")
	return 0
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(run(ctx, os.Args[1:], os.Stdout))
}
