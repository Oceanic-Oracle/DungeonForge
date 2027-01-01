package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// The first two lights are floor seals. The other slots share a bounded
// pool for moving fire. Keep the existing storm and shadow passes intact.
const localLightGLSL = `
uniform vec4 glowSource[12];
uniform vec4 glowTint[12];
uniform vec4 sealReach[32];
uniform int glowCount;
vec3 localLight(vec3 world,vec3 base){
 vec3 result=vec3(0.);
 for(int i=0;i<glowCount;i++){
   vec4 src=glowSource[i];
   vec3 delta=world-src.xyz;
   float d2=dot(delta.xz,delta.xz);
   if(d2>=src.w*src.w) continue;
   float f;
   if(glowTint[i].a>0.){
     int k=int(floor(atan(delta.z,delta.x)*10.185916+.5+64.))%64;
     float reach=sealReach[16*i+k/4][k%4];
     if(d2>reach*reach)continue;
     f=(1.-.4*d2/(src.w*src.w))*max(0.,1.-abs(delta.y)*.32);
   }else{
     f=max(0.,1.-length(delta)/src.w);
     f*=f;
   }
   result+=glowTint[i].rgb*f;
 }
 return min(result,vec3(1.65))*(base+.085);
}
`

func compass(i int) p.Vec2 {
	a := float64(i) * math.Pi / 32
	return p.Vec2{X: float32(math.Cos(a)), Y: float32(math.Sin(a))}
}
func sealLimit(d *dungeon.Dungeon, c, dir p.Vec2, r float32) float32 {
	if d.LineClear(c, c.Add(dir.Mul(r))) {
		return r
	}
	lo := float32(0)
	for range 7 {
		mid := (lo + r) / 2
		if d.LineClear(c, c.Add(dir.Mul(mid))) {
			lo = mid
		} else {
			r = mid
		}
	}
	return lo
}

type lights struct {
	src, tint [48]float32
	reach     [128]float32
	n         int
}

