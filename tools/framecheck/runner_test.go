package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestFakeFramecheckChild(t *testing.T) {
	switch os.Getenv("FRAMECHECK_FIXTURE") {
	case "pass", "fail", "skip", "timeout":
	default:
		t.Skip("only run as the isolated child of the framecheck self-test")
	}
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" {
		t.Fatal("missing private output")
	}
	if err := os.WriteFile(filepath.Join(dir, "capture.png"), []byte("test capture placeholder"), 0600); err != nil {
		t.Fatal(err)
	}
	switch os.Getenv("FRAMECHECK_FIXTURE") {
	case "fail":
		t.Fatal("fake renderer assertion")
	case "skip":
		t.Skip("fake feature unavailable")
	case "timeout":
		time.Sleep(10 * time.Second)
	}
}
func TestIsolatedStatusesAndPrivatePaths(t *testing.T) {
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	unrelated := t.TempDir()
	t.Setenv("DUNGEONFORGE_SCREENSHOTS", unrelated)
	for _, tc := range []struct {
		kind, status, reason string
		remains              bool
	}{{"fail", "FAIL", "fake renderer assertion", true}, {"pass", "PASS", "", false}, {"skip", "SKIP", "fake feature unavailable", false}, {"timeout", "FAIL", "timed out", true}} {
		t.Run(tc.kind, func(t *testing.T) {
			t.Setenv("FRAMECHECK_FIXTURE", tc.kind)
			dir := t.TempDir()
			to := 3 * time.Second
			if tc.kind == "timeout" {
				to = 80 * time.Millisecond
			}
			c := testCase{Name: "TestFakeFramecheckChild"}
			res := runCase(context.Background(), bin, dir, dir, c, to, "failed")
			if res.Status != tc.status || !strings.Contains(res.Reason, tc.reason) || res.Captures != 1 {
				t.Fatalf("%+v", res)
			}
			_, err := os.Stat(filepath.Join(dir, c.Name, "captures", "capture.png"))
			if (err == nil) != tc.remains {
				t.Fatalf("capture retention: %v", err)
			}
			if _, err = os.Stat(filepath.Join(dir, c.Name, "test.log")); err != nil {
				t.Fatal(err)
			}
		})
	}
	fs, e := os.ReadDir(unrelated)
	if e != nil || len(fs) != 0 {
		t.Fatal("child touched inherited capture location", fs, e)
	}
}
func TestMissingTestNeverPasses(t *testing.T) {
	s, _ := parseLog(strings.NewReader("testing: warning: no tests to run\nPASS\n"), "TestAbsent")
	if s != "FAIL" {
		t.Fatal(s)
	}
}
func TestDiscoverHelpersAndGates(t *testing.T) {
	dir := t.TempDir()
	f := `package render
import ("os";"testing";rl "github.com/gen2brain/raylib-go/raylib")
func TestVisual(t *testing.T){ take(t) }
func TestHeadless(t *testing.T){}
func TestAudio(t *testing.T){if os.Getenv("DUNGEONFORGE_AUDIO_TEST")!="1"{t.Skip("audio device")}}
func take(t *testing.T){target:=os.Getenv("RS_FRAMES");if target=="" || os.Getenv("DUNGEONFORGE_RENDER_TEST")!="1"{t.Skip("requires GL")};rl.InitWindow(100,100,"x");if os.Getenv("SWARM_TRACE")!=""{}}
`
	if e := os.WriteFile(filepath.Join(dir, "fake_test.go"), []byte(f), 0644); e != nil {
		t.Fatal(e)
	}
	c, e := discover(dir)
	if e != nil || len(c) != 1 || fmt.Sprint(c[0]) != "{TestVisual [DUNGEONFORGE_RENDER_TEST] [RS_FRAMES]}" {
		t.Fatal(c, e)
	}
}
func TestRealCatalogAndList(t *testing.T) {
	root, e := findRoot(".")
	if e != nil {
		t.Fatal(e)
	}
	all, e := discover(filepath.Join(root, "internal", "render"))
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"TestSpiritFrames", "TestClericWakeFrameCost", "TestLichThresholdActual47c", "TestRadianceFrames", "TestMorgraveBashMotionPreview"} {
		sel, e := choose(all, "full", name)
		if e != nil {
			t.Fatal(e)
		}
		if name == "TestRadianceFrames" && fmt.Sprint(sel[0].Directories) != "[RS_FRAMES]" {
			t.Fatal(sel)
		}
		if name == "TestLichThresholdActual47c" && fmt.Sprint(sel[0].Flags) != "[DUNGEONFORGE_LICH_THRESHOLD DUNGEONFORGE_RENDER_TEST]" {
			t.Fatal(sel)
		}
	}
	var buf bytes.Buffer
	code := run(context.Background(), []string{"-list", "-repo", root}, &buf)
	if code != 0 || !strings.Contains(buf.String(), "7 visual tests selected") {
		t.Fatal(code, buf.String())
	}
	if _, e = choose(all, "full", "../../outside"); e == nil {
		t.Fatal("accepted non-catalog path")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("DISPLAY", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		parent := t.TempDir()
		if e = os.WriteFile(filepath.Join(parent, "existing"), []byte("untouched"), 0644); e != nil {
			t.Fatal(e)
		}
		buf.Reset()
		code = run(context.Background(), []string{"-out", parent, "-repo", root}, &buf)
		if code != 2 || !strings.Contains(buf.String(), "7 SKIP") {
			t.Fatal(code, buf.String())
		}
		names, e := filepath.Glob(filepath.Join(parent, "DungeonForge-framecheck-*", "report.json"))
		if e != nil || len(names) != 1 {
			t.Fatal(names, e)
		}
		b, e := os.ReadFile(names[0])
		var rep report
		if e != nil || json.Unmarshal(b, &rep) != nil || rep.Passed != 0 || rep.Skipped != 7 {
			t.Fatal(e, rep)
		}
		b, e = os.ReadFile(filepath.Join(parent, "existing"))
		if e != nil || string(b) != "untouched" {
			t.Fatal(e, string(b))
		}
	}
}
func TestBundledWindowsDLLIsChildOnly(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "assets")
	if e := os.Mkdir(assets, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(assets, "raylib.dll"), []byte("DLL placeholder"), 0600); e != nil {
		t.Fatal(e)
	}
	input := []string{"Path=prior", "HOME=somewhere"}
	out := nativeRuntimeEnv(input, root, "windows")
	if fmt.Sprint(out) != fmt.Sprint([]string{"HOME=somewhere", "PATH=" + assets + ";prior"}) || input[0] != "Path=prior" {
		t.Fatal(input, out)
	}
	if nativeRuntimeEnv(input, root, "linux")[0] != "Path=prior" {
		t.Fatal("modified non-Windows environment")
	}
}

