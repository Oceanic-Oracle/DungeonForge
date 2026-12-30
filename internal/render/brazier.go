package render

import (
	"dungeonforge/internal/dungeon"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// GenMeshCylinder starts at zero. The styled bowl ends at the gold rim.
const (
	voxelFuel  = .35 + .7
	styledFuel = 1.407 + .041
)
const (
	halo = iota
	coals
	volume
	smoke
	spark
)

func (r *Renderer) drawBraziers(t float32) {
	b := &r.flames
	var mat rl.Material
	y, radius := float32(styledFuel), float32(.29)
	if r.stylized == nil {
		y, radius = voxelFuel, .223
	}
	active := false
	n := 0
	for i, prop := range r.dungeon.Props {
		if prop.Kind != dungeon.Brazier {
			continue
		}
		root := worldPosition(prop.Position, y+.004)
		if rl.Vector3DistanceSqr(root, r.cameraTarget) >= 24*24 || !r.dungeon.Lit(prop.Position) {
			continue
		}
		seed := float32(i) * 1.71
		if b.clock < 0 {
			b.add(flame{root, point3{}, .82, 1.08, seed, 1, ember})
			continue
		}
		if !active {
			active = true
			mat = b.beginVolume(r.camera.Position, t, root.Y)
		}
		eye := rl.Vector3Normalize(rl.Vector3Subtract(r.camera.Position, root))
		right := rl.Vector3Normalize(rl.Vector3CrossProduct(v3(0, 1, 0), eye))
		up := rl.Vector3CrossProduct(eye, right)
		front := v3(-right.Z, 0, right.X)
		power := firePower(t, seed)
		// Reuse the atlas batch buffers. Each quad carries a constant layer,
		// noise offset and opacity (flame power for the volume).
		quad := func(layer byte, center, x, y point3, opacity float32) {
			for _, uv := range [6][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, -1}, {1, 1}, {-1, 1}} {
				q := rl.Vector3Add(center, rl.Vector3Add(rl.Vector3Scale(x, uv[0]), rl.Vector3Scale(y, uv[1])))
				b.xyz[3*n], b.xyz[3*n+1], b.xyz[3*n+2] = q.X, q.Y, q.Z
				if layer == volume {
					b.uv[2*n], b.uv[2*n+1] = root.X, root.Z
				} else {
					b.uv[2*n], b.uv[2*n+1] = uv[0], uv[1]
				}
				b.rgba[4*n], b.rgba[4*n+1], b.rgba[4*n+2], b.rgba[4*n+3] = layer, byte(i*97), byte(i>>8), byte(255*min(1, opacity))
				n++
			}
			if n*4 == len(b.rgba) {
				b.flush(n, mat)
				n = 0
			}
		}
		for k := range 5 {
			age := float64(t)*.55 + float64(seed) + float64(k)*.2
			u := float32(age - math.Floor(age))
			q := rl.Vector3Add(root, rl.Vector3Scale(radial(float64(seed)+float64(k)*2.4), .08+.22*u))
			q.Y += .72 + 1.5*u
			size := .14 + .32*u
			quad(smoke, q, rl.Vector3Scale(right, size), rl.Vector3Scale(up, size), .38*u*(1-u))
		}
		quad(halo, rl.Vector3Add(root, v3(0, .39, 0)), rl.Vector3Scale(right, .99), rl.Vector3Scale(up, 1.06), power*.55)
		quad(coals, root, rl.Vector3Scale(right, radius), rl.Vector3Scale(front, radius), 1)
		// Only rasterize entry faces. Every covered pixel traces one world-space
		// ray through the box, regardless of which face it enters.
		center := rl.Vector3Add(root, v3(0, .92, 0))
		delta := rl.Vector3Subtract(r.camera.Position, center)
		face := func(d, extent float32, normal, u, v point3) {
			if max(d, -d) <= extent {
				return
			}
			if d < 0 {
				extent = -extent
			}
			quad(volume, rl.Vector3Add(center, rl.Vector3Scale(normal, extent)), u, v, power*.9)
		}
		dx, dy, dz := v3(.58, 0, 0), v3(0, .92, 0), v3(0, 0, .58)
		face(delta.X, dx.X, v3(1, 0, 0), dy, dz)
		face(delta.Y, dy.Y, v3(0, 1, 0), dx, dz)
		face(delta.Z, dz.Z, v3(0, 0, 1), dx, dy)

		for k := range 2 {
			age := float64(t)*.68 + float64(seed) + float64(k)*.5
			u := float32(age - math.Floor(age))
			if u >= .64 {
				continue
			}
			u /= .64
			q := rl.Vector3Add(root, rl.Vector3Scale(radial(math.Floor(age)*2.4+float64(k)*3.1), .1+.45*u))
			q.Y += .35 + u*(2.1-.85*u)
			quad(spark, q, rl.Vector3Scale(right, .024), rl.Vector3Scale(up, .048), 4*u*(1-u))
		}
	}
	if active {
		b.flush(n, mat)
		endVolume()
	}
}

