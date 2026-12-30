package render

import (
	p "dungeonforge/internal/protocol"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type lichArrivalFX struct {
	shader                  rl.Shader
	orb, eye, bounds, phase int32
}

func (fx *lichArrivalFX) init() {
	shader := rl.LoadShaderFromMemory(brazierVertex, arrivalFragment)
	if !rl.IsShaderValid(shader) || shader.ID == rl.GetShaderIdDefault() {
		return // The unshaded spell mesh still covers all three stages.
	}
	fx.shader = shader
	fx.orb = rl.GetShaderLocation(shader, "orb")
	fx.eye = rl.GetShaderLocation(shader, "eyeTime")
	fx.bounds = rl.GetShaderLocation(shader, "bounds")
	fx.phase = rl.GetShaderLocation(shader, "phase")
}

// One transparent pass. The red channel selects the floor light, two
// heights of drifting vapor and the bounding quad of the analytic sphere.
func (fx *lichArrivalFX) draw(g *lichSpellMesh, room arrivalRoom, time float32) {
	bounds, u := room.room.Bounds, room.phase
	center := worldPosition(room.origin, lichArrivalSphereY)
	camera := g.camera.Position
	pull := easeKing((u - .09) / (lichArrivalGathered - .09))
	pressure := easeKing((u - lichArrivalGathered) / (lichArrivalBurst - lichArrivalGathered))
	burst := max(0, (u-lichArrivalBurst)/(1-lichArrivalBurst))
	radius, opacity := arrivalSphereRadius(u), arrivalSphereOpacity(u)
	rl.DrawRenderBatchActive()
	rl.SetShaderValue(fx.shader, fx.orb, []float32{center.X, center.Y, center.Z, radius}, rl.ShaderUniformVec4)
	rl.SetShaderValue(fx.shader, fx.eye, []float32{camera.X, camera.Y, camera.Z, time}, rl.ShaderUniformVec4)
	rl.SetShaderValue(fx.shader, fx.bounds, []float32{bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Max.Y}, rl.ShaderUniformVec4)
	rl.SetShaderValue(fx.shader, fx.phase, []float32{pull, opacity, pressure, burst}, rl.ShaderUniformVec4)

	rl.DisableDepthMask()
	rl.DisableBackfaceCulling()
	rl.BeginShaderMode(fx.shader)
	quad := func(a, b, c, d point3, tag uint32) {
		rl.DrawTriangle3D(a, b, c, rgb(tag))
		rl.DrawTriangle3D(a, c, d, rgb(tag))
	}
	layer := func(y, extent float32, tag uint32) {
		x0, x1 := max(bounds.Min.X, center.X-extent), min(bounds.Max.X, center.X+extent)
		z0, z1 := max(bounds.Min.Y, center.Z-extent), min(bounds.Max.Y, center.Z+extent)
		quad(v3(x0, y, z0), v3(x0, y, z1), v3(x1, y, z1), v3(x1, y, z0), tag)
	}
	// The floor catches the light first. The sphere and its brief flash
	// are drawn last, above both layers of smoke.
	if pull > 0 {
		layer(.055, 9, 0)
	}
	if pull < 1 || burst > 0 {
		extent := max(bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y)
		lift := pull
		if burst > 0 {
			extent = 2 + 10*burst*(2-burst)
			lift = 1 - burst
		}
		layer(.19+.62*lift, extent, 0x550000)
		layer(.8+.84*lift, extent, 0xaa0000)
	}
	if opacity > 0 || burst > 0 && burst < .32 {
		_, right, up := g.cameraAxes(center)
		r := radius * 2.35
		corner := func(x, y float32) point3 {
			return rl.Vector3Add(center, rl.Vector3Add(rl.Vector3Scale(right, x*r), rl.Vector3Scale(up, y*r)))
		}
		quad(corner(-1, -1), corner(1, -1), corner(1, 1), corner(-1, 1), 0xff0000)
	}
	rl.EndShaderMode()
	rl.EnableBackfaceCulling()
	rl.EnableDepthMask()
}

// Small lights follow independent spirals, then coast out with the smoke.
// Their short tails are sampled from the same clock even on a late join.
func (g *lichSpellMesh) arrivalSparks(room arrivalRoom, time float32) {
	seed := arrivalRoomSeed(room.room.ID)
	u := room.phase
	b := (u - lichArrivalBurst) / (1 - lichArrivalBurst)
	if b >= 1 {
		return
	}
	for i := 0; i < 96; i++ {
		h := func(n uint32) float32 { return arrivalHash(seed + uint32(i)*7919 + n*127) }
		var pos, tail point3
		var power float32
		if b > 0 {
			head := arrivalBurstCurrent(room.origin, i, seed, time, b, .84+.16*h(1))
			pos = head.center
			tail = arrivalBurstCurrent(room.origin, i, seed, time, max(0, b-.035), .84+.16*h(1)).center
			power = 3 * head.opacity
		} else {
			travel := func(t float32) point3 {
				pull := easeKing((t - .05 - .2*h(1)) / (.38 + .16*h(2)))
				angle := 6.283*h(3) + 3.6*pull + time*(.3+h(4)*.5)
				radius := mixKing(3+10*h(5), 1.53+h(6)*.8, pull)
				return lichOffset(room.origin, angle, radius, .35+1.25*h(7)+pull*(.93+.47*kingSin(angle*2)))
			}
			pos, tail = travel(u), travel(u-.007)
			power = (.35 + .65*easeKing(u/.5)) * (1 - easeKing((u-.7)/.06))
		}
		if !room.room.Bounds.Contains(p.Vec2{X: pos.X, Y: pos.Z}) {
			continue
		}
		power = min(1, power) * (.6 + .4*kingSin(6.28*h(8)+time*(4+4*h(9))))
		size := .024 + .036*h(10)
		g.glow(pos, size*3.6, size*3.6, .38*power, 0x9c5aff)
		g.glow(pos, size, size, power, 0xf5ebff)
		if rl.Vector3DistanceSqr(tail, pos) > .003 {
			g.stroke([]point3{tail, pos}, size*.54, power*.59, 0xcbbaff, false)
		}
	}
}

const arrivalFragment = `#version 330
in vec3 world;
flat in vec4 meta;
uniform mat4 mvp;
uniform vec4 orb, eyeTime, bounds;
uniform vec4 phase; // pull, sphere opacity, pressure, burst
out vec4 finalColor;
` + noiseFieldGLSL + `
mat2 spin(float a) {
    float c=cos(a), s=sin(a);
    return mat2(c,s,-s,c);
}

// Warp the coarse flow first so the fine strands turn with the cloud.
float vapor(vec3 p, float warp) {
    vec2 eddy=vec2(field(p),field(p+37.));
    p.xy+=warp*eddy;
    float fold=field(p*2.03);
    p.xy=mat2(.8,.6,-.6,.8)*(p.xy+.23*vec2(fold,-fold));
    float detail=field(p*4.18);
    return .5+.39*eddy.x+.49*fold+.32*detail+.19*field(p*8.46)+.085*field(p*17.1);
}

vec4 mist(vec2 q,float high) {
    float t=eyeTime.w, pull=phase.x, b=phase.w;
    float d=length(q);
    vec2 walls=min(world.xz-bounds.xy,bounds.zw-world.xz);
    float fade=smoothstep(.03,1.35,min(walls.x,walls.y));
    vec2 flow;
    float light;
    if(b>0.) {
        float reach=1.2+(7.6+1.2*high)*b*(2.-b);
        float f=d/reach;
        if(f>1.18) discard;
        flow=spin(-.76*b+.65*f)*q/(.25+reach*.08);
        float edge=f+.38*field(vec3(flow,.4*t+high*8.));
        fade*=smoothstep(.12,.6,edge)*(1.-smoothstep(.69,1.15,edge));
        fade*=smoothstep(0.,.07,b)*(1.-smoothstep(.17,1.,b));
        light=1.-b;
    } else {
        float scale=1.-.91*pull;
        float reach=scale*(.78*length(bounds.zw-bounds.xy));
        float f=d/reach;
        if(f>1.) discard;
        fade*=(1.-smoothstep(.56,1.,f))*(1.-smoothstep(.91,1.,pull));
        flow=spin(-pull*(.48+6.6/(1.+.49*d)+.32*high))*q/sqrt(scale);
        light=pull/(1.+.065*d*d);
    }
    vec3 p=vec3(flow*(.44+.13*high)+vec2(.21,-.16)*t,high*6.+t*.23);
    float n=vapor(p,.62+.42*pull);
    float density=smoothstep(.18,.84,n);
    vec3 color=mix(vec3(.045,.018,.12),vec3(.42,.23,.74),density);
    color+=vec3(.24,.38,.58)*(light+smoothstep(.61,.94,n))*(.4+.6*density);
    float alpha=(.09+.54*density)*fade*(.88+.34*light);
    return vec4(color,alpha);
}

// A rotating, broken gold seal suspended outside the rim. Use angular
// sectors for the lozenges so the pattern closes without a seam.
float seal(float r,float angle,float t) {
    float a=angle+t*.57;
    float sector=fract(a*1.909859+.5)-.5;
    float band=abs(r-1.42);
    float diamond=abs(band+.82*abs(sector)-.12);
    float ring=min(abs(r-1.36),abs(r-1.48));
    float notch=abs(fract((angle-.37*t)*15.278875+.5)-.5);
    return exp(-diamond*60.)+1.6*exp(-band*30.-abs(sector)*31.)
        +smoothstep(.11,.18,abs(sector))*(exp(-ring*68.)+.73*exp(-notch*10.-band*13.));
}

vec4 sphere(float flash) {
    vec3 ray=normalize(world-eyeTime.xyz);
    vec3 offset=eyeTime.xyz-orb.xyz;
    vec3 nearest=(offset-ray*dot(ray,offset))/orb.w;
    float r=length(nearest);
    if(r>2.25) discard;
    float t=eyeTime.w, pressure=phase.z, b=phase.w;
    vec3 eye=normalize(offset);
    vec3 side=normalize(cross(vec3(0.,1.,0.),eye));
    vec2 xy=vec2(dot(side,nearest),dot(cross(eye,side),nearest));
    float angle=atan(xy.y,xy.x+.00001);
    float radius=1.+.16*smoothstep(0.,.14,b);
    float z=sqrt(max(0.,radius*radius-r*r));
    vec3 normal=normalize(nearest-ray*z);
    vec4 clip=mvp*vec4(orb.xyz+orb.w*normal*radius,1.);
    gl_FragDepth=r<radius ? .5+.5*clip.z/clip.w : gl_FragCoord.z;
    vec3 p=normal;
    p.xz=spin(-t*1.3-p.y*1.6)*p.xz;
    float n=vapor(p*1.74+vec3(3.,t*.74,0.),1.32);
    float rim=abs(r-radius);
    float w=.036+.092*n*n;
    float arc=exp(-rim/w);
    float fire=exp(-rim*4.)*(.25+.9*n);
    vec3 violet=vec3(.51,.15,1.);
    vec3 ice=vec3(.32,.93,1.);
    vec3 color=vec3(.026,.008,.085);
    float facing=max(0.,dot(normal,normalize(vec3(-.6,.95,-.2))));
    color+=violet*(.2+.65*facing)*n*n;
    color+=vec3(.26,.27,.68)*facing*facing*.52;
    color+=mix(violet,ice,n)*smoothstep(.55,.93,n)*(.39+.61*pressure);
    color+=violet*fire+mix(vec3(.87,.64,1.),ice,n)*arc*(.55+.67*n);
    float alpha=1.;
    if(r>radius-.04) {
        float plume=vapor(p*2.65+vec3(-rim*4.,t,0.),.85);
        float corona=smoothstep(.33,.86,plume)*exp(-rim*3.4);
        float edge=smoothstep(radius-.04,radius+.04,r);
        color=mix(color,violet*(.63+fire+corona)+ice*arc,edge);
        alpha=mix(1.,min(1.,arc+.59*fire+corona),edge);
    }
    if(r>1.12) {
        float gold=seal(r+.29*pressure-.34*(1.-phase.y),angle,t);
        float ink=(1.-smoothstep(.65,1.,pressure))*smoothstep(.1,.7,phase.y);
        float mark=ink*smoothstep(.04,.81,gold);
        color=mix(color,vec3(1.,.67,.24)+vec3(.23,.28,.46)*gold,mark);
        alpha=max(alpha,mark);
    }
    // Branching fissures propagate outwards as the shell compresses.
    if(r<1.09) {
        vec3 q=vec3(xy,z);
        float bend=.50*field(5.*q)+.19*field(q*13.)+.08*field(q*31.);
        float split=abs(sin(angle*3.5+1.25*r+3.*bend))*r;
        float branch=abs(sin(angle*7.+8.*r+5.*bend))*r;
        float crack=exp(-split*22.)+.67*exp(-branch*29.-4.*split);
        float charge=smoothstep(.08,.54,pressure+.28*(1.-r)+.13*bend);
        color+=charge*(ice*crack*2.7+violet*.78*exp(-split*5.));
        float star=exp(-abs(xy.x)*46.-abs(xy.y)*3.)+exp(-abs(xy.y)*55.-abs(xy.x)*6.);
        color+=ice*(star+exp(-r*5.))*(.38+2.7*pressure);
        color+=vec3(.74,.59,1.)*pressure*pressure*exp(-r*r*4.);
    }
    float flare=flash*exp(-r*r*.93);
    // Narrow diffraction streak at the instant of fracture.
    float glint=exp(-abs(xy.y)*19.-abs(xy.x)*.84)*(1.-smoothstep(1.7,2.2,r));
    flare+=glint*(.32*pressure+flash)*(1.-smoothstep(.04,.18,b));
    color=mix(color,vec3(1.,.82,1.),smoothstep(.04,.18,b))+vec3(1.,.96,1.)*flare;
    alpha=max(alpha*phase.y,min(1.,flare));
    return vec4(color,alpha);
}

void main() {
    gl_FragDepth=gl_FragCoord.z;
    float b=phase.w;
    float flash=smoothstep(0.,.045,b)*(1.-smoothstep(.055,.24,b));
    vec2 q=world.xz-orb.xz;
    if(meta.r<.15) {
        float d2=dot(q,q);
        float pool=exp(-d2*.20);
        float shadow=phase.x*(1.-smoothstep(0.,.9,b))*exp(-d2*.052);
        float light=phase.y*(.55+.18*phase.z)*pool+flash*.65*exp(-d2*.1);
        light+=smoothstep(0.,.2,b)*(1.-smoothstep(.36,1.,b))*.63*pool;
        vec3 hue=mix(vec3(.38,.09,1.),vec3(.28,.65,1.),max(flash,phase.z));
        finalColor=vec4(mix(vec3(.014,.007,.048),hue,smoothstep(.015,.72,light)),min(.88,.63*shadow+.43*light));
    } else if(meta.r<.85) {
        finalColor=mist(q,step(.5,meta.r));
    } else {
        finalColor=sphere(flash);
    }
}`
