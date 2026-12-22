package render

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"hash/fnv"
	"math/rand/v2"
)

type fragment struct {
	at        p.Vec2
	yaw, size float32
	part      int
}
type battleScene struct {
	parts  []fragment
	stains []float32
}

// A single, immutable local stream covers all approaches, even hidden ones.
// No dependence on discovery order, time, combat RNG or renderer settings.
func planBattle(world *d.Dungeon, seed int64, h p.Threshold) battleScene {
	hash := fnv.New64a()
	hash.Write([]byte(h.Room))
	rng := rand.New(rand.NewPCG(uint64(seed), hash.Sum64()))
	f := rng.Float32
	var scene battleScene
	b := world.Room(h.Room).Bounds
	stain := func(v p.Vec2, width, yaw float32) {
		if h.Blood && len(scene.stains) < 4*32 {
			scene.stains = append(scene.stains, v.X, v.Y, width, yaw)
		}
	}
	add := func(v p.Vec2, yaw float32, part int) {
		scene.parts = append(scene.parts, fragment{v, yaw, .78 + .47*f(), part})
	}
	for _, e := range world.Neighbors(h.Room) {
		g := world.Opening(e)
		side := float32(1)
		if rng.IntN(2) == 0 {
			side = -1
		}
		u := g.Inward.Perp().Mul(side)
		v := g.Position.Add(u.Mul((.15 + .65*f()) * g.Width * .5)).Add(g.Inward.Mul(.78 + .36*f()))
		for i, count := 0, rng.IntN(2)+int(h.Bones); i < count; i++ {
			part := 0
			if i == 0 && rng.IntN(5) < int(h.Bones)-1 {
				part = 1
			}
			add(v.Add(g.Inward.Mul(.28*float32(i))).Add(u.Mul(f()-.5)), 6.28*f(), part)
		}
		stain(v, .52+.36*f(), 6.28*f())
		stain(v.Add(g.Inward.Mul(1.05)), .38, 6.28*f())
	}
	n := 2 + int(h.Bones)*2 + rng.IntN(5)
	for i := 0; i < n; i++ {
		v := p.Vec2{X: b.Min.X + 1.6 + f()*(b.Max.X-b.Min.X-3.2), Y: b.Min.Y + 1.6 + f()*(b.Max.Y-b.Min.Y-3.2)}
		yaw := 6.28 * f()
		axis := radial(float64(yaw))
		dir := p.Vec2{X: axis.X, Y: axis.Z}
		corpse := rng.IntN(10) < int(h.Bones)*2
		if corpse {
			add(v, -yaw, 2)
			if rng.IntN(4) > 0 {
				add(v.Add(dir.Mul(.75)), -yaw, 1)
			}
			for _, side := range []float32{-1, 1} {
				if rng.IntN(4) != 0 {
					add(v.Add(dir.Perp().Mul(side*(.4+f()*.22))), -yaw+side*f()*1.7, 0)
				}
				if rng.IntN(4) != 0 {
					add(v.Sub(dir.Mul(.76+f()*.23)).Add(dir.Perp().Mul(side*.19)), -yaw+side*f()*.7, 0)
				}
			}
		} else {
			for j, count := 0, 1+rng.IntN(4); j < count; j++ {
				add(v.Add(dir.Mul(.39*float32(j))), 6.28*f(), rng.IntN(7)/6)
			}
		}
		stain(v, .65+f()*.67, yaw)
		if i%3 == 0 {
			for j := 1; j <= 4; j++ {
				stain(v.Add(dir.Mul(float32(j)*.68)), .57-.06*float32(j), yaw)
			}
		}
	}
	return scene
}

func makeRemains(voxel bool) [3]rl.Mesh {
	var bone, skull, ribs sculpture
	sides := 8
	if voxel {
		sides = 4
	}
	const ivory = 0xc6b18a
	const soil = 0x66503c
	bone.rod(ivory, v3(0, .067, -.31), v3(0, .07, .31), .047, .063, sides)
	for _, k := range []float32{-1, 1} {
		bone.rod(soil, v3(0, .07, k*.25), v3(0, .07, k*.29), .058, .078, sides)
		for _, x := range []float32{-.046, .046} {
			bone.rod(0xe1cba4, v3(x, .08, k*.28), v3(x, .08, k*.37), .066, .082, sides)
		}
	}
	skull.loft(ivory, v3(0, 0, 0), sides, section{0, .13, .12, 0}, section{.16, .245, .23, 0}, section{.33, .206, .19, 0}, section{.4, .11, .115, 0})
	skull.box(soil, v3(0, .21, .19), .27, .13, .14)
	for i := -2; i <= 2; i++ {
		skull.box(0xdac6a0, v3(float32(i)*.047, .289, .24), .038, .07, .065)
	}
	for _, k := range []float32{-1, 1} {
		skull.rod(0x30231c, v3(k*.091, .32, .073), v3(k*.091, .39, .09), .093, .068, sides)
	}
	skull.rod(soil, v3(0, .31, .16), v3(0, .36, .18), .046, .028, 5)
	for i := 0; i < 8; i++ {
		z := float32(i)*.12 - .43
		ribs.box(0x957958, v3(0, .066, z), .14, .13, .105)
		if i == 0 || i == 7 {
			continue
		}
		for _, k := range []float32{-1, 1} {
			x := (.36 - .012*float32(i)) * k
			a, b, c := v3(0, .08, z), v3(x, .15, z+.035), v3(x*.74, .31, z+.06)
			ribs.rod(ivory, a, b, .043, .039, sides)
			ribs.rod(ivory, b, c, .039, .037, sides)
			if k > 0 || i < 4 {
				ribs.rod(0xdec89e, c, v3(k*.048, .36, z+.048), .037, .024, sides)
			}
		}
	}
	return [3]rl.Mesh{bone.upload(), skull.upload(), ribs.upload()}
}