const brazierVertex = `#version 330
in vec3 vertexPosition;
in vec2 vertexTexCoord;
in vec4 vertexColor;
uniform mat4 mvp;
out vec3 world;
out vec2 uv;
flat out vec4 meta;
void main(){
    world=vertexPosition;
    uv=vertexTexCoord;
    meta=vertexColor;
    gl_Position=mvp*vec4(world,1.);
}
`

const noiseFieldGLSL = `
// Eight lattice corners, interpolated in all three world dimensions.
vec4 hash4(vec4 x) {
    x=fract(x*.1031);
    x*=x+33.33;
    return fract(x*(x+x));
}
float field(vec3 p) {
    vec3 f=fract(p);
    f=f*f*(3.-2.*f);
    float i=dot(floor(p),vec3(1.,157.,113.));
    vec4 corners=i+vec4(0.,1.,157.,158.);
    vec4 z=mix(hash4(corners),hash4(corners+113.),f.z);
    vec2 y=mix(z.xy,z.zw,f.y);
    return mix(y.x,y.y,f.x)-.5;
}
`

const brazierFragment = `#version 330
in vec3 world;
in vec2 uv;
flat in vec4 meta;
uniform mat4 mvp;
uniform vec4 eyeFuel;
uniform vec4 sources[128];
uniform sampler2D texture0;
uniform float seconds;
out vec4 finalColor;

` + noiseFieldGLSL + `
vec3 sampleFlame(vec3 p,float height,float phase) {
    float h=p.y/height;
    vec3 flow=vec3(p.x*3.+phase,p.y*2.7-seconds*2.85,p.z*3.-phase);
    vec2 drift=vec2(field(flow*.73),field(flow*.73+31.));
    vec2 q=p.xz-drift*(.08+.52*h);
    flow.xz=q*4.+vec2(phase,-phase);
    float curl=field(flow*1.63);
    float lace=field(flow*3.47+curl*.7);
    // Three streams share the coal bed but peel apart as the gas rises.
    float split=smoothstep(.0,.32,h);
    float angle=phase+.8*h+.48*sin(phase+seconds*2.-h*5.);
    vec2 side=vec2(cos(angle),sin(angle));
    vec2 across=vec2(-side.y,side.x);
    float core=.244*(1.-h)-length(q+.065*split*across);
    float left=.133-.19*h-length(q-(.135+.108*split)*side-.06*split*across);
    float right=.12-.205*h-length(q+(.145+.086*split)*side-.095*split*across);
    float d=max(core,max(left,right)) + (.04+.28*h)*curl + .087*lace;
    float density=(1.-smoothstep(.47,.56,length(p.xz)))*smoothstep(-.018,.066,d)*(1.-smoothstep(.85,1.15,h));
    return vec3(density,d,h);
}
vec4 march(vec3 root,float phase,float power,int palette,vec3 scale,vec2 wind) {
    vec3 ray=normalize(world-eyeFuel.xyz);
    vec3 start=world-root;
    start.xz-=wind*start.y/scale.y;
    vec3 dir=ray;
    dir.xz-=wind*ray.y/scale.y;
    vec3 units=vec3(1.,1.84,1.)/scale;
    start*=units;
    dir*=units;
    float rate=length(dir);
    dir/=rate;
    vec3 farSide=mix(vec3(-.58,0.,-.58),vec3(.58,1.84,.58),step(vec3(0.),dir));
    vec3 t=abs(farSide-start)/max(abs(dir),vec3(.000001));
    int steps=int(mix(80.,32.,smoothstep(4.,15.,distance(root,eyeFuel.xyz))));
    if(palette>=0) steps=clamp(steps/2,20,40);
    float ds=max(0.,min(t.x,min(t.y,t.z)))/float(steps);
    vec3 sum=vec3(0.);
    float trans=1., depth=0.;
    float height=1.07+.56*power;
    for(int j=0;j<steps;j++) {
        float s=(float(j)+.5)*ds;
        vec3 p=start+s*dir;
        if(dot(p.xz,p.xz)>.32) continue;
        vec3 f=sampleFlame(p,height,phase);
        float weight=trans*(1.-exp(-ds*11.*f.x));
        float heat=clamp(.17+4.8*f.y+.32*(1.-f.z),0.,1.);
        vec3 emission=mix(vec3(1.,.075,.003),vec3(1.45,.53,.018),smoothstep(.12,.67,heat));
        emission=mix(emission,vec3(1.65,1.47,1.12),smoothstep(.57,1.,heat));
        if(palette==1) emission=mix(vec3(.91,.047,.004),vec3(1.45,.74,.12),heat*heat);
        if(palette==2) emission=mix(vec3(1.,.51,.06),vec3(1.38,1.32,1.06),heat);
        sum+=weight*emission;
        depth+=weight*s;
        trans-=weight;
        if(trans<.008) break;
    }
    float alpha=1.-trans;
    if(alpha<.003) discard;
    // Test against opaque geometry at the opacity-weighted flame depth.
    vec4 clip=mvp*vec4(world+ray*(depth/(rate*alpha)),1.);
    gl_FragDepth=.5+.5*clip.z/clip.w;
    return vec4(sum/alpha,alpha);
}
// An axial field follows a moving segment. The projectile tapers along
// negative velocity. The blade burns continuously along its full length.
vec4 axialFire(vec4 src,vec4 axis,bool bolt){
    vec3 ray=normalize(world-eyeFuel.xyz);
    vec3 mid=src.xyz+axis.xyz*.5;
    vec3 farSide=mid+mix(vec3(-1.),vec3(1.),step(vec3(0.),ray))*(.5*abs(axis.xyz)+src.w);
    vec3 t=abs(farSide-world)/max(abs(ray),vec3(.000001));
    float ds=min(t.x,min(t.y,t.z))/28.;
    float trans=1.,depth=0.;
    vec3 total=vec3(0.);
    for(int i=0;i<28;i++){
        float s=(float(i)+.5)*ds;
        vec3 p=world+ray*s-src.xyz;
        float u=clamp(dot(p,axis.xyz)/max(dot(axis.xyz,axis.xyz),.0001),0.,1.);
        vec3 radial=p-u*axis.xyz;
        vec3 flow=radial*5.+vec3(u*8.+axis.w,0.,0.);
        if(bolt) flow.x-=seconds*14.; else flow.y-=seconds*5.;
        float n=field(flow)+.44*field(flow*2.15);
        float radius;
        if(bolt){
            radius=(.215+.084*n)*(1.-u);
            radial+=u*.095*vec3(n,field(flow+11.),-n);
        }else{
            float lift=clamp(radial.y*3.4,0.,1.);
            radius=.119-.045*u+.045*n+lift*(.13+.28*n);
            radial.y*=.72;
        }
        float d=length(radial);
        float bound=1.-smoothstep(.76*src.w,src.w,d);
        float density=smoothstep(-.032,.04,radius-d)*bound;
        float weight=trans*(1.-exp(-ds*18.*density));
        float hot=1.-smoothstep(.0,bolt?.21:.14,d-.045*n);
        vec3 col=mix(vec3(1.,.21,.012),vec3(1.5,1.3,bolt?1.:.52),hot);
        total+=weight*col;
        depth+=weight*s;
        trans-=weight;
    }
    float alpha=1.-trans;
    if(alpha<.005)discard;
    vec4 clip=mvp*vec4(world+ray*(depth/alpha),1.);
    gl_FragDepth=.5+.5*clip.z/clip.w;
    return vec4(total/alpha,alpha*meta.a);
}
// Integrate a single continuous fuel field in world space. Keep the
// ground footprint independent from the rising and tearing flame tips.
vec4 fireStrip(vec4 bounds,bool hostile) {
    vec3 ray=normalize(world-eyeFuel.xyz);
    if(ray.y>=-.01) discard;
    vec3 floorPoint=world+ray*((.055-world.y)/ray.y);
    vec3 sum=vec3(0.);
    float trans=1.,depth=0.;
    const int steps=12;
    float dy=max(0.,world.y-.055)/float(steps);
    for(int j=0;j<=steps;j++){
        float y=(float(steps-j)-.5)*dy;
        vec3 q=floorPoint+ray*(max(0.,y)/ray.y);
        vec2 st=(q.xz-bounds.xy)/bounds.zw;
        if(any(lessThan(st,vec2(0.)))||any(greaterThan(st,vec2(1.))))continue;
        vec3 mask=textureLod(texture0,st,0.).rgb;
        if(mask.r<.018)continue;
        vec3 flow=vec3(q.xz*3.8,y*1.95-seconds*2.9);
        float curl=field(flow);
        float detail=field(flow*2.13+curl*.95);
        float fuel=mask.r*.76+(.58+.64*y)*curl+.34*detail;
        float h=hostile?1.32:1.47;
        float heat=smoothstep(.0,.79,fuel-.6*y/h);
        float density=smoothstep(-.042,.118,fuel-y/h-.27)*smoothstep(.0,.44,mask.r);
        float a=(1.-exp(-dy*5.4*density))*(1.-smoothstep(1.08,1.32,y));
        if(j==steps){
            a=smoothstep(.0,.16,mask.r)*(.22+.39*heat);
        }
        vec3 col=hostile?mix(vec3(.79,.033,.004),vec3(1.38,.66,.095),heat*heat):
                         mix(vec3(1.,.37,.013),vec3(1.28,1.17,.77),heat*heat);
        sum+=trans*a*col;
        depth+=trans*a*max(0.,y);
        trans*=1.-a;
        if(trans<.02)break;
    }
    float alpha=1.-trans;
    if(alpha<.005)discard;
    vec4 clip=mvp*vec4(floorPoint+ray*(depth/(alpha*ray.y)),1.);
    gl_FragDepth=.5+.5*clip.z/clip.w;
    return vec4(sum/alpha,alpha*meta.a);
}
void main() {
    gl_FragDepth=gl_FragCoord.z;
    float r=dot(uv,uv);
    float a=meta.a;
    int layer=int(round(meta.r*255.));
    float id=round(meta.g*255.)*.73+round(meta.b*255.)*9.17;
    if(layer==0) {
        finalColor=vec4(1.,.38,.035,a*exp(-4.4*r)*(1.-smoothstep(.6,1.,r)));
    } else if(layer==1) {
        float h=field(vec3(uv*4.+id,seconds*1.6));
        finalColor=vec4(1.,.83-.45*r+.45*h,.28-.26*r,1.-smoothstep(.7,1.,r));
    } else if(layer==2) {
        finalColor=march(vec3(uv.x,eyeFuel.w,uv.y),id,a,-1,vec3(1.,1.84,1.),vec2(0.));
    } else if(layer==3) {
        finalColor=vec4(.34,.29,.26,a*(1.-smoothstep(.0,1.,r)));
    } else if(layer==7) {
        int base=int(round(meta.g*255.))*2;
        finalColor=axialFire(sources[base],sources[base+1],int(round(meta.b*255.))==4);
    } else if(layer==6) {
        finalColor=fireStrip(sources[0],meta.g>.5);
    } else if(layer==5) {
        int base=int(round(meta.g*255.))*2;
        vec4 src=sources[base], motion=sources[base+1];
        finalColor=march(src.xyz,motion.w,.8,int(round(meta.b*255.)),vec3(src.w,motion.z,src.w),motion.xy);
        finalColor.a*=a;
    } else {
        finalColor=vec4(1.,.73,.19,a*(1.-smoothstep(.0,1.,r)));
    }
}
`
