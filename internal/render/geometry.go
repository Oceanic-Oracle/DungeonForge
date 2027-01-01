package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
)

type Shape uint8

const (
	ShapeCube Shape = iota
	ShapeSphere
	ShapeCylinder
)

type Geometry interface {
	Draw(shape Shape, position, scale rl.Vector3, yaw float32, tint color.RGBA)
}
type PrimitiveGeometry struct {
	tides                                      tideShader
	dark                                       map[protocol.EntityID]darkMotion
	walks                                      map[protocol.EntityID]*groundWalk
	golem                                      [2][]rl.Mesh
	ghoul, spirit, spear, necromancer, regions [2][]rl.Mesh
	mimic, spider, watch, knight, gargoyle     [2][]rl.Mesh
	spearStances                               map[protocol.EntityID]spearPose
	spearActions                               map[protocol.EntityID]spearAction
	spearGaits                                 map[protocol.EntityID]spearGait
	cursedBasin                                [2]rl.Mesh
	outline                                    *wardOutline
	king                                       [2][kingParts]rl.Mesh
	lich                                       [2][lichParts]rl.Mesh
	lichAnchor                                 [2][2]rl.Mesh
	swarm                                      [2]swarmKit
	poses                                      map[protocol.EntityID]swarmPose
	meshes                                     map[Shape]rl.Mesh
	material                                   rl.Material
	shader                                     rl.Shader
	water                                      rl.Shader
	mask                                       roomMask
	waterTime                                  int32
	skullGlow                                  int32
	foregroundUniforms                         foregroundUniforms
	focusUniform                               heroFocusUniform
}

func NewPrimitiveGeometry() *PrimitiveGeometry {
	shader := rl.LoadShaderFromMemory(lightVertexShader, lightFragmentShader)
	location := rl.GetShaderLocation(shader, "lightDirection")
	rl.SetShaderValue(shader, location, []float32{-.45, -1, -.35}, rl.ShaderUniformVec3)
	material := rl.LoadMaterialDefault()
	if shader.ID != 0 {
		material.Shader = shader
	}
	water := rl.LoadShaderFromMemory(waterVertexShader, waterFragmentShader)
	return &PrimitiveGeometry{meshes: map[Shape]rl.Mesh{ShapeCube: rl.GenMeshCube(1, 1, 1), ShapeSphere: rl.GenMeshSphere(.5, 12, 16), ShapeCylinder: rl.GenMeshCylinder(.5, 1, 12)}, material: material, shader: shader, water: water, mask: newRoomMask(shader), waterTime: rl.GetShaderLocation(water, "seconds"), skullGlow: rl.GetShaderLocation(shader, "skullGlow"), foregroundUniforms: makeForegroundUniforms(shader), focusUniform: makeHeroFocusUniform(shader)}
}
func (g *PrimitiveGeometry) drawWater(p point3) {
	if g.waterTime < 0 {
		g.Draw(ShapeCylinder, p, v3(1.9, .01, 1.9), 0, rgb(0x35b9be))
		return
	}
	m := g.material
	m.Shader = g.water
	rl.SetShaderValue(g.water, g.waterTime, []float32{float32(rl.GetTime())}, rl.ShaderUniformFloat)
	transform := rl.MatrixMultiply(rl.MatrixScale(1.9, .01, 1.9), rl.MatrixTranslate(p.X, p.Y, p.Z))
	rl.DrawMesh(g.meshes[ShapeCylinder], m, transform)
}
func (g *PrimitiveGeometry) Draw(shape Shape, position, scale rl.Vector3, yaw float32, tint color.RGBA) {
	g.drawTransformed(shape, modelTransform(position, scale, yaw), tint)
}

func (g *PrimitiveGeometry) drawTransformed(shape Shape, transform rl.Matrix, tint color.RGBA) {
	material := g.material
	material.GetMap(rl.MapDiffuse).Color = tint
	g.outline.mesh(g.meshes[shape], material, transform)
}
func unloadMaterialPreservingShader(material rl.Material) {
	defaults := rl.LoadMaterialDefault()
	material.Shader = defaults.Shader
	rl.UnloadMaterial(material)
	rl.UnloadMaterial(defaults)
}

