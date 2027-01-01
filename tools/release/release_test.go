package main

import (
	"archive/zip"
	"bytes"
	"context"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

func fakePE(t *testing.T, sub uint16, dll bool) []byte {
	t.Helper()
	var b bytes.Buffer
	buf := make([]byte, 0x80)
	copy(buf, "MZ")
	binary.LittleEndian.PutUint32(buf[0x3c:], 0x80)
	b.Write(buf)
	b.WriteString("PE\x00\x00")
	h := pe.OptionalHeader64{Magic: 0x20b, Subsystem: sub, NumberOfRvaAndSizes: 16}
	c := uint16(pe.IMAGE_FILE_EXECUTABLE_IMAGE)
	if dll {
		c |= pe.IMAGE_FILE_DLL
	}
	for _, v := range []any{pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, SizeOfOptionalHeader: uint16(binary.Size(h)), Characteristics: c}, h} {
		if e := binary.Write(&b, binary.LittleEndian, v); e != nil {
			t.Fatal(e)
		}
	}
	return b.Bytes()
}
func sample(t *testing.T) (manifest, []source) {
	m := manifest{Format: 1, GameVersion: "v18", ProtocolVersion: 58, MazeVersion: 19, GeneratorVersion: 5, Commit: strings.Repeat("a", 40), Target: "windows/amd64", GoVersion: "go1.25", Dependencies: []dependency{{Path: "example.test/code", Version: "v1", Notices: []string{"licenses/example.test/code@v1/LICENSE"}}}}
	var sources []source
	for _, p := range required {
		s := inline(p, "placeholder "+p)
		switch p {
		case "DungeonForge.exe":
			s.Data = fakePE(t, 2, false)
		case "server.exe":
			s.Data = fakePE(t, 3, false)
		case "raylib.dll":
			s.Data = fakePE(t, 3, true)
		case "client.json":
			s.Data = []byte("{}\n")
		}
		sources = append(sources, s)
	}
	sources = append(sources, inline("licenses/example.test/code@v1/LICENSE", "example license"))
	return m, sources
}
func fixtureZip(t *testing.T) string {
	t.Helper()
	m, s := sample(t)
	p := filepath.Join(t.TempDir(), "game.zip")
	if e := writeArchive(p, s, m, time.Unix(1000000000, 0)); e != nil {
		t.Fatal(e)
	}
	sum, e := checksum(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p+".sha256", []byte(sum+"  game.zip\n"), 0600); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestVerifyFakePEAndManifest(t *testing.T) {
	p := fixtureZip(t)
	m, e := verifyRelease(p)
	if e != nil || len(m.Files) != len(required)+1 {
		t.Fatal(m, e)
	}
	before, _ := os.ReadDir(filepath.Dir(p))
	var out bytes.Buffer
	if run(context.Background(), []string{"-verify", p}, &out) != 0 || !strings.Contains(out.String(), "PE x64") {
		t.Fatal(out.String())
	}
	after, _ := os.ReadDir(filepath.Dir(p))
	if len(before) != len(after) {
		t.Fatal("verification wrote additional files")
	}
	if e = os.WriteFile(p+".sha256", []byte("wrong"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = verifyRelease(p); e == nil {
		t.Fatal("accepted incorrect archive SHA")
	}
	if e = verifyPE("server.exe", fakePE(t, 2, false)); e == nil {
		t.Fatal("accepted GUI as server")
	}
	if e = verifyPE("raylib.dll", fakePE(t, 3, false)); e == nil {
		t.Fatal("accepted regular executable as DLL")
	}
	if e = verifyPE("DungeonForge.exe", []byte("ELF")); e == nil {
		t.Fatal("accepted non-PE")
	}
}
func rewriteZip(t *testing.T, p string, edit func(string, []byte) (string, []byte)) {
	t.Helper()
	z, e := zip.OpenReader(p)
	if e != nil {
		t.Fatal(e)
	}
	type elem struct {
		n string
		b []byte
	}
	var xs []elem
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		n, b := edit(f.Name, b)
		xs = append(xs, elem{n, b})
	}
	z.Close()
	fp, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	wr := zip.NewWriter(fp)
	for _, x := range xs {
		w, e := wr.Create(x.n)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(x.b); e != nil {
			t.Fatal(e)
		}
	}
	if e = wr.Close(); e != nil {
		t.Fatal(e)
	}
	if e = fp.Close(); e != nil {
		t.Fatal(e)
	}
}
func TestAlteredZIPsNeverPass(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(string, []byte) (string, []byte)
	}{
		{"hash", func(n string, b []byte) (string, []byte) {
			if n == "README-RU.txt" {
				b[0] ^= 1
			}
			return n, b
		}},
		{"manifest missing payload", func(n string, b []byte) (string, []byte) {
			if n == manifestName {
				var m manifest
				_ = json.Unmarshal(b, &m)
				m.Files = m.Files[1:]
				b, _ = json.Marshal(m)
			}
			return n, b
		}},
		{"traversal", func(n string, b []byte) (string, []byte) {
			if n == "README-RU.txt" {
				n = "assets/stylized/../../secret"
			}
			return n, b
		}},
		{"case duplicate", func(n string, b []byte) (string, []byte) {
			if n == "README-RU.txt" {
				n = "ASSETS/STYLIZED/CREDITS.MD"
			}
			return n, b
		}},
		{"private settings", func(n string, b []byte) (string, []byte) {
			if n == "client.json" {
				b = []byte("{\"admin\":1}")
			}
			return n, b
		}},
		{"missing notice", func(n string, b []byte) (string, []byte) {
			if n == manifestName {
				var m manifest
				_ = json.Unmarshal(b, &m)
				m.Dependencies[0].Notices = []string{"licenses/missing"}
				b, _ = json.Marshal(m)
			}
			return n, b
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := fixtureZip(t)
			rewriteZip(t, p, test.edit)
			if _, e := verifyArchive(p, true); e == nil {
				t.Fatal("accepted corrupted content")
			}
		})
	}
}
func TestOutputCollisionAndNames(t *testing.T) {
	m, s := sample(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "preserve.zip")
	if e := os.WriteFile(p, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := writeArchive(p, s, m, time.Now()); e == nil {
		t.Fatal("overwrote prior output")
	}
	if b, _ := os.ReadFile(p); string(b) != "existing" {
		t.Fatal("modified original")
	}
	for _, bad := range []string{"../x", "/x", "assets/stylized/AUX.txt", "assets/stylized/x.", "assets/stylized/COM9.foo", "a\\b", "a:b", "client.progression.json"} {
		if payloadName(bad) {
			t.Fatal("unsafe name", bad)
		}
	}
	duplicate := append(s, inline("assets/stylized/credits.MD", "alternate"))
	if e := writeArchive(filepath.Join(dir, "new.zip"), duplicate, m, time.Now()); e == nil {
		t.Fatal("accepted Windows case collision")
	}
}
func testGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	a := append([]string{"-c", "user.name=Release QA", "-c", "user.email=release@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	c := exec.Command("git", a...)
	c.Dir = dir
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("git %v: %s %v", args, b, e)
	}
}
func TestOnlyTrackedAssetsAndNoLinkedComponents(t *testing.T) {
	if _, e := exec.LookPath("git"); e != nil {
		t.Skip("Git executable is required for the index fixture")
	}
	dir := t.TempDir()
	write := func(n, v string) {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(v), 0644); e != nil {
			t.Fatal(e)
		}
	}
	write("assets/stylized/allowed.glb", "GLB")
	write("assets/raylib.dll", "dll")
	write("assets/raylib-LICENSE.txt", "license")
	write("assets/stylized/CREDITS.md", "credits")
	write("client.json", "private existing profile")
	write("progression.json", "private progression")
	testGit(t, dir, "init", "-q")
	testGit(t, dir, "add", ".")
	write("assets/stylized/private-screenshot.png", "not tracked")
	a, e := assets(context.Background(), dir)
	if e != nil || len(a) != 4 {
		t.Fatal(a, e)
	}
	for _, s := range a {
		if strings.Contains(s.Name, "private") || s.Name == "client.json" {
			t.Fatal("private file selected", s)
		}
	}
	if e = os.Symlink(filepath.Join(dir, "client.json"), filepath.Join(dir, "assets/stylized/linked")); e == nil {
		testGit(t, dir, "add", "assets/stylized/linked")
		if _, e = assets(context.Background(), dir); e == nil {
			t.Fatal("accepted a tracked symlink")
		}
	}
	if e = os.Symlink(filepath.Join(dir, "assets"), filepath.Join(dir, "linked-parent")); e == nil {
		if _, e = trackedFile(dir, "linked-parent/raylib.dll"); e == nil {
			t.Fatal("followed linked directory")
		}
	}
}
func TestTargetConstantsAndFactorySettings(t *testing.T) {
	root := "../.."
	m, e := sourceVersions(root)
	if e != nil {
		t.Fatal(e)
	}
	if m.GameVersion != config.GameVersion || m.ProtocolVersion != protocol.Version || m.MazeVersion != dungeon.MazeVersion || m.GeneratorVersion != dungeon.GeneratorVersion {
		t.Fatal("different from running game", m)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "client.json")
	if e = os.WriteFile(file, []byte("{}\n"), 0600); e != nil {
		t.Fatal(e)
	}
	a, e := config.LoadClientSettings(file)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(a)
	c, _ := json.Marshal(config.DefaultClientSettings())
	if !bytes.Equal(b, c) {
		t.Fatal("empty settings did not produce factory defaults")
	}
}
func TestPEBadCRC(t *testing.T) {
	p := fixtureZip(t)
	raw, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(p)
	if e != nil {
		t.Fatal(e)
	}
	var off int64
	for _, f := range z.File {
		if f.Name == "assets/stylized/CREDITS.md" {
			off, e = f.DataOffset()
			if e != nil {
				t.Fatal(e)
			}
			break
		}
	}
	z.Close()
	if off == 0 {
		t.Fatal("no entry")
	}
	raw[off+2] ^= 127
	if e = os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = verifyArchive(p, true); e == nil {
		t.Fatal("accepted damaged compressed data")
	}
}
func TestUnsupportedDependencyIsNotSilentlyOmitted(t *testing.T) {
	if _, e := noticeFiles(t.TempDir()); e == nil {
		t.Fatal("missing license")
	}
	if _, e := readModules([]byte(`{"Module":{"Path":"x","Version":"v1","Dir":"somewhere","Replace":{"Dir":"local"}}}`)); e == nil {
		t.Fatal("misreported local replacement as upstream")
	}
	env := windowsEnv([]string{"GOOS=linux", "goarch=arm64", "CGO_ENABLED=1", "GOWORK=/private", "A=B"})
	if s := fmt.Sprint(env); strings.Contains(s, "arm64") || strings.Contains(s, "linux") || !strings.Contains(s, "GOWORK=off") {
		t.Fatal(env)
	}
}
