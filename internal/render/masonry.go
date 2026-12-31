package render

import (
	d "dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type masonry struct {
	from, to d.Region
	axis     [3]float32
}

func roomStone(region d.Region) masonry { return masonry{from: region, to: region} }

// Room bounds include the threshold at each end of a passage. Match its
// wall even when viewed from the corridor, then leave the gate leaves,
// boss trim and other props in their own materials.
func (m roomMask) withRoomStone(floor *d.Dungeon, at protocol.Vec2, draw func()) {
	if m.material >= 0 {
		if room := floor.Room(floor.FindRoom(at)); room != nil && room.Region != 0 {
			m.stone(roomStone(room.Region))
			defer m.stone(masonry{})
		}
	}
	draw()
}

// The ramp runs along the passage axis, even when the transverse coordinates
// shear. The graph traversal order need not match the order of the rectangles.
func passageStone(floor *d.Dungeon, i int) masonry {
	for _, e := range floor.Transitions {
		if e.Corridor != i {
			continue
		}
		a, b := floor.Room(e.From), floor.Room(e.To)
		if a == nil || b == nil {
			break
		}
		box := floor.Corridors[i]
		m := masonry{from: a.Region, to: b.Region}
		u, v := a.Bounds.Center(), b.Bounds.Center()
		var reverse bool
		if floor.Horizontal(box) {
			k := 1 / (box.Max.X - box.Min.X)
			m.axis = [3]float32{k, 0, -box.Min.X * k}
			reverse = u.X > v.X
		} else {
			k := 1 / (box.Max.Y - box.Min.Y)
			m.axis = [3]float32{0, k, -box.Min.Y * k}
			reverse = u.Y > v.Y
		}
		if reverse {
			m.from, m.to = m.to, m.from
		}
		return m
	}
	return masonry{}
}

func (m roomMask) stone(style masonry) {
	if m.material < 0 {
		return
	}
	rl.SetShaderValue(m.shader, m.material, []float32{float32(style.from), float32(style.to)}, rl.ShaderUniformVec2)
	if style.from != style.to {
		rl.SetShaderValue(m.shader, m.ramp, style.axis[:], rl.ShaderUniformVec3)
	}
}

const masonryGLSL = `
uniform vec2 stoneRegions;
uniform vec3 stoneRamp;

float edgeLine(float d, float size, float aa) {
    return 1.0-smoothstep(size, size+aa, abs(d));
}
vec3 stoneSurface(vec3 base, vec2 uv, float kind, float aa, bool wall) {
    if (kind < 0.5) return base;
    float x=uv.x, y=uv.y;
    if (kind < 1.5) {
        // Warm fired brick courses, offset by half a brick on alternating rows.
        vec2 st = uv*vec2(.65,wall ? 2.4 : 1.25);
        st.x += mod(floor(st.y),2.0)*.5;
        vec2 grout = abs(fract(st)-.5);
        float mortar = smoothstep(.47-aa*.33,.49,max(grout.x,grout.y));
        float block = fract(dot(floor(st),vec2(.34,.71)));
        return base * vec3(1.,.865,.73) * (.93+.19*block-.34*mortar);
    }
    if (kind < 2.5) {
        // Split shale, bone-coloured veins and small moss colonies.
        float seam=y+.14*sin(x*3.1+y)+.047*sin(12.*x+7.*y);
        float vein=edgeLine(fract(seam*.67)-.5,.008,aa*.42);
        float growth=smoothstep(.88,1.82,sin(2.1*x+sin(y*4.))+cos(2.7*y-.52*x));
        return base*mix(vec3(.81,.87,.71),vec3(.47,.73,.44),growth)*
            (1.+.085*sin(seam*20.)) + vein*vec3(.074,.068,.046);
    }
    if (kind < 3.5) {
        // Blue glazed tiles with pale grouting and mineral tide lines.
        vec2 tile=uv*1.52;
        vec2 f=abs(fract(tile)-.5);
        float grout=smoothstep(.45-aa*.25,.49,max(f.x,f.y));
        float glaze=fract(dot(floor(tile),vec2(.37,.73)));
        float wave=sin(7.*y+2.*sin(3.*x+y)+sin(4.7*y-x));
        return base*vec3(.49,.89,1.)*(.86+.25*glaze+.08*wave)+vec3(.027,.047,.05)*grout;
    }
    // Diamond marble, fine veins and inset brass corner studs.
    vec2 st = vec2(x+y,y-x)*.49;
    vec2 f = abs(fract(st)-.5);
    float dark = mod(floor(st.x)+floor(st.y),2.);
    float edge = smoothstep(.474-aa*.24,.5,max(f.x,f.y));
    float brass = smoothstep(.87,.94,f.x+f.y);
    float veins = edgeLine(sin(4.*x+3.*y+sin(y*5.)+.3*sin(7.*x)),.018,aa);
    return base*mix(vec3(.97,.83,1.12),vec3(.69,.52,.9),dark)*(1.-.39*edge+.16*veins)
        + brass*vec3(.23,.15,.043);
}
vec3 regionalStone(vec3 base, vec3 norm) {
    if (stoneRegions==vec2(0.)) return base;
    vec3 n=abs(norm);
    bool wall=n.y<.55;
    vec2 uv=wall ? (n.x>n.z ? fragWorldPosition.zy : fragWorldPosition.xy) : fragWorldPosition.xz;
    float aa=clamp(length(fwidth(uv)),.003,.16);
    vec3 a=stoneSurface(base,uv,stoneRegions.x,aa,wall);
    if (stoneRegions.x==stoneRegions.y) return a;
    float t=smoothstep(.05,.95,dot(vec3(fragWorldPosition.xz,1.),stoneRamp));
    return mix(a,stoneSurface(base,uv,stoneRegions.y,aa,wall),t);
}
`