func (l *lights) add(q p.Vec2, y, r float32, col point3, seal bool) {
	if !seal {
		for j := 0; j < l.n; j++ {
			i := j * 4
			if l.tint[i+3] == 0 && q.Distance(p.Vec2{X: l.src[i], Y: l.src[i+2]}) < 1.35 {
				l.tint[i] = max(l.tint[i], col.X)
				l.tint[i+1] = max(l.tint[i+1], col.Y)
				l.tint[i+2] = max(l.tint[i+2], col.Z)
				return
			}
		}
	}
	if l.n >= 12 {
		return
	}
	i := 4 * l.n
	l.n++
	l.src[i], l.src[i+1], l.src[i+2], l.src[i+3] = q.X, y, q.Y, r
	l.tint[i], l.tint[i+1], l.tint[i+2] = col.X, col.Y, col.Z
	if seal {
		l.tint[i+3] = 1
	}
}
func (r *Renderer) lightScene(s p.Snapshot) {
	var l lights
	t := frameTime(s)
	shader := r.geometry.shader
	if r.stylized != nil {
		shader = r.stylized.shader
	}
	for _, a := range s.Areas {
		if l.n >= 2 {
			break
		}
		var col point3
		age := t - float32(a.CastTick)/p.TickRate
		if age < 0 || t >= a.Until {
			continue
		}
		switch a.Skill {
		case p.Wave:
			col = rl.Vector3Scale(v3(1.48, 1.15, .66), max(0, 1-age/.19))
		case p.Sanctuary:
			col = rl.Vector3Scale(v3(.29, .44, .49), min(1, (a.Until-t)*2)*(.72+.42*max(0, 1-5*(age-float32(math.Floor(float64(age)))))))
		default:
			continue
		}
		if col.X == 0 {
			continue
		}
		for j := range 64 {
			l.reach[64*l.n+j] = sealLimit(r.dungeon, a.Center, compass(j), a.Radius)
		}
		l.add(a.Center, .55, a.Radius, col, true)
	}
	if l.n > 0 {
		rl.SetShaderValueV(shader, rl.GetShaderLocation(shader, "sealReach[0]"), l.reach[:], rl.ShaderUniformVec4, 32)
	}
	fire := func(q p.Vec2, y, radius, scale float32, c point3) {
		if q.Distance(p.Vec2{X: r.cameraTarget.X, Y: r.cameraTarget.Z}) < 17 && scale > 0 {
			l.add(q, y, radius, rl.Vector3Scale(c, scale), false)
		}
	}
	// A small warm light illuminates the actual remains material during
	// CorpseBlast. Unlike a floor glyph it changes only visible surfaces.
	// Avoid leaking a light source from an unseen/occluded corpse.
	viewer := p.Vec2{X: r.cameraTarget.X, Y: r.cameraTarget.Z}
	for _, e := range s.Enemies {
		if c, ok := corpseBlastTarget(s, e, swarmTime(s)); ok && r.dungeon.Lit(c.Position) && r.dungeon.LineClear(viewer, c.Position) {
			u := lichFraction(swarmTime(s), e.PhaseTick, e.ImpactTick)
			fire(c.Position, .22, 1.15, .55+.60*u, v3(1.65, .72, .24))
		}
	}
	if s.Curse.Open {
		fire(s.Curse.Position, 1, 4.6, .88+.09*float32(math.Sin(float64(t)*2)), v3(1.45, .05, .16))
	}
	// One broad light per strip avoids a chain of bright discs and a
	// full-screen lighting loop for every sample of the path.
	for i, a := range s.TraitAreas {
		if a.Kind != p.BurningTrail || !a.Active || float32(a.Until)/p.TickRate <= t {
			continue
		}
		if i > 0 && s.TraitAreas[i-1].Source == a.Source && s.TraitAreas[i-1].Kind == a.Kind && s.TraitAreas[i-1].Active {
			continue
		}
		end := a.Position
		for _, next := range s.TraitAreas[i+1:] {
			if next.Kind != a.Kind || next.Source != a.Source || !next.Active {
				break
			}
			end = next.Position
		}
		fire(a.Position.Add(end).Mul(.5), .55, 2.4+.5*a.Position.Distance(end), .65, v3(1.4, .28, .045))
	}
	for _, a := range s.Areas {
		if a.Skill == p.PowerShot && !motion.reduced {
			fire(a.Center, .85, 2.8, swingEase((a.Until-t-.1)/.25), v3(.18, 1.2, .72))
		}
		if a.Skill == p.Dash && len(a.Path) > 1 {
			start, end := a.Path[0], a.Path[len(a.Path)-1]
			fire(start.Add(end).Mul(.5), .55, 2.4+.45*start.Distance(end), min(1, (a.Until-t)*4), v3(1.05, .72, .24))
		}
	}
	for _, shot := range s.Projectiles {
		if shot.Kind == p.PowerArrow && !motion.reduced {
			fire(shot.Position, shot.Height, 2, .8, v3(.11, 1, .64))
		}
		if shot.Kind == p.FireBolt {
			fire(shot.Position, shot.Height, 2.25, 1, v3(1.7, .78, .22))
		}
	}
	for _, pulse := range s.LightPulses {
		if pulse.Skill == p.HolyFire {
			fire(pulse.Center, .94, 3.2, max(0, 1-4*(t-float32(pulse.Tick)/p.TickRate)), v3(2, .97, .45))
		}
	}
	for _, e := range s.Enemies {
		if !e.Dead && e.Trait == p.BurningTrail {
			fire(e.Position, 1.25, 2.35, .86*firePower(t, float32(e.ID%799)), v3(1.1, .33, .06))
		} else if !e.Dead && e.BurnUntil > t {
			fire(e.Position, 1, 2.2, min(1, (e.BurnUntil-t)*3)*firePower(t, float32(e.ID%799)), v3(1.25, .42, .09))
		}
	}
	if r.stylized == nil {
		for _, h := range s.Players {
			if !h.Dead && h.AvatarUntil > t {
				fire(h.Position, 1.35, 3.8, armorHeat(h, t)*firePower(t, 0), v3(1.7, .58, .13))
			}
		}
		for i, a := range r.dungeon.Props {
			if a.Kind == dungeon.Brazier && r.dungeon.Lit(a.Position) {
				fire(a.Position, voxelFuel+.2, 5, firePower(t, float32(i)*1.71), v3(2.2, 1, .35))
			}
		}
	}
	rl.SetShaderValue(shader, rl.GetShaderLocation(shader, "glowCount"), []float32{math.Float32frombits(uint32(l.n))}, rl.ShaderUniformInt)
	if l.n > 0 {
		rl.SetShaderValueV(shader, rl.GetShaderLocation(shader, "glowSource[0]"), l.src[:], rl.ShaderUniformVec4, int32(l.n))
		rl.SetShaderValueV(shader, rl.GetShaderLocation(shader, "glowTint[0]"), l.tint[:], rl.ShaderUniformVec4, int32(l.n))
	}
}
