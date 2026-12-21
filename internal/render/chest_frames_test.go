package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
)

// Drive the same animated hinge and panel as the live client. Use a fixed
// animation clock for capture so slower GPUs don't skip intermediate poses.
func recordChest(t *testing.T, r *Renderer, dir string, before, win, offer, claimed p.Snapshot) {
	var film gif.GIF
	palette, lut := captureColors()
	frame := func(s p.Snapshot, show bool, delay int) {
		r.UpdateCamera(s, 1, .05)
		r.Draw(s, 1, s.Players[0].Position, nil, func() {
			if show {
				r.DrawChest(s.Players[0], func(p.Action) {})
			}
			rl.DrawRenderBatchActive()
			im := rl.LoadImageFromScreen()
			defer rl.UnloadImage(im)
			dst := image.NewPaletted(image.Rect(0, 0, int(im.Width), int(im.Height)), palette)
			for i, c := range rl.LoadImageColors(im) {
				dst.Pix[i] = lut[int(c.R>>3)<<10|int(c.G>>3)<<5|int(c.B>>3)]
			}
			film.Image = append(film.Image, dst)
			film.Delay = append(film.Delay, delay)
		}, "")
	}
	now := 1.0
	r.cameraInitialized = false
	r.chest = chestArt{base: r.chest.base, lid: r.chest.lid}
	r.chest.clock = func() float64 { return now }
	defer func() { r.chest.clock = nil }()
	for i := 0; i < 100; i++ {
		now = 1 + float64(i)*.05
		s := before
		switch {
		case i >= 85:
			s = claimed
		case i >= 21:
			s = offer
		case i >= 10:
			s = win
			s.Players = []p.PlayerState{win.Players[0]}
			delta := offer.Players[0].Position.Sub(win.Players[0].Position)
			s.Players[0].Position = s.Players[0].Position.Add(delta.Mul(float32(i-10) / 11))
			s.Players[0].Velocity = delta.Mul(1 / .55)
		}
		r.ChestOpen(s, s.Players[0])
		switch i {
		case 25, 53:
			if !r.OpenChest(s.Players[0]) {
				t.Fatal("missing offer")
			}
		case 42:
			r.CloseChest()
		case 68:
			r.chest.slot = 1
		case 78:
			r.chest.pending = true
		}
		if r.LidRaised() != ((i >= 36 && i < 42) || (i >= 64 && i < 78)) {
			t.Fatalf("unexpected menu at frame %d", i)
		}
		frame(s, r.LidRaised(), 5)
	}
	file, err := os.Create(filepath.Join(dir, "chest-"+string(r.Mode())+".gif"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err = gif.EncodeAll(file, &film); err != nil {
		t.Fatal(err)
	}
}

// Extra dark neutral shades keep stone, timber and shadows distinct in GIFs.
func captureColors() (color.Palette, []uint8) {
	var palette color.Palette
	steps := []uint8{0, 32, 64, 112, 175, 255}
	for _, r := range steps {
		for _, g := range steps {
			for _, b := range steps {
				palette = append(palette, color.RGBA{r, g, b, 255})
			}
		}
	}
	for i := uint8(0); i < 117; i += 9 {
		palette = append(palette, color.RGBA{i, i, i, 255}, color.RGBA{i + 11, i + 4, i, 255}, color.RGBA{i, i + 6, i + 15, 255})
	}
	lut := make([]uint8, 32768)
	for i := range lut {
		lut[i] = uint8(palette.Index(color.RGBA{uint8(i>>10)*8 + 4, uint8(i>>5&31)*8 + 4, uint8(i&31)*8 + 4, 255}))
	}
	return palette, lut
}

func TestChestSlotHitAreas(t *testing.T) {
	for _, size := range [][2]int32{{800, 540}, {1280, 720}} {
		for _, height := range []int32{358, 458} {
			cx, y := size[0]/2, (size[1]-height)/2
			for i := 0; i < 3; i++ {
				x := cx - 321 + 216*int32(i)
				for _, point := range [][3]int32{{0, 128, int32(i)}, {209, 276, int32(i)}, {105, 122, int32(i)}, {210, 150, -1}, {105, 277, -1}, {105, height - 44, -1}} {
					if got := chestSlotAt(cx, y, rl.NewVector2(float32(x+point[0]), float32(y+point[1]))); got != int(point[2]) {
						t.Fatal(size, height, point, got)
					}
				}
			}
		}
	}
}