func TestReportCanBeReplacedAndInterrupted(t *testing.T) {
	dir := t.TempDir()
	r := report{Suite: "smoke"}
	if e := saveReport(dir, r); e != nil {
		t.Fatal(e)
	}
	r.add(result{Name: "TestExample", Status: "PASS"})
	r.Error = "interrupted"
	if e := saveReport(dir, r); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(filepath.Join(dir, "report.json"))
	if e != nil {
		t.Fatal(e)
	}
	var got report
	if e := json.Unmarshal(data, &got); e != nil || got.Complete || got.Passed != 1 || got.Error != r.Error {
		t.Fatalf("invalid checkpoint %#v: %v", got, e)
	}
	files, e := os.ReadDir(dir)
	if e != nil || len(files) != 1 {
		t.Fatalf("unexpected temporary files after write: %v %v", files, e)
	}
}

// T.Errorf does not stop a test, so subsequent T.Logf measurements are not
// necessarily its cause. Both are printed using exactly the same log prefix.
func TestFailureReasonDoesNotBlameFinalMeasurement(t *testing.T) {
	log := "    graphics_test.go:14: guard is detached\n    graphics_test.go:51: later frame brightness 56\n--- FAIL: TestScene (1.00s)\nFAIL\n"
	status, reason := parseLog(strings.NewReader(log), "TestScene")
	if status != "FAIL" || !strings.Contains(reason, "2 diagnostic lines in test.log") || !strings.Contains(reason, "first: graphics_test.go:14") || strings.Contains(reason, "brightness") {
		t.Fatal(status, reason)
	}
}
