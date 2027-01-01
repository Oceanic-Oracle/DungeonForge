package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const shadowMapSize = int32(1024)

// Toggling skips the entire depth pass. Keep an existing atlas until scene
// close so that reenabling it does not reload models or allocate another FBO.
// Scenes created with shadows off still allocate no shadow resources.
func (s *StylizedScene) setShadowsEnabled(enabled bool) {
	if s.shadowsEnabled == enabled {
		return
	}
	if enabled {
		if !s.shadowAttempted {
			s.shadowAttempted = true
			s.initShadowResources()
		} else {
			// The depth material is created only after the FBO is complete.
			s.shadowsEnabled = s.depthMaterial.Maps != nil
		}
		return
	}
	s.shadowsEnabled = false
	s.shadowDraws = 0
	s.setInt("shadowsEnabled", 0)
	rl.ActiveTextureSlot(shadowTextureSlot)
	rl.DisableTexture()
	rl.ActiveTextureSlot(0)
}

func (s *StylizedScene) initShadowResources() {
	if !rl.IsShaderValid(s.shader) {
		return
	}
	s.depthShader = rl.LoadShaderFromMemory(shadowVertexShader, shadowFragmentShader)
	s.depthMask = newRoomMask(s.depthShader)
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
	s.setInt("shadowsEnabled", 0)
	s.setFloat("shadowTexelSize", 1/float32(shadowMapSize))
}

// Keep the depth sampler outside the slots managed by DrawMesh and rlgl batches.
const shadowTextureSlot = 12

func (s *StylizedScene) RenderShadows(snapshot protocol.Snapshot, target rl.Vector3, geometry *PrimitiveGeometry) {
	if !s.shadowsEnabled {
		return
	}
	rl.ActiveTextureSlot(shadowTextureSlot)
	rl.DisableTexture()
	rl.ActiveTextureSlot(0)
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
	for _, p := range snapshot.Projectiles {
		if p.Kind == protocol.Net && s.visible(p.Position, 1, target) {
			drawNet(p)
		}
		if p.Kind == protocol.Arrow && !p.Hostile && s.cryptActors["ranger"] != nil && s.visible(p.Position, 1, target) {
			s.DrawProjectile(p)
		}
	}
	if snapshot.Curse.Open && s.visible(snapshot.Curse.Position, 2, target) {
		geometry.drawCursedBasin(snapshot.Curse.Position, s)
	}
	for _, fountain := range snapshot.Fountains {
		if s.dungeon.Lit(fountain.Position) && s.visible(fountain.Position, 2, target) {
			s.DrawFountain(fountain)
		}
	}
	drawGargArchitecture(geometry, s, s.dungeon, target)
	for _, enemy := range snapshot.Enemies {
		if !s.visible(enemy.Position, 1, target) {
			continue
		}
		if enemy.Kind == protocol.Morgrave || enemy.Kind == protocol.SummonAltar {
			drawKing(geometry, enemy, snapshot, s)
		} else if enemy.Kind == protocol.Lich || enemy.Kind == protocol.LichCrystal || enemy.Kind == protocol.LichPrison {
			if !enemy.Dead {
				drawLich(geometry, enemy, snapshot, s)
			}
		} else if enemy.Kind == protocol.LichAnchor {
			if !enemy.Dead {
				drawLichAnchor(geometry, enemy, snapshot, s)
			}
		} else if enemy.Kind == protocol.BoneRat || enemy.Kind == protocol.ExplodingSkull {
			if !enemy.Dead || enemy.Kind == protocol.BoneRat {
				drawSwarm(geometry, enemy, swarmTime(snapshot), s)
			}
		} else if enemy.Kind == protocol.CaveSpider {
			drawCaveSpider(geometry, enemy, swarmTime(snapshot), s)
		} else if enemy.Kind == protocol.Gargoyle {
			drawGargoyleInRoom(geometry, s, s.dungeon, enemy, swarmTime(snapshot))
		} else if enemy.Kind == protocol.BoneGolem {
			drawBoneGolem(geometry, enemy, swarmTime(snapshot), s)
		} else if enemy.Kind == protocol.Necromancer {
			drawNecromancer(geometry, enemy, swarmTime(snapshot), s)
		} else if enemy.Kind == protocol.Mimic {
			continue
		} else if enemy.Kind == protocol.Spirit {
			if !enemy.Dead && enemy.State != "veil" {
				drawSpirit(geometry, enemy, swarmTime(snapshot), s)
			}
		} else if enemy.Kind == protocol.Shieldbearer {
			drawShieldbearer(geometry, enemy, snapshot, s)
		} else if enemy.Kind == protocol.PossessedKnight {
			drawPossessedKnight(geometry, enemy, snapshot, s)
		} else if enemy.Kind == protocol.Spearman {
			drawSpearman(geometry, enemy, snapshot, s)
		} else if enemy.Kind == protocol.Ghoul || enemy.Kind == protocol.Zombie {
			drawUndead(geometry, enemy, swarmTime(snapshot), s)
		} else {
			s.DrawEnemy(enemy, snapshot)
		}
	}
	for _, player := range snapshot.Players {
		if player.Dead && transformed(snapshot, player.ID) {
			continue
		}
		if s.visible(player.Position, 1, target) {
			s.DrawPlayer(player, snapshot.Tick)
		}
	}
	rl.EndMode3D()
	rl.EndTextureMode()
	s.shadowPass = false
	s.setInt("shadowMap", shadowTextureSlot)
	s.setInt("shadowsEnabled", 1)
	rl.ActiveTextureSlot(shadowTextureSlot)
	rl.EnableTexture(s.shadowTarget.Depth.ID)
	rl.ActiveTextureSlot(0)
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
