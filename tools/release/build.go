package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func output(ctx context.Context, root string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = root
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, e := cmd.Output()
	if e != nil {
		return nil, fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), e, strings.TrimSpace(stderr.String()))
	}
	return b, nil
}
func git(ctx context.Context, root string, args ...string) (string, error) {
	b, e := output(ctx, root, nil, "git", args...)
	return strings.TrimSpace(string(b)), e
}
func windowsEnv(base []string) []string {
	fixed := map[string]string{"GOOS": "windows", "GOARCH": "amd64", "GOAMD64": "v1", "CGO_ENABLED": "0", "GOWORK": "off", "GOFLAGS": "", "GOEXPERIMENT": ""}
	env := make([]string, 0, len(base)+len(fixed))
	for _, v := range base {
		k, _, _ := strings.Cut(v, "=")
		if _, yes := fixed[strings.ToUpper(k)]; !yes {
			env = append(env, v)
		}
	}
	for _, k := range []string{"GOOS", "GOARCH", "GOAMD64", "CGO_ENABLED", "GOWORK", "GOFLAGS", "GOEXPERIMENT"} {
		env = append(env, k+"="+fixed[k])
	}
	return env
}

var versionName = regexp.MustCompile(`^v[0-9][A-Za-z0-9._-]{0,47}$`)

func validVersion(v string) bool { return versionName.MatchString(v) }

// Consult the target checkout, not version constants embedded in an older copy
// of the packer binary. Fail loudly if version declarations stop being literals.
func constant(root, file, key string) (string, error) {
	f, e := parser.ParseFile(token.NewFileSet(), filepath.Join(root, file), nil, 0)
	if e != nil {
		return "", e
	}
	for _, d := range f.Decls {
		decl, ok := d.(*ast.GenDecl)
		if !ok || decl.Tok != token.CONST {
			continue
		}
		for _, spec := range decl.Specs {
			s, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, n := range s.Names {
				if n.Name != key || i >= len(s.Values) {
					continue
				}
				v, ok := s.Values[i].(*ast.BasicLit)
				if !ok {
					break
				}
				if v.Kind == token.STRING {
					return strconv.Unquote(v.Value)
				}
				if v.Kind == token.INT {
					return v.Value, nil
				}
			}
		}
	}
	return "", fmt.Errorf("literal %s was not found in %s", key, file)
}
func sourceVersions(root string) (manifest, error) {
	m := manifest{Format: 1, Target: "windows/amd64"}
	var e error
	if m.GameVersion, e = constant(root, "internal/config/config.go", "GameVersion"); e != nil {
		return m, e
	}
	if !validVersion(m.GameVersion) {
		return m, fmt.Errorf("unsupported game version label %q", m.GameVersion)
	}
	for _, x := range []struct {
		file, key string
		dst       *int
	}{{"internal/protocol/types.go", "Version", &m.ProtocolVersion}, {"internal/dungeon/maze.go", "MazeVersion", &m.MazeVersion}, {"internal/dungeon/generate.go", "GeneratorVersion", &m.GeneratorVersion}} {
		s, err := constant(root, x.file, x.key)
		if err != nil {
			return m, err
		}
		*x.dst, err = strconv.Atoi(s)
		if err != nil || *x.dst <= 0 {
			return m, fmt.Errorf("invalid %s in %s", x.key, x.file)
		}
	}
	return m, nil
}
func checkoutInfo(ctx context.Context, root string) (manifest, time.Time, error) {
	m, e := sourceVersions(root)
	if e != nil {
		return m, time.Time{}, e
	}
	m.Commit, e = git(ctx, root, "rev-parse", "HEAD")
	if e != nil {
		return m, time.Time{}, e
	}
	status, e := git(ctx, root, "status", "--porcelain=v1", "--untracked-files=all")
	if e != nil {
		return m, time.Time{}, e
	}
	m.Dirty = status != ""
	stamp, e := git(ctx, root, "show", "-s", "--format=%ct", "HEAD")
	if e != nil {
		return m, time.Time{}, e
	}
	sec, e := strconv.ParseInt(stamp, 10, 64)
	if e != nil {
		return m, time.Time{}, e
	}
	env := windowsEnv(os.Environ())
	v, e := output(ctx, root, env, "go", "env", "GOVERSION")
	if e != nil {
		return m, time.Time{}, e
	}
	m.GoVersion = strings.TrimSpace(string(v))
	return m, time.Unix(sec, 0).UTC(), nil
}
func trackedFile(root, rel string) (string, error) {
	if !validName(rel) {
		return "", fmt.Errorf("invalid tracked asset path %q", rel)
	}
	p := root
	parts := strings.Split(rel, "/")
	for i, c := range parts {
		p = filepath.Join(p, c)
		fi, e := os.Lstat(p)
		if e != nil {
			return "", e
		}
		if fi.Mode()&os.ModeSymlink != 0 || i < len(parts)-1 && !fi.IsDir() || i == len(parts)-1 && !fi.Mode().IsRegular() {
			return "", fmt.Errorf("expected ordinary tracked asset, not a link or special file: %s", rel)
		}
	}
	return p, nil
}
func assets(ctx context.Context, root string) ([]source, error) {
	// Both the Git index mode and all on-disk path components must describe regular assets.
	b, e := output(ctx, root, nil, "git", "ls-files", "--stage", "-z", "--", "assets/stylized", "assets/raylib.dll", "assets/raylib-LICENSE.txt")
	if e != nil {
		return nil, e
	}
	var out []source
	for _, rec := range bytes.Split(b, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		hdr, name, ok := strings.Cut(string(rec), "\t")
		fields := strings.Fields(hdr)
		if !ok || len(fields) != 3 || (fields[0] != "100644" && fields[0] != "100755") || fields[2] != "0" {
			return nil, fmt.Errorf("nonregular or unmerged tracked asset %q", name)
		}
		dst := name
		if name == "assets/raylib.dll" || name == "assets/raylib-LICENSE.txt" {
			dst = strings.TrimPrefix(name, "assets/")
		}
		if !payloadName(dst) {
			return nil, fmt.Errorf("unexpected asset %q", name)
		}
		src, err := trackedFile(root, name)
		if err != nil {
			return nil, err
		}
		out = append(out, source{Name: dst, File: src})
	}
	return out, nil
}