func (g *PrimitiveGeometry) Close() {
	if g.tides.shader.ID != 0 {
		rl.UnloadShader(g.tides.shader)
	}
	for _, modes := range [][2][]rl.Mesh{g.golem, g.ghoul, g.spirit, g.spear, g.necromancer, g.regions, g.mimic, g.spider, g.watch, g.knight, g.gargoyle} {
		for _, parts := range modes {
			for _, m := range parts {
				releaseSculpture(m)
			}
		}
	}
	for _, m := range g.cursedBasin {
		if m.VertexCount != 0 {
			releaseSculpture(m)
		}
	}
	for _, kit := range g.lich {
		for _, m := range kit {
			if m.VertexCount != 0 {
				releaseSculpture(m)
			}
		}
	}
	for _, kit := range g.lichAnchor {
		for _, m := range kit {
			if m.VertexCount != 0 {
				releaseSculpture(m)
			}
		}
	}
	for _, kit := range g.king {
		for _, m := range kit {
			if m.VertexCount != 0 {
				releaseSculpture(m)
			}
		}
	}
	for _, kit := range g.swarm {
		for _, m := range kit {
			if m.VertexCount != 0 {
				releaseSculpture(m)
			}
		}
	}
	if rl.IsShaderValid(g.water) {
		rl.UnloadShader(g.water)
	}
	for _, mesh := range g.meshes {
		rl.UnloadMesh(&mesh)
	}
	unloadMaterialPreservingShader(g.material)
	if g.shader.ID != 0 {
		rl.UnloadShader(g.shader)
	}
}

const lightVertexShader = `#version 330
in vec3 vertexPosition;
in vec2 vertexTexCoord;
in vec3 vertexNormal;
in vec4 vertexColor;
uniform mat4 mvp;
uniform mat4 matModel;
uniform mat4 matNormal;
out vec3 fragNormal;
out vec4 fragColor;
out vec3 fragWorldPosition;
out vec3 focusLocal;
void main(){focusLocal=vertexPosition;fragWorldPosition=vec3(matModel*vec4(vertexPosition,1.0));fragNormal=normalize(vec3(matNormal*vec4(vertexNormal,0.0)));fragColor=vertexColor;gl_Position=mvp*vec4(vertexPosition,1.0);}`

const roomDarknessGLSL = `
uniform float thresholdCount;
uniform vec4 thresholds[4];
uniform float saturationOffset;
vec3 roomLight(vec3 rgb) {
    // Boost stone, fabric and torchlight while easing off on vivid emissives.
    // Grade before the distance fade so its outer edge still matches the sky.
    float luma = dot(rgb, vec3(0.2126, 0.7152, 0.0722));
    float chroma = max(max(rgb.r, rgb.g), rgb.b) - min(min(rgb.r, rgb.g), rgb.b);
    float amount = saturationOffset - max(saturationOffset, 0.0) * smoothstep(0.4, 1.0, chroma);
    rgb += amount * (rgb - vec3(luma));
    if (thresholdCount == 0.0) return rgb;
    float distanceIn = 2.6;
    for (int i=0; i<int(thresholdCount); i++) {
        vec4 gate = thresholds[i];
        vec2 delta = max(abs(fragWorldPosition.xz - gate.xy) - gate.zw, vec2(0.0));
        distanceIn = min(distanceIn, length(delta));
    }
    if (distanceIn >= 2.6) discard;
    // Match the scene clear color so the fade has no visible outer edge.
    return mix(rgb, vec3(12.0, 15.0, 22.0) / 255.0, smoothstep(0.15, 2.6, distanceIn));
}
`
const lightFragmentShader = `#version 330
in vec3 fragNormal;
in vec3 focusLocal;
in vec4 fragColor;
uniform vec4 colDiffuse;
uniform vec3 lightDirection;
uniform float skullGlow;
uniform vec3 thunderLight[3];
out vec4 finalColor;
in vec3 fragWorldPosition;
` + roomDarknessGLSL + masonryGLSL + stainGLSL + localLightGLSL + foregroundRevealGLSL + heroRimGLSL + `
void main(){if (foregroundHidden(0.0)) discard;
float diffuse=max(dot(normalize(fragNormal),normalize(-lightDirection)),0.0);float light=0.42+0.58*diffuse;vec3 base=stained(regionalStone(colDiffuse.rgb*fragColor.rgb,fragNormal));
float flash=0.;
for(int i=0;i<3;i++){
 vec3 bolt=thunderLight[i];
 flash=max(flash,bolt.z*max(0.,1.-distance(fragWorldPosition,vec3(bolt.x,2.4,bolt.y))/8.));
}
vec3 lit=base*(light+skullGlow)+vec3(.39,.71,1.)*flash*flash*(base+.18);
if (focusEye.w > 0.5) {
    // Faceted cubes lack a curved grazing band. Catch the outer bevel within
    // about a pixel of their real edges; ignore the constant face coordinate.
    vec3 fw = fwidth(focusLocal);
    vec3 px = abs(abs(focusLocal)-0.5)/max(fw,vec3(0.00001)) + (1.-step(vec3(.00001),fw))*100.;
    float bevel = 1.-smoothstep(.15,1.18,min(px.x,min(px.y,px.z)));
    float rim = heroRim(fragNormal,fragWorldPosition);
    lit += focusSilver * max(.68*bevel,.64*rim);
}
finalColor=vec4(roomLight(lit+localLight(fragWorldPosition,base)),colDiffuse.a*fragColor.a);}`
