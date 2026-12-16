// Command icons builds Windows icon resources for both executables.
// Run from the repository root with go run ./tools/icons on Windows.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
)

type canvas struct{ *image.NRGBA }

// Draw convex or concave facets on a 64-unit grid.
func (c canvas) facet(rgb uint32, points ...int) {
	fill := color.NRGBA{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255}
	for y := 0; y < c.Rect.Dy(); y++ {
		for x := 0; x < c.Rect.Dx(); x++ {
			inside := false
			for i, j := 0, len(points)-2; i < len(points); j, i = i, i+2 {
				ax, ay, bx, by := points[i]*16, points[i+1]*16, points[j]*16, points[j+1]*16
				if (ay > y) != (by > y) && x < ax+(y-ay)*(bx-ax)/(by-ay) {
					inside = !inside
				}
			}
			if inside {
				c.SetNRGBA(x, y, fill)
			}
		}
	}
}

func helmet() canvas {
	file, err := os.Open("tools/icons/helmet.png")
	check(err)
	defer file.Close()
	src, err := png.Decode(file)
	check(err)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	side := max(w, h)
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	draw.Draw(dst, src.Bounds().Add(image.Pt((side-w)/2, (side-h)/2)), src, image.Point{}, draw.Src)
	return canvas{dst}
}

func fortress(c canvas) {
	f := c.facet
	f(0x0b1936, 1, 13, 17, 13, 17, 3, 47, 3, 47, 13, 63, 13, 63, 32, 59, 36, 62, 56, 32, 63, 2, 56, 5, 36, 1, 32)
	f(0x4275c4, 20, 6, 44, 6, 44, 54, 32, 60, 20, 54)
	f(0xa6ecff, 20, 6, 26, 6, 26, 12, 29, 12, 29, 6, 35, 6, 35, 12, 38, 12, 38, 6, 44, 6, 44, 18, 20, 18)
	f(0x142956, 20, 18, 44, 18, 44, 21, 20, 21)
	f(0x71eeff, 32, 22, 37, 28, 32, 34, 27, 28)
	f(0xefffff, 32, 22, 32, 34, 27, 28)
	for _, x := range []int{4, 44} {
		f(0x214787, x, 16, x+16, 16, x+16, 56, x, 53, x+3, 33, x, 30)
		f(0x6bbff4, x+4, 33, x+10, 33, x+10, 54, x, 53)
		f(0xccf7ff, x, 16, x+5, 16, x+5, 22, x+11, 22, x+11, 16, x+16, 16, x+16, 29, x, 29)
		f(0x183365, x, 29, x+16, 29, x+16, 33, x+4, 33)
		f(0x0b1936, x+6, 38, x+9, 36, x+12, 38, x+12, 46, x+6, 46)
	}
	f(0x97eaff, 19, 56, 19, 42, 24, 36, 32, 33, 40, 36, 45, 42, 45, 56)
	f(0x0b1936, 23, 59, 23, 44, 27, 40, 32, 38, 37, 40, 41, 44, 41, 59)
	for _, x := range []int{27, 34} {
		f(0x368fca, x, 43, x+3, 43, x+3, 56, x, 56)
	}
	f(0x50eafa, 24, 47, 40, 47, 40, 50, 24, 50)
}

func (c canvas) scaled(n int) []byte {
	side := c.Rect.Dx()
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b, a, count int
			for j := y * side / n; j < (y+1)*side/n; j++ {
				for i := x * side / n; i < (x+1)*side/n; i++ {
					p := c.NRGBAAt(i, j)
					count++
					r += int(p.R) * int(p.A)
					g += int(p.G) * int(p.A)
					b += int(p.B) * int(p.A)
					a += int(p.A)
				}
			}
			if a > 0 {
				dst.SetNRGBA(x, y, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / count)})
			}
		}
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, dst))
	return buf.Bytes()
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func write(buf *bytes.Buffer, values ...any) {
	for _, v := range values {
		check(binary.Write(buf, binary.LittleEndian, v))
	}
}

// Win32 .res records have a 32-byte ordinal header and DWORD alignment.
func resource(buf *bytes.Buffer, kind, id uint16, data []byte) {
	write(buf, uint32(len(data)), uint32(32), []uint16{0xffff, kind, 0xffff, id}, [4]uint32{})
	buf.Write(data)
	for buf.Len()%4 != 0 {
		buf.WriteByte(0)
	}
}

func build(name string, c canvas) {
	dir := filepath.Join("cmd", name)
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	var res, group bytes.Buffer
	resource(&res, 0, 0, nil)
	write(&group, []uint16{0, 1, uint16(len(sizes))})
	for i, n := range sizes {
		data := c.scaled(n)
		if n == 256 {
			check(os.WriteFile(filepath.Join(dir, "icon.png"), data, 0644))
		}
		id := uint16(i + 1)
		resource(&res, 3, id, data)
		write(&group, []byte{byte(n), byte(n), 0, 0}, uint16(1), uint16(32), uint32(len(data)), id)
	}
	resource(&res, 14, 1, group.Bytes())
	temp, err := os.CreateTemp("", "dungeonforge-*.res")
	check(err)
	defer os.Remove(temp.Name())
	_, err = temp.Write(res.Bytes())
	check(err)
	check(temp.Close())
	tool := filepath.Join(os.Getenv("WINDIR"), "Microsoft.NET", "Framework64", "v4.0.30319", "cvtres.exe")
	object := filepath.Join(dir, "icon_windows_amd64.syso")
	out, err := exec.Command(tool, "/NOLOGO", "/MACHINE:X64", "/OUT:"+object, temp.Name()).CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("%v: %s", err, out))
	}
	// Go 1.22 rejects the absolute compiler ID from .NET cvtres. Mark this
	// metadata symbol as debug-only without renumbering resource relocations.
	data, err := os.ReadFile(object)
	check(err)
	offset := binary.LittleEndian.Uint32(data[8:])
	if string(data[offset:offset+8]) == "@comp.id" {
		binary.LittleEndian.PutUint16(data[offset+12:], 0xfffe)
		check(os.WriteFile(object, data, 0644))
	}
}

func main() {
	build("client", helmet())
	if len(os.Args) == 1 {
		c := canvas{image.NewNRGBA(image.Rect(0, 0, 1024, 1024))}
		fortress(c)
		build("server", c)
	}
}
