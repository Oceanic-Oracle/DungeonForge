package render

import rl "github.com/gen2brain/raylib-go/raylib"

// Blur the reduced scene in two passes before drawing the full-resolution UI.
type rewardBackdrop struct {
	scene, horizontal rl.RenderTexture2D
	shader            rl.Shader
	axis              int32
}

const rewardBlur = `#version 330
in vec2 fragTexCoord;
uniform sampler2D texture0;
uniform vec2 axis;
out vec4 finalColor;
void main() {
    vec2 d = axis / vec2(textureSize(texture0, 0));
    vec3 c = texture(texture0, fragTexCoord).rgb * 0.227027;
    for (int i = -1; i <= 1; i += 2) {
        c += texture(texture0, fragTexCoord + float(i)*1.384615*d).rgb * 0.316216;
        c += texture(texture0, fragTexCoord + float(i)*3.230769*d).rgb * 0.070270;
    }
    finalColor = vec4(c, 1.0);
}`

func (b *rewardBackdrop) releaseTargets() {
	if b.scene.ID != 0 {
		rl.UnloadRenderTexture(b.scene)
		rl.UnloadRenderTexture(b.horizontal)
	}
}

func (b *rewardBackdrop) close() {
	b.releaseTargets()
	if b.shader.ID != 0 {
		rl.UnloadShader(b.shader)
	}
}

func (b *rewardBackdrop) begin() {
	w, h := max(1, int32(rl.GetScreenWidth()/4)), max(1, int32(rl.GetScreenHeight()/4))
	if b.shader.ID == 0 {
		b.shader = rl.LoadShaderFromMemory("", rewardBlur)
		b.axis = rl.GetShaderLocation(b.shader, "axis")
	}
	if b.scene.Texture.Width != w || b.scene.Texture.Height != h {
		b.releaseTargets()
		for _, target := range []*rl.RenderTexture2D{&b.scene, &b.horizontal} {
			*target = rl.LoadRenderTexture(w, h)
			rl.SetTextureFilter(target.Texture, rl.FilterBilinear)
			rl.SetTextureWrap(target.Texture, rl.WrapClamp)
		}
	}
	rl.BeginTextureMode(b.scene)
}

func (b *rewardBackdrop) end() {
	rl.EndTextureMode()
	pass := func(t rl.Texture2D, x, y, w, h float32) {
		rl.BeginShaderMode(b.shader)
		rl.SetShaderValue(b.shader, b.axis, []float32{x, y}, rl.ShaderUniformVec2)
		rl.DrawTexturePro(t, rl.NewRectangle(0, 0, float32(t.Width), -float32(t.Height)), rl.NewRectangle(0, 0, w, h), rl.Vector2{}, 0, rl.White)
		rl.EndShaderMode()
	}
	rl.BeginTextureMode(b.horizontal)
	pass(b.scene.Texture, 1, 0, float32(b.scene.Texture.Width), float32(b.scene.Texture.Height))
	rl.EndTextureMode()
	pass(b.horizontal.Texture, 0, 1, float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight()))
	rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), rl.Fade(ink, .3))
}
