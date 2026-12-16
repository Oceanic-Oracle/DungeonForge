package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Equipment is centred on the animated grip. The two animation sets
// have different local axes, corrected by socketMatrix at draw time.
func (o costume) regalia() rl.Mesh {
	var b sculpture
	switch {
	case o.heavy:
		b.rod(rawhide, v3(0, -.214, 0), v3(0, .141, 0), .026, .028, 8)
		b.rod(o.trim, v3(0, -.269, 0), v3(0, -.194, 0), .033, .056, 6)
		for _, s := range []float32{-1, 1} {
			b.rod(o.trim, v3(0, .113, 0), v3(.204*s, .167, 0), .049, .021, 7)
			b.rod(steel, v3(.178*s, .161, 0), v3(.213*s, .23, 0), .03, 0, 6)
		}
		for _, s := range []float32{-1, 1} {
			for _, f := range []float32{-1, 1} {
				c := uint32(steel)
				if s*f > 0 {
					c = brightEdge
				}
				b.sheet(c, v3(0, .147, f*.03), v3(.069*s, .147, 0), v3(.041*s, .948, 0), v3(0, .948, f*.02))
				b.sheet(c, v3(0, .948, f*.02), v3(.041*s, .948, 0), v3(0, 1.139, 0), v3(0, 1.139, 0))
				b.rod(brightEdge, v3(.069*s, .147, 0), v3(.041*s, .948, 0), .006, .003, 4)
			}
		}
		b.rod(o.trim, v3(0, .132, 0), v3(0, .26, 0), .055, 0, 5)
	case o.priest:
		b.rod(rawhide, v3(0, -.966, 0), v3(0, .702, 0), .031, .034, 9)
		for _, y := range []float32{-.96, -.164, .147, .56, .655} {
			b.rod(o.trim, v3(0, y, 0), v3(0, y+.067, 0), .045, .04, 8)
		}
		c := uint32(0xff9a34)
		if o.dead {
			c = 0xff420b
		}
		b.rod(c, v3(0, .678, 0), v3(0, crystalHeight, 0), .01, .058, 6)
		b.rod(c, v3(0, crystalHeight, 0), v3(0, .919, 0), .058, 0, 6)
		for i := 0; i < 6; i++ {
			u := radial(float64(i) * math.Pi / 3)
			p := v3(.144*u.X, .829, .144*u.Z)
			b.rod(o.trim, v3(0, .571, 0), p, .029, .023, 6)
			b.rod(o.trim, p, v3(.089*u.X, 1.012, .089*u.Z), .025, 0, 6)
		}
	case o.dead:
		b.box(rawhide, v3(0, .109, 0), .095, .824, .087)
		b.box(steel, v3(0, .182, .042), .058, .699, .034)
		for _, s := range []float32{-1, 1} {
			b.rod(steel, v3(0, .409, 0), v3(.298*s, .36, 0), .044, .031, 7)
			b.rod(o.trim, v3(.298*s, .36, 0), v3(.464*s, .224, 0), .031, .015, 7)
			b.rod(ash, v3(.464*s, .224, 0), v3(0, -.048, 0), .008, .008, 5)
		}
	default:
		for _, s := range []float32{-1, 1} {
			p := point3{}
			for i := 1; i <= 9; i++ {
				t := float32(i) / 9
				next := bowLimb(s, t)
				c := uint32(rawhide)
				if i == 2 || i == 8 {
					c = o.trim
				}
				b.rod(c, p, next, .032-.015*t, .031-.015*t, 7)
				p = next
			}
		}
	}
	return b.upload()
}

func kiteShield() rl.Mesh {
	var b sculpture
	edge := []point3{v3(-.288, .314, 0), v3(0, .408, .055), v3(.288, .314, 0), v3(.267, -.066, 0), v3(0, -.512, .04), v3(-.267, -.066, 0)}
	for j, p := range edge {
		q := edge[(j+1)%len(edge)]
		c := uint32(0x342523)
		if j%2 == 0 {
			c = slate
		}
		b.sheet(c, p, q, v3(0, 0, .115), v3(0, 0, .115))
		b.rod(bronze, p, q, .024, .024, 7)
		b.rod(steel, p, v3(0, 0, .115), .012, .012, 6)
	}
	b.rod(bronze, v3(0, 0, .09), v3(0, 0, .199), .105, .015, 9)
	return b.upload()
}

func socketMatrix(t rl.Transform, axis rl.Vector3, angle float32) rl.Matrix {
	mat := rl.MatrixMultiply(rl.MatrixRotate(axis, angle), rl.MatrixTranspose(rl.QuaternionToMatrix(t.Rotation)))
	return rl.MatrixMultiply(mat, rl.MatrixTranslate(t.Translation.X, t.Translation.Y, t.Translation.Z))
}