type module struct {
	Path, Version, Dir string
	Main               bool
	Replace            *module
}

func readModules(b []byte) (map[string]module, error) {
	out := map[string]module{}
	dec := json.NewDecoder(bytes.NewReader(b))
	for {
		var p struct{ Module *module }
		e := dec.Decode(&p)
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		m := p.Module
		if m == nil || m.Main {
			continue
		}
		if m.Replace != nil {
			return nil, fmt.Errorf("cannot represent replacement of %s as a versioned upstream dependency", m.Path)
		}
		if m.Path == "" || m.Version == "" || m.Dir == "" {
			return nil, fmt.Errorf("incomplete Go module metadata")
		}
		if old, ok := out[m.Path]; ok && (old.Version != m.Version || old.Dir != m.Dir) {
			return nil, fmt.Errorf("ambiguous dependency %s", m.Path)
		}
		out[m.Path] = *m
	}
	return out, nil
}
func noticeFiles(dir string) ([]string, error) {
	es, e := os.ReadDir(dir)
	if e != nil {
		return nil, e
	}
	var names []string
	license := false
	for _, f := range es {
		if !f.Type().IsRegular() {
			continue
		}
		n := strings.ToUpper(f.Name())
		isLicense := strings.HasPrefix(n, "LICENSE") || strings.HasPrefix(n, "LICENCE") || strings.HasPrefix(n, "COPYING")
		if isLicense || strings.HasPrefix(n, "NOTICE") || n == "PATENTS" {
			names = append(names, f.Name())
			license = license || isLicense
		}
	}
	if !license {
		return nil, fmt.Errorf("no license found in %s", filepath.Base(dir))
	}
	sort.Strings(names)
	return names, nil
}
func collectNotices(ctx context.Context, root string, env []string) ([]source, []dependency, error) {
	b, e := output(ctx, root, env, "go", "list", "-mod=readonly", "-deps", "-json", "./cmd/client", "./cmd/server")
	if e != nil {
		return nil, nil, e
	}
	mods, e := readModules(b)
	if e != nil {
		return nil, nil, e
	}
	gr, e := output(ctx, root, env, "go", "env", "GOROOT")
	if e != nil {
		return nil, nil, e
	}
	godir := strings.TrimSpace(string(gr))
	golic, e := trackedFile(godir, "LICENSE")
	if e != nil {
		return nil, nil, e
	}
	sources := []source{{Name: "licenses/Go/LICENSE", File: golic}}
	var deps []dependency
	var list []string
	for k := range mods {
		list = append(list, k)
	}
	sort.Strings(list)
	var index strings.Builder
	index.WriteString("DungeonForge, Windows AMD64\nGo runtime/toolchain: licenses/Go/LICENSE\nRaylib DLL: raylib-LICENSE.txt\nArt and models: assets/stylized/CREDITS.md and assets/stylized/licenses/\n\nGo modules linked into the client or server:\n")
	for _, key := range list {
		m := mods[key]
		names, err := noticeFiles(m.Dir)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", key, err)
		}
		d := dependency{Path: m.Path, Version: m.Version}
		for _, n := range names {
			src, err := trackedFile(m.Dir, n)
			if err != nil {
				return nil, nil, err
			}
			name := "licenses/" + m.Path + "@" + m.Version + "/" + n
			if !validName(name) {
				return nil, nil, fmt.Errorf("invalid license file path")
			}
			sources = append(sources, source{Name: name, File: src})
			d.Notices = append(d.Notices, name)
		}
		fmt.Fprintf(&index, "%s %s\n", key, m.Version)
		for _, n := range d.Notices {
			fmt.Fprintf(&index, "  %s\n", n)
		}
		deps = append(deps, d)
	}
	sources = append(sources, inline("THIRD-PARTY-NOTICES.txt", index.String()))
	return sources, deps, nil
}
func readme(m manifest) string {
	return fmt.Sprintf(`DungeonForge %s • Windows x64
Сборка: %s   Рабочая копия изменена: %t
Сетевой протокол: %d; лабиринт: %d; стандартный генератор: %d.

1. Полностью распакуйте ZIP в новую доступную для записи папку. Не запускайте игру прямо из архива и не распаковывайте поверх прежнего профиля. Оставьте raylib.dll рядом с программой и не перемещайте assets отдельно.
2. Запустите DungeonForge.exe. Для одиночной игры отдельный сервер не нужен. В меню можно выбрать класс, начать игру или открыть настройки.
3. Для выделенного сервера запустите server.exe; у игроков и сервера должна быть одна сборка. Список параметров: server.exe -help. Сервер по умолчанию слушает UDP 7777.
4. Пустой client.json включает штатные настройки игры. Профиль, история, сохранения и адреса игроков в архив не входят. Существующую копию игры и её настройки удалять не нужно.
5. manifest.json содержит версию и SHA256 каждого файла полезной нагрузки. Сверка всего ZIP в PowerShell: Get-FileHash -Algorithm SHA256 <имя.zip>. Сумма лежит в соседнем <имя.zip>.sha256. Эти суммы проверяют целостность; они не являются цифровой подписью.
`, m.GameVersion, m.Commit, m.Dirty, m.ProtocolVersion, m.MazeVersion, m.GeneratorVersion)
}
func isInside(root, p string) bool {
	rel, e := filepath.Rel(root, p)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
func buildRelease(ctx context.Context, start, parent string, allowDirty bool) (string, error) {
	root, e := git(ctx, start, "rev-parse", "--show-toplevel")
	if e != nil {
		return "", e
	}
	root, e = filepath.Abs(root)
	if e != nil {
		return "", e
	}
	m, stamp, e := checkoutInfo(ctx, root)
	if e != nil {
		return "", e
	}
	if m.Dirty && !allowDirty {
		return "", fmt.Errorf("working tree is dirty: commit changes or explicitly use -allow-dirty")
	}
	if parent == "" {
		parent = os.TempDir()
	}
	parent, e = filepath.Abs(parent)
	if e != nil {
		return "", e
	}
	// Don't make the release itself an untracked input on a subsequent invocation.
	if isInside(root, parent) && !isInside(filepath.Join(root, "bin"), parent) {
		return "", fmt.Errorf("choose an output parent outside the checkout or under its ignored bin directory")
	}
	work, e := os.MkdirTemp("", "DungeonForge-release-build-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(work)
	env := windowsEnv(os.Environ())
	src, e := assets(ctx, root)
	if e != nil {
		return "", e
	}
	licenses, dependencies, e := collectNotices(ctx, root, env)
	if e != nil {
		return "", e
	}
	src = append(src, licenses...)
	m.Dependencies = dependencies
	for _, q := range []struct{ name, pkg, ld string }{{"DungeonForge.exe", "./cmd/client", "-s -w -H=windowsgui"}, {"server.exe", "./cmd/server", "-s -w"}} {
		path := filepath.Join(work, q.name)
		_, e = output(ctx, root, env, "go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-ldflags", q.ld, "-o", path, q.pkg)
		if e != nil {
			return "", e
		}
		src = append(src, source{Name: q.name, File: path})
	}
	src = append(src, inline("README-RU.txt", readme(m)), inline("client.json", "{}\n"))
	// The caller's config, progression and other incidental checkout files are never opened.
	if e = os.MkdirAll(parent, 0755); e != nil {
		return "", e
	}
	base := "DungeonForge-" + m.GameVersion + "-windows-amd64"
	dir, e := os.MkdirTemp(parent, base+"-")
	if e != nil {
		return "", e
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	zipPath := filepath.Join(dir, base+".zip")
	if e = writeArchive(zipPath, src, m, stamp); e != nil {
		return "", e
	}
	sum, e := checksum(zipPath)
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(zipPath+".sha256", []byte(sum+"  "+filepath.Base(zipPath)+"\n"), 0644); e != nil {
		return "", e
	}
	if _, e = verifyRelease(zipPath); e != nil {
		return "", fmt.Errorf("built archive did not pass verification: %w", e)
	}
	after, e := git(ctx, root, "rev-parse", "HEAD")
	if e != nil {
		return "", e
	}
	status, e := git(ctx, root, "status", "--porcelain=v1", "--untracked-files=all")
	if e != nil {
		return "", e
	}
	if after != m.Commit || (status != "") != m.Dirty {
		return "", fmt.Errorf("source revision or dirty state changed during packaging; retry")
	}
	keep = true
	return zipPath, nil
}
