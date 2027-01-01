package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const manifestName = "manifest.json"
const maxEntry = 512 << 20
const maxTotal = 2 << 30

var required = []string{"DungeonForge.exe", "server.exe", "raylib.dll", "raylib-LICENSE.txt", "README-RU.txt", "client.json", "assets/stylized/resources.json", "assets/stylized/CREDITS.md", "licenses/Go/LICENSE", "THIRD-PARTY-NOTICES.txt"}

type entry struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type dependency struct {
	Path    string   `json:"path"`
	Version string   `json:"version"`
	Notices []string `json:"notices"`
}
type manifest struct {
	Format           int          `json:"format"`
	GameVersion      string       `json:"game_version"`
	ProtocolVersion  int          `json:"protocol_version"`
	MazeVersion      int          `json:"maze_version"`
	GeneratorVersion int          `json:"generator_version"`
	Commit           string       `json:"commit"`
	Dirty            bool         `json:"worktree_dirty"`
	Target           string       `json:"target"`
	GoVersion        string       `json:"go_version"`
	Dependencies     []dependency `json:"dependencies"`
	Files            []entry      `json:"files"`
}
type source struct {
	Name, File string
	Data       []byte
}

func inline(name, text string) source { return source{Name: name, Data: []byte(text)} }
func validName(s string) bool {
	if !fs.ValidPath(s) || s == "." || strings.ContainsAny(s, "\\:\x00<>\"|?*") {
		return false
	}
	for _, part := range strings.Split(s, "/") {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
		for _, c := range part {
			if c < 32 {
				return false
			}
		}
		base := strings.ToUpper(strings.Split(part, ".")[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
			return false
		}
	}
	return true
}
func payloadName(s string) bool {
	if !validName(s) {
		return false
	}
	if strings.HasPrefix(s, "assets/stylized/") || strings.HasPrefix(s, "licenses/") {
		return true
	}
	for _, n := range required {
		if n == s {
			return true
		}
	}
	return false
}
func checksum(filename string) (string, error) {
	f, e := os.Open(filename)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func appendEntry(z *zip.Writer, s source, stamp time.Time) (entry, error) {
	h := &zip.FileHeader{Name: s.Name, Method: zip.Deflate, Modified: stamp.UTC()}
	h.SetMode(0644)
	if strings.EqualFold(path.Ext(s.Name), ".exe") {
		h.SetMode(0755)
	}
	w, e := z.CreateHeader(h)
	if e != nil {
		return entry{}, e
	}
	var r io.Reader = bytes.NewReader(s.Data)
	if s.File != "" {
		f, e := os.Open(s.File)
		if e != nil {
			return entry{}, e
		}
		defer f.Close()
		r = f
	}
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(w, hash), io.LimitReader(r, maxEntry+1))
	if e != nil {
		return entry{}, e
	}
	if n > maxEntry {
		return entry{}, fmt.Errorf("file too large: %s", s.Name)
	}
	return entry{Path: s.Name, Bytes: n, SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}
func writeArchive(filename string, sources []source, m manifest, stamp time.Time) error {
	seen := map[string]bool{}
	for _, s := range sources {
		k := strings.ToLower(s.Name)
		if !payloadName(s.Name) || seen[k] {
			return fmt.Errorf("unsafe or duplicate payload: %q", s.Name)
		}
		seen[k] = true
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Name < sources[j].Name })
	f, e := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	z := zip.NewWriter(f)
	var total int64
	m.Files = nil
	for _, s := range sources {
		var r entry
		r, e = appendEntry(z, s, stamp)
		if e != nil {
			break
		}
		total += r.Bytes
		if total > maxTotal {
			e = fmt.Errorf("oversize archive")
			break
		}
		m.Files = append(m.Files, r)
	}
	if e == nil {
		var b []byte
		b, e = json.MarshalIndent(m, "", "  ")
		if e == nil {
			_, e = appendEntry(z, source{Name: manifestName, Data: append(b, '\n')}, stamp)
		}
	}
	if err := z.Close(); e == nil {
		e = err
	}
	if err := f.Close(); e == nil {
		e = err
	}
	return e
}
func verifyPE(name string, data []byte) error {
	f, e := pe.NewFile(bytes.NewReader(data))
	if e != nil {
		return fmt.Errorf("%s: not a readable PE: %w", name, e)
	}
	defer f.Close()
	h, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return fmt.Errorf("%s is not Windows AMD64 PE32+", name)
	}
	dll := f.Characteristics&pe.IMAGE_FILE_DLL != 0
	switch name {
	case "DungeonForge.exe":
		if dll || h.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
			return fmt.Errorf("client is not a GUI executable")
		}
	case "server.exe":
		if dll || h.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_CUI {
			return fmt.Errorf("server is not a console executable")
		}
	case "raylib.dll":
		if !dll {
			return fmt.Errorf("raylib.dll is not a DLL")
		}
	}
	return nil
}
func readLimited(z *zip.File, limit int64) ([]byte, error) {
	if z.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s exceeds size limit", z.Name)
	}
	r, e := z.Open()
	if e != nil {
		return nil, e
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, limit+1))
}
func verifyArchive(filename string, inspectPE bool) (manifest, error) {
	var m manifest
	z, e := zip.OpenReader(filename)
	if e != nil {
		return m, e
	}
	defer z.Close()
	if len(z.File) > 10000 {
		return m, fmt.Errorf("too many entries")
	}
	entries := map[string]*zip.File{}
	fold := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		n := f.Name
		k := strings.ToLower(n)
		if !validName(n) || !f.Mode().IsRegular() || fold[k] || (n != manifestName && !payloadName(n)) {
			return m, fmt.Errorf("invalid or duplicate ZIP entry %q", n)
		}
		if f.UncompressedSize64 > maxEntry || total > maxTotal-f.UncompressedSize64 {
			return m, fmt.Errorf("oversize ZIP entry %s", n)
		}
		total += f.UncompressedSize64
		fold[k] = true
		entries[n] = f
	}
	mf := entries[manifestName]
	if mf == nil {
		return m, fmt.Errorf("missing manifest")
	}
	raw, e := readLimited(mf, 8<<20)
	if e != nil {
		return m, e
	}
	if e = json.Unmarshal(raw, &m); e != nil {
		return m, e
	}
	if m.Format != 1 || m.Target != "windows/amd64" || !validVersion(m.GameVersion) || m.ProtocolVersion < 1 || m.MazeVersion < 1 || m.GeneratorVersion < 1 || m.GoVersion == "" {
		return m, fmt.Errorf("invalid manifest metadata")
	}
	if len(m.Commit) != 40 && len(m.Commit) != 64 {
		return m, fmt.Errorf("invalid commit ID")
	}
	if _, e = hex.DecodeString(m.Commit); e != nil {
		return m, fmt.Errorf("invalid commit ID")
	}
	for _, n := range required {
		if entries[n] == nil {
			return m, fmt.Errorf("missing required payload %q", n)
		}
	}
	if len(entries) != len(m.Files)+1 {
		return m, fmt.Errorf("manifest membership or count differs from ZIP")
	}
	for _, d := range m.Dependencies {
		if d.Path == "" || d.Version == "" || len(d.Notices) == 0 {
			return m, fmt.Errorf("dependency notice missing")
		}
		for _, n := range d.Notices {
			if !strings.HasPrefix(n, "licenses/") || entries[n] == nil {
				return m, fmt.Errorf("missing notice for %s", d.Path)
			}
		}
	}
	for _, d := range m.Files {
		f := entries[d.Path]
		if f == nil || d.Path == manifestName || d.Bytes < 0 || uint64(d.Bytes) != f.UncompressedSize64 {
			return m, fmt.Errorf("invalid or repeated manifest entry %q", d.Path)
		}
		delete(entries, d.Path)
		h := sha256.New()
		switch {
		case inspectPE && (d.Path == "DungeonForge.exe" || d.Path == "server.exe" || d.Path == "raylib.dll"):
			b, err := readLimited(f, 128<<20)
			if err != nil {
				return m, err
			}
			if err = verifyPE(d.Path, b); err != nil {
				return m, err
			}
			h.Write(b)
		case d.Path == "client.json":
			b, err := readLimited(f, 32)
			if err != nil {
				return m, err
			}
			if string(b) != "{}\n" {
				return m, fmt.Errorf("client.json must contain only fresh factory defaults")
			}
			h.Write(b)
		default:
			r, err := f.Open()
			if err != nil {
				return m, err
			}
			_, err = io.Copy(h, r)
			closeErr := r.Close()
			if err != nil {
				return m, err
			}
			if closeErr != nil {
				return m, closeErr
			}
		}
		if hex.EncodeToString(h.Sum(nil)) != d.SHA256 {
			return m, fmt.Errorf("SHA256 mismatch for %s", d.Path)
		}
	}
	return m, nil
}
func verifyRelease(filename string) (manifest, error) {
	var m manifest
	for _, p := range []string{filename, filename + ".sha256"} {
		info, e := os.Stat(p)
		if e != nil {
			return m, e
		}
		if !info.Mode().IsRegular() {
			return m, fmt.Errorf("expected a regular file: %s", p)
		}
		if p == filename+".sha256" && info.Size() > 4096 {
			return m, fmt.Errorf("oversize archive checksum file")
		}
	}
	sf, e := os.Open(filename + ".sha256")
	if e != nil {
		return m, e
	}
	raw, e := io.ReadAll(io.LimitReader(sf, 4097))
	_ = sf.Close()
	if e != nil {
		return m, e
	}
	if len(raw) > 4096 {
		return m, fmt.Errorf("oversize archive checksum file")
	}
	sum, e := checksum(filename)
	if e != nil {
		return m, e
	}
	if string(raw) != sum+"  "+filepath.Base(filename)+"\n" {
		return m, fmt.Errorf("archive SHA256 sidecar mismatch")
	}
	return verifyArchive(filename, true)
}
