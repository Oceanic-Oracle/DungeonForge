package render

import (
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
	meshes       map[Shape]rl.Mesh
	material     rl.Material
	shader       rl.Shader
	water        rl.Shader
	darkEntrance int32
	waterTime    int32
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
	return &PrimitiveGeometry{meshes: map[Shape]rl.Mesh{ShapeCube: rl.GenMeshCube(1, 1, 1), ShapeSphere: rl.GenMeshSphere(.5, 12, 16), ShapeCylinder: rl.GenMeshCylinder(.5, 1, 12)}, material: material, shader: shader, water: water, darkEntrance: rl.GetShaderLocation(shader, "darkEntrance"), waterTime: rl.GetShaderLocation(water, "seconds")}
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
	material := g.material
	material.GetMap(rl.MapDiffuse).Color = tint
	transform := rl.MatrixMultiply(rl.MatrixScale(scale.X, scale.Y, scale.Z), rl.MatrixRotateY(-yaw))
	transform = rl.MatrixMultiply(transform, rl.MatrixTranslate(position.X, position.Y, position.Z))
	rl.DrawMesh(g.meshes[shape], material, transform)
}
func unloadMaterialPreservingShader(material rl.Material) {
	defaults := rl.LoadMaterialDefault()
	material.Shader = defaults.Shader
	rl.UnloadMaterial(material)
	rl.UnloadMaterial(defaults)
}

func (g *PrimitiveGeometry) Close() {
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
void main(){fragWorldPosition=vec3(matModel*vec4(vertexPosition,1.0));fragNormal=normalize(vec3(matNormal*vec4(vertexNormal,0.0)));fragColor=vertexColor;gl_Position=mvp*vec4(vertexPosition,1.0);}`

// The standard dungeon advances along +Z. Fade from the doorway into the room.
const roomDarknessGLSL = `
uniform float darkEntrance;
vec3 roomLight(vec3 rgb) {
    float depth = fragWorldPosition.z - darkEntrance;
    // Include the corridor-facing side of the entrance wall and its trim.
    if (darkEntrance <= 0.0 || depth < -1.5) return rgb;
    float side = max(abs(fragWorldPosition.x) - 2.0, 0.0);
    float distanceIn = length(vec2(side, max(depth, 0.0)));
    if (distanceIn >= 2.6) discard;
    // Match the scene clear color so the fade has no visible outer edge.
    return mix(rgb, vec3(12.0, 15.0, 22.0) / 255.0, smoothstep(0.15, 2.6, distanceIn));
}
`
const lightFragmentShader = `#version 330
in vec3 fragNormal;
in vec4 fragColor;
uniform vec4 colDiffuse;
uniform vec3 lightDirection;
out vec4 finalColor;
in vec3 fragWorldPosition;
` + roomDarknessGLSL + `
void main(){float diffuse=max(dot(normalize(fragNormal),normalize(-lightDirection)),0.0);float light=0.42+0.58*diffuse;finalColor=vec4(roomLight(colDiffuse.rgb*fragColor.rgb*light),colDiffuse.a*fragColor.a);}`
