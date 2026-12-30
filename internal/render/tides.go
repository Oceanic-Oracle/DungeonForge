package render

import rl "github.com/gen2brain/raylib-go/raylib"

// The mesh carries a continuous shore coordinate in the red channel.
// Both styles use the same local water coordinates and a single draw per hall.
type tideShader struct {
	shader rl.Shader
	params int32
}

func (g *PrimitiveGeometry) tide(mesh rl.Mesh, transform rl.Matrix, t, portal, seed float32) {
	fx := &g.tides
	if fx.shader.ID == 0 {
		fx.shader = rl.LoadShaderFromMemory(tideVertex, tideFragment)
		fx.params = rl.GetShaderLocation(fx.shader, "params")
	}
	mat := g.material
	mat.Shader = fx.shader
	rl.SetShaderValue(fx.shader, fx.params, []float32{t, portal, seed}, rl.ShaderUniformVec3)
	rl.DrawMesh(mesh, mat, transform)
}

const tideVertex = `#version 330
in vec3 vertexPosition;
in vec4 vertexColor;
uniform mat4 mvp;
out vec2 pos;
out float shore;
void main(){
    gl_Position=mvp*vec4(vertexPosition,1.);
    pos=vertexPosition.xz;
    shore=vertexColor.r;
}`

const tideFragment = `#version 330
in vec2 pos;
in float shore;
out vec4 finalColor;
uniform vec3 params;
float hash(vec2 p){
    vec3 a=fract(vec3(p.xyx)*vec3(.1031,.103,.0973));
    a+=dot(a,a.yzx+33.33);
    return fract((a.x+a.y)*a.z);
}
float noise(vec2 p){
    vec2 a=floor(p),f=fract(p);
    f=f*f*(3.-2.*f);
    return mix(mix(hash(a),hash(a+vec2(1,0)),f.x),mix(hash(a+vec2(0,1)),hash(a+1.),f.x),f.y);
}
void main() {
    float t=params.x;
    vec2 p=pos;
    if(params.y>0.) {
        float a=atan(p.y,p.x+.0001), r=length(p)*.82;
        float z=a+4.3*r-1.6*t+.13*sin(3.*a+9.*r-t);
        vec2 st=vec2(cos(z),sin(z))*r;
        float f=noise(st*5.+t*.4)+.48*noise(st*13.-t*.32);
        float swirl=pow(.5+.5*cos(z*3.+f*3.),3.);
        vec3 col=mix(vec3(.026,.029,.125),vec3(.31,.14,.67),smoothstep(.2,1.3,f));
        col+=vec3(.04,.65,.85)*swirl*smoothstep(.03,.46,r);
        col+=vec3(.2,.8,1.)*pow(r,12.)+vec3(.38,.77,1.)*exp(-190.*r*r);
        col+=smoothstep(.94,1.,hash(floor(p*22.)))*max(0.,sin(4.*t+100.*r))*.7;
        // Ignite the vortex from its core, with a turbulent luminous front.
        float charge=clamp(params.y-1.,0.,1.);
        float pulse=4.*charge*(1.-charge);
        float front=mix(-.12,1.15,charge)+pulse*.19*(f-.7)-r;
        col=mix(vec3(.034,.04,.078),col,smoothstep(-.09,.07,front));
        col+=vec3(.48,.91,1.)*pulse*exp(-95.*front*front);
        finalColor=vec4(col,1.);
        return;
    }
    p+=params.z;
    vec2 flow=vec2(.17,-.1)*t;
    float swell=noise(p*1.35+flow);
    float wave=noise(p*vec2(2.7,5.1)-flow*1.6+swell*.68);
    float ripple=noise(p*vec2(4.,12.)+flow*2.+wave);
    float shine=.25*swell+.51*wave+.24*ripple;
    vec3 col=mix(vec3(.018,.11,.165),vec3(.044,.36,.44),.6*shine+.5*shore);
    col+=vec3(.12,.29,.29)*smoothstep(.51,.68,shine);
    col+=vec3(.33,.56,.63)*smoothstep(.72,.86,shine);
    float caustic=abs(sin(6.*swell+5.2*wave+.54*t));
    col+=vec3(.042,.091,.11)*(1.-smoothstep(.01,.17,caustic));
    float foam=smoothstep(.914,.996,shore+.036*(ripple-.5));
    col+=vec3(.27,.58,.55)*foam*(.38+.67*wave);
    finalColor=vec4(col,mix(.78,.45,smoothstep(.78,.97,shore))+.35*foam);
}`
