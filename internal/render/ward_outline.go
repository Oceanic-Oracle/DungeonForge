package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Replay the exact posed meshes, without running animation or effects twice.
type wardPart struct {
	mesh      rl.Mesh
	transform rl.Matrix
}
type wardOutline struct {
	viewer   p.Vec2
	parts    []wardPart
	mask     rl.RenderTexture2D
	material rl.Material
	shader   rl.Shader
}

func (o *wardOutline) reset(viewer p.Vec2) {
	o.viewer = viewer
	o.parts = o.parts[:0]
}
func (o *wardOutline) mesh(mesh rl.Mesh, material rl.Material, transform rl.Matrix) {
	rl.DrawMesh(mesh, material, transform)
	if o != nil {
		o.parts = append(o.parts, wardPart{mesh, transform})
	}
}
func (o *wardOutline) close() {
	if o.mask.ID != 0 {
		rl.UnloadRenderTexture(o.mask)
	}
	if o.material.Maps != nil {
		rl.UnloadMaterial(o.material)
	}
	if o.shader.ID != 0 && o.shader.ID != o.material.Shader.ID {
		rl.UnloadShader(o.shader)
	}
}

const wardEdge = `#version 330
in vec2 fragTexCoord;
uniform sampler2D texture0;
out vec4 finalColor;
void main(){
 vec2 px=1.0/vec2(textureSize(texture0,0));
 float width=clamp(0.0024/px.y,1.3,2.4);
 float edge=0., halo=0.;
 float center=texture(texture0,fragTexCoord).a;
 for(int i=0;i<8;i++){
   float a=float(i)*0.78539816;
   vec2 stepUV=vec2(cos(a),sin(a))*px*width;
   edge=max(edge,texture(texture0,fragTexCoord+stepUV).a);
   halo+=texture(texture0,fragTexCoord+stepUV*2.15).a;
 }
 finalColor=vec4(mix(vec3(.12,.59,1.),vec3(.59,.93,1.),edge),
                 (1.-center)*min(.88,.7*edge+.055*halo));
}`

func (o *wardOutline) draw(camera rl.Camera3D) {
	if len(o.parts) == 0 {
		return
	}
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	if w <= 0 || h <= 0 {
		return
	}
	if o.material.Maps == nil {
		o.material = rl.LoadMaterialDefault()
		o.shader = rl.LoadShaderFromMemory("", wardEdge)
	}
	if o.shader.ID == 0 || o.shader.ID == o.material.Shader.ID {
		return
	}
	if o.mask.Texture.Width != w || o.mask.Texture.Height != h {
		if o.mask.ID != 0 {
			rl.UnloadRenderTexture(o.mask)
		}
		o.mask = rl.LoadRenderTexture(w, h)
		rl.SetTextureFilter(o.mask.Texture, rl.FilterBilinear)
		rl.SetTextureWrap(o.mask.Texture, rl.WrapClamp)
	}
	if o.mask.ID == 0 {
		return
	}
	rl.BeginTextureMode(o.mask)
	rl.ClearBackground(rl.Blank)
	rl.BeginMode3D(camera)
	for _, part := range o.parts {
		rl.DrawMesh(part.mesh, o.material, part.transform)
	}
	rl.EndMode3D()
	rl.EndTextureMode()
	rl.BeginShaderMode(o.shader)
	rl.DrawTextureRec(o.mask.Texture, rl.NewRectangle(0, 0, float32(w), -float32(h)), rl.Vector2{}, rl.White)
	rl.EndShaderMode()
}