func (r *Renderer) prepareScenes(s p.Snapshot) {
	for _, h := range s.Scenery {
		room := r.dungeon.Room(h.Room)
		if room == nil {
			continue
		}
		if _, ok := r.scenes[room.Bounds]; !ok {
			r.scenes[room.Bounds] = planBattle(r.dungeon, r.Run.Seed, h)
		}
	}
	if r.stylized != nil {
		r.stylized.scenes = r.scenes
	}
}
func (r *Renderer) drawRemains(s p.Snapshot, eye p.Vec2) {
	kit := r.remains[0]
	mask := r.geometry.mask
	if r.stylized != nil {
		kit = r.remains[1]
		mask = r.stylized.mask
	}
	for _, h := range s.Scenery {
		room := r.dungeon.Room(h.Room)
		if room == nil || room.Bounds.Center().Distance(eye) > 38 {
			continue
		}
		if !room.Visited {
			segments := r.exploration.thresholds[h.Room]
			if len(segments) == 0 {
				continue
			}
			mask.set(segments)
		}
		for _, part := range r.scenes[room.Bounds].parts {
			if room.Role == d.RoleAltar && part.at.Distance(room.Bounds.Center()) < altarRadius+.8 {
				continue
			}
			if part.at.Distance(eye) > 22 {
				continue
			}
			pos := worldPosition(part.at, 0)
			scale := part.size
			tr := modelTransform(pos, v3(scale, scale, scale), part.yaw)
			if r.stylized != nil {
				if room.Visited {
					r.stylized.contact(pos, .23+.14*float32(part.part), .55, part.yaw, 192)
				}
				r.stylized.drawSculpture(kit[part.part], tr, rl.White)
			} else {
				mat := r.geometry.material
				mat.GetMap(rl.MapDiffuse).Color = rl.White
				rl.DrawMesh(kit[part.part], mat, tr)
			}
		}
		if !room.Visited {
			mask.set(nil)
		}
	}
}

func stainedFloor(shader rl.Shader, stains []float32, draw func()) {
	if len(stains) == 0 {
		draw()
		return
	}
	count := rl.GetShaderLocation(shader, "stainCount")
	rl.SetShaderValueV(shader, rl.GetShaderLocation(shader, "stains[0]"), stains, rl.ShaderUniformVec4, int32(len(stains)/4))
	rl.SetShaderValue(shader, count, []float32{float32(len(stains) / 4)}, rl.ShaderUniformFloat)
	draw()
	rl.SetShaderValue(shader, count, []float32{0}, rl.ShaderUniformFloat)
}

// Analytic stone-space textures. The same mask modulates the actual
// flagstones, bevels and recessed mortar before lighting.
const stainGLSL = `
uniform float stainCount;
uniform vec4 stains[32];
float grit(vec2 p){
 vec3 a=fract(vec3(p.xyx)*vec3(.113,.137,.109));
 a+=dot(a,a.yzx+19.71);
 return fract((a.x+a.y)*a.z);
}
vec3 stained(vec3 stone){
 if(stainCount<.5)return stone;
 vec2 p=fragWorldPosition.xz;
 float edge=grit(floor(p*9.0))*.29+grit(floor(p*27.0))*.18;
 float mask=0.;
 for(int i=0;i<int(stainCount);++i){
 vec4 s=stains[i];
 vec2 q=(p-s.xy)/s.z;
 if(dot(q,q)>3.)continue;
 vec2 u=vec2(cos(s.w),-sin(s.w));
 vec2 v=vec2(dot(q,u),dot(q,vec2(-u.y,u.x)));
 float drag=s.z<.57?3.5:1.55;
 float r=length(v*vec2(drag,1.));
 float pool=1.-smoothstep(.48,1.16,r+edge-.27);
 vec2 cell=floor(p*12.);
 float drop=grit(cell);
 float spray=step(.88,drop)*(1.-smoothstep(.22,.39,length(fract(p*12.)-.5)))*(1.-smoothstep(.7,1.65,length(q)));
 mask=max(mask,max(pool,spray));
 }
 float wet=clamp(mask*(.97-edge*.56+max(-fragWorldPosition.y,0.)*4.),0.,1.);
 return mix(stone,stone*vec3(.69,.055,.039)+vec3(.09,.002,.001),wet);
}
`
