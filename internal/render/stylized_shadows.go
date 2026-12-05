package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const shadowMapSize = int32(1024)

func (s *StylizedScene) initShadowResources() {
	if !rl.IsShaderValid(s.shader) {
		return
	}
	s.depthShader = rl.LoadShaderFromMemory(shadowVertexShader, shadowFragmentShader)
	image := rl.GenImageColor(int(shadowMapSize), int(shadowMapSize), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	colorTexture := rl.LoadTextureFromImage(image)
	rl.UnloadImage(image)
	depthID := rl.LoadTextureDepth(shadowMapSize, shadowMapSize, false)
	depthTexture := rl.NewTexture2D(depthID, shadowMapSize, shadowMapSize, 1, rl.UncompressedR32)
	framebuffer := rl.LoadFramebuffer()
	s.shadowTarget = rl.NewRenderTexture2D(framebuffer, colorTexture, depthTexture)
	rl.FramebufferAttach(framebuffer, colorTexture.ID, rl.AttachmentColorChannel0, rl.AttachmentTexture2d, 0)
	rl.FramebufferAttach(framebuffer, depthID, rl.AttachmentDepth, rl.AttachmentTexture2d, 0)
	if !rl.IsShaderValid(s.depthShader) || framebuffer == 0 || depthID == 0 || !rl.FramebufferComplete(framebuffer) {
		rl.TraceLog(rl.LogWarning, "STYLIZED: shadow mapping unavailable, using unshadowed key light")
		return
	}
	s.depthMaterial = rl.LoadMaterialDefault()
	s.depthMaterial.Shader = s.depthShader
	s.shadowsEnabled = true
	rl.SetTextureFilter(s.shadowTarget.Depth, rl.FilterPoint)
	rl.SetTextureWrap(s.shadowTarget.Depth, rl.WrapClamp)
	s.bindShadowMap()
}

func (s *StylizedScene) bindShadowMap() {
	s.setInt("shadowsEnabled", 1)
	s.setFloat("shadowTexelSize", 1/float32(shadowMapSize))
	if location, ok := s.locations["shadowMap"]; ok {
		rl.SetShaderValueTexture(s.shader, location, s.shadowTarget.Depth)
	}
}

func (s *StylizedScene) RenderShadows(snapshot protocol.Snapshot, target rl.Vector3) {
	if !s.shadowsEnabled {
		return
	}
	s.bindShadowMap()
	const extent = float32(22)
	lightDirection := rl.Vector3Normalize(rl.Vector3{X: -.48, Y: -1, Z: -.32})
	lightPosition := rl.Vector3Subtract(target, rl.Vector3Scale(lightDirection, 26))
	lightCamera := rl.NewCamera3D(lightPosition, target, rl.Vector3{Y: 1}, extent*2, rl.CameraOrthographic)
	initialView := rl.GetCameraMatrix(lightCamera)
	viewTarget := rl.Vector3Transform(target, initialView)
	texelSize := extent * 2 / float32(shadowMapSize)
	viewTarget.X = float32(math.Floor(float64(viewTarget.X/texelSize))) * texelSize
	viewTarget.Y = float32(math.Floor(float64(viewTarget.Y/texelSize))) * texelSize
	snappedTarget := rl.Vector3Transform(viewTarget, rl.MatrixInvert(initialView))
	lightCamera.Target = snappedTarget
	lightCamera.Position = rl.Vector3Subtract(snappedTarget, rl.Vector3Scale(lightDirection, 26))
	lightView := rl.GetCameraMatrix(lightCamera)
	lightProjection := rl.MatrixOrtho(-extent, extent, -extent, extent, .01, 1000)
	lightMatrix := rl.MatrixMultiply(lightView, lightProjection)

	s.shadowPass = true
	s.shadowDraws = 0
	rl.BeginTextureMode(s.shadowTarget)
	rl.ClearBackground(color.RGBA{R: 255, G: 255, B: 255, A: 255})
	rl.BeginMode3D(lightCamera)
	s.DrawDungeon(snapshot, target)
	for _, fountain := range snapshot.Fountains {
		if s.visible(fountain.Position, 2, target) {
			s.DrawFountain(fountain)
		}
	}
	for _, enemy := range snapshot.Enemies {
		if s.visible(enemy.Position, 1, target) {
			s.DrawEnemy(enemy)
		}
	}
	for _, player := range snapshot.Players {
		if s.visible(player.Position, 1, target) {
			s.DrawPlayer(player, snapshot.Tick)
		}
	}
	rl.EndMode3D()
	rl.EndTextureMode()
	s.shadowPass = false
	if location, ok := s.locations["lightMatrix"]; ok {
		rl.SetShaderValueMatrix(s.shader, location, lightMatrix)
	}
}

func (s *StylizedScene) closeShadowResources() {
	if s.depthMaterial.Maps != nil {
		unloadMaterialPreservingShader(s.depthMaterial)
	}
	if s.shadowTarget.ID != 0 {
		rl.UnloadRenderTexture(s.shadowTarget)
	}
	if rl.IsShaderValid(s.depthShader) {
		rl.UnloadShader(s.depthShader)
	}
}
