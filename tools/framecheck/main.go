// Command framecheck runs the project's opt-in visual tests as isolated native processes.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func run(ctx context.Context, args []string, w io.Writer) int {
	fs := flag.NewFlagSet("framecheck", flag.ContinueOnError)
	fs.SetOutput(w)
	suite := fs.String("suite", "smoke", "smoke or full (full can take hours)")
	one := fs.String("case", "", "run one exact visual test name (see -list)")
	list := fs.Bool("list", false, "list selected tests without compiling or opening a window")
	repo := fs.String("repo", ".", "path inside the DungeonForge checkout")
	out := fs.String("out", "", "parent directory for a new unique report folder (default: system temp)")
	keep := fs.String("images", "failed", "retain captures: failed, all, or none")
	tags := fs.String("tags", "auto", "Go build tags (auto uses x11 with a Linux X display)")
	timeout := fs.Duration("timeout", 20*time.Minute, "timeout per scene")
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || (*keep != "failed" && *keep != "all" && *keep != "none") || *timeout <= 0 {
		fmt.Fprintln(w, "invalid arguments; use -help")
		return 2
	}
	root, e := findRoot(*repo)
	if e != nil {
		fmt.Fprintln(w, e)
		return 2
	}
	pkg := filepath.Join(root, "internal", "render")
	all, e := discover(pkg)
	if e != nil {
		fmt.Fprintln(w, e)
		return 2
	}
	cases, e := choose(all, *suite, *one)
	if e != nil {
		fmt.Fprintln(w, e)
		return 2
	}
	if *list {
		for _, c := range cases {
			fmt.Fprintln(w, c.Name)
		}
		fmt.Fprintf(w, "%d visual tests selected\n", len(cases))
		return 0
	}
	if *tags == "auto" {
		*tags = ""
		if runtime.GOOS == "linux" && os.Getenv("DISPLAY") != "" {
			*tags = "x11"
		}
	}
	if *out == "" {
		*out = os.TempDir()
	}
	parent, e := filepath.Abs(*out)
	if e == nil {
		e = os.MkdirAll(parent, 0755)
	}
	if e != nil {
		fmt.Fprintln(w, e)
		return 2
	}
	dir, e := os.MkdirTemp(parent, "DungeonForge-framecheck-")
	if e != nil {
		fmt.Fprintln(w, e)
		return 2
	}
	fmt.Fprintln(w, "Report:", dir)
	r := report{Suite: *suite, Platform: runtime.GOOS + "/" + runtime.GOARCH, RenderTags: *tags}
	noDisplay := runtime.GOOS == "linux" && ((strings.Contains(","+*tags+",", ",x11,") && os.Getenv("DISPLAY") == "") || (os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == ""))
	if noDisplay {
		why := "no Linux graphics display for the selected backend; provide DISPLAY or a Wayland session"
		for _, c := range cases {
			r.add(result{Name: c.Name, Status: "SKIP", Reason: why})
		}
		r.Complete = true
		if e = saveReport(dir, r); e != nil {
			fmt.Fprintln(w, e)
		}
		fmt.Fprintf(w, "0 PASS, 0 FAIL, %d SKIP: %s\n", r.Skipped, why)
		return 2
	}
	if e = saveReport(dir, r); e != nil {
		fmt.Fprintln(w, e)
		return 2
	}
	incomplete := func(why string) int {
		r.Error = why
		if err := saveReport(dir, r); err != nil {
			fmt.Fprintln(w, err)
		}
		fmt.Fprintln(w, why)
		return 2
	}
	bin, e := compile(ctx, root, dir, *tags)
	if e != nil {
		return incomplete(e.Error())
	}
	defer os.Remove(bin) // only the executable this run created in its private directory
	for _, c := range cases {
		if ctx.Err() != nil {
			return incomplete("interrupted; report contains only tests started so far")
		}
		fmt.Fprintln(w, "RUN ", c.Name)
		res := runCase(ctx, bin, pkg, dir, c, *timeout, *keep)
		r.add(res)
		reason := []rune(res.Reason)
		if len(reason) > 300 {
			reason = append(reason[:300], '…')
		}
		fmt.Fprintf(w, "%-4s %s (%.2fs, %d captures) %s\n", res.Status, res.Name, res.DurationSeconds, res.Captures, string(reason))
		if e = saveReport(dir, r); e != nil {
			fmt.Fprintln(w, e)
			return 2
		}
	}
	if ctx.Err() != nil {
		return incomplete("interrupted; report contains only tests started so far")
	}
	r.Complete = true
	if e = saveReport(dir, r); e != nil {
		fmt.Fprintln(w, e)
		return 2
	}
	fmt.Fprintf(w, "%d PASS, %d FAIL, %d SKIP\n", r.Passed, r.Failed, r.Skipped)
	if r.Failed > 0 {
		return 1
	}
	if r.Skipped > 0 {
		return 2
	}
	return 0
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(run(ctx, os.Args[1:], os.Stdout))
}
