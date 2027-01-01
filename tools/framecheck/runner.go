package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type result struct {
	Name, Status, Reason string
	DurationSeconds      float64
	Captures             int
}
type report struct {
	Suite, Platform, RenderTags string
	Complete                    bool
	Error                       string `json:",omitempty"`
	Results                     []result
	Passed, Failed, Skipped     int
}

func (r *report) add(v result) {
	r.Results = append(r.Results, v)
	switch v.Status {
	case "PASS":
		r.Passed++
	case "FAIL":
		r.Failed++
	case "SKIP":
		r.Skipped++
	}
}
func saveReport(dir string, r report) error {
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	// Keep the previous complete JSON readable if the process is stopped mid-write.
	tmp, e := os.CreateTemp(dir, ".report-*.json")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if _, e = tmp.Write(append(b, '\n')); e != nil {
		tmp.Close()
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "report.json"))
}
func childEnv(env []string, c testCase, dir string, optional bool) []string {
	var clean []string
	for _, v := range env {
		k, _, _ := strings.Cut(v, "=")
		k = strings.ToUpper(k)
		// Historical export hooks can point at arbitrary files; all captures in
		// an audit must instead be contained in the unique output directory.
		if strings.HasPrefix(k, "DUNGEONFORGE_") || strings.HasPrefix(k, "SWARM_") || strings.HasPrefix(k, "THUNDER_") || k == "AEGIS_FRAMES" || k == "RS_FRAMES" || k == "KING_EXPORT" || k == "AVATAR_CAPTURE" {
			continue
		}
		clean = append(clean, v)
	}
	for _, k := range c.Flags {
		clean = append(clean, k+"=1")
	}
	want := map[string]bool{}
	for _, k := range c.Directories {
		want[k] = true
	}
	if optional {
		want["DUNGEONFORGE_SCREENSHOTS"] = true
	}
	for _, k := range sortedKeys(want) {
		clean = append(clean, k+"="+dir)
	}
	return clean
}
func parseLog(rd io.Reader, n string) (status, reason string) {
	scan := bufio.NewScanner(rd)
	scan.Buffer(make([]byte, 8192), 8<<20)
	first, last := "", ""
	diagnosticLines := 0
	problem := ""
	for scan.Scan() {
		l := scan.Text()
		trim := strings.TrimSpace(l)
		if strings.HasPrefix(trim, "panic:") || strings.HasPrefix(trim, "fatal error:") || strings.HasPrefix(trim, "SIGSEGV") {
			if problem == "" {
				problem = trim
			}
		}
		if strings.Contains(trim, "_test.go:") {
			if diagnosticLines == 0 {
				first = trim
			}
			diagnosticLines++
			last = trim
		}
		for _, v := range []string{"PASS", "FAIL", "SKIP"} {
			if strings.HasPrefix(l, "--- "+v+": "+n+" (") {
				status = v
				switch v {
				case "SKIP":
					reason = last
					if reason == "" {
						reason = "test skipped without a diagnostic; see test.log"
					}
				case "FAIL":
					// testing's text format gives Logf and Errorf identical prefixes.
					// Do not label an informational measurement as the cause of failure.
					switch diagnosticLines {
					case 0:
						reason = "test failed without a diagnostic; see test.log"
					case 1:
						reason = "test failed; reported output: " + first
					default:
						reason = fmt.Sprintf("test failed; %d diagnostic lines in test.log; first: %s", diagnosticLines, first)
					}
				}
			}
		}
	}
	if e := scan.Err(); e != nil {
		return "FAIL", "could not read complete test log: " + e.Error()
	}
	if problem != "" {
		return "FAIL", problem
	}
	if status == "" {
		return "FAIL", "no top-level result for " + n
	}
	return status, reason
}

// The checked-in Windows raylib 5.5 DLL is already used by the normal client.
// Supply its directory to this child only; never modify the caller's PATH.
func nativeRuntimeEnv(env []string, root, platform string) []string {
	if platform != "windows" {
		return env
	}
	assets := filepath.Join(root, "assets")
	if stat, e := os.Stat(filepath.Join(assets, "raylib.dll")); e != nil || !stat.Mode().IsRegular() {
		return env
	}
	result := make([]string, 0, len(env)+1)
	old := ""
	for _, v := range env {
		k, value, _ := strings.Cut(v, "=")
		if strings.EqualFold(k, "PATH") {
			old = value
			continue
		}
		result = append(result, v)
	}
	if old != "" {
		assets += ";" + old
	}
	return append(result, "PATH="+assets)
}

func runCase(ctx context.Context, bin, cwd, dir string, c testCase, timeout time.Duration, keep string) result {
	v := result{Name: c.Name, Status: "FAIL"}
	caseDir := filepath.Join(dir, c.Name)
	if e := os.Mkdir(caseDir, 0755); e != nil {
		v.Reason = e.Error()
		return v
	}
	caps := filepath.Join(caseDir, "captures")
	if e := os.Mkdir(caps, 0755); e != nil {
		v.Reason = e.Error()
		return v
	}
	log, e := os.Create(filepath.Join(caseDir, "test.log"))
	if e != nil {
		v.Reason = e.Error()
		return v
	}
	ctx, stop := context.WithTimeout(ctx, timeout+3*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, bin, "-test.run", "^"+regexp.QuoteMeta(c.Name)+"$", "-test.v", "-test.timeout="+timeout.String())
	cmd.Dir = cwd
	cmd.Env = nativeRuntimeEnv(childEnv(os.Environ(), c, caps, keep != "none"), filepath.Clean(filepath.Join(cwd, "..", "..")), runtime.GOOS)
	cmd.Stdout, cmd.Stderr = log, log
	start := time.Now()
	err := cmd.Run()
	v.DurationSeconds = time.Since(start).Seconds()
	if _, e := log.Seek(0, 0); e == nil {
		v.Status, v.Reason = parseLog(log, c.Name)
	} else {
		v.Reason = e.Error()
	}
	log.Close()
	if ctx.Err() != nil {
		v.Status = "FAIL"
		v.Reason = ctx.Err().Error()
	} else if err != nil {
		v.Status = "FAIL"
		if v.Reason == "" || strings.HasPrefix(v.Reason, "no top-level") {
			v.Reason = err.Error() + "; see test.log"
		}
	}
	_ = filepath.WalkDir(caps, func(_ string, d os.DirEntry, e error) error {
		if e == nil && d.Type().IsRegular() {
			v.Captures++
		}
		return nil
	})
	if keep == "none" || keep == "failed" && v.Status != "FAIL" {
		if e := os.RemoveAll(caps); e != nil {
			v.Status = "FAIL"
			v.Reason = "could not clean up this case's private capture directory: " + e.Error()
		}
	}
	return v
}
func compile(ctx context.Context, root, dir, tags string) (string, error) {
	exe := "render.test"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	bin := filepath.Join(dir, exe)
	args := []string{"test", "-c", "-o", bin}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, "./internal/render")
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = root
	cmd.Env = os.Environ()
	// A cross-built test binary cannot validate the current platform/display.
	cmd.Env = append(cmd.Env, "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	if runtime.GOOS == "windows" {
		cmd.Env = append(cmd.Env, "CGO_ENABLED=0")
	}
	log, e := os.Create(filepath.Join(dir, "build.log"))
	if e != nil {
		return "", e
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	if e = cmd.Run(); e != nil {
		return "", fmt.Errorf("cannot build native render tests: %w (see %s)", e, log.Name())
	}
	return bin, nil
}
