package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"slices"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// A local visibility aid for the viewed hero, never a camera or gameplay
// change. Only the upper stone of the subject's own public combat room is
// eligible; the opaque footing and all gate leaves keep their actual
// traversability legible.
const foregroundRadius = float32(2.15)

type foregroundReveal struct {
	room      *dungeon.Room
	subject   p.EntityID
	strength  float32
	mask      [4]float32 // framebuffer pixel centre (bottom origin), radii
	plane     [4]float32 // camera-facing normal, subject depth
	projected bool
}

func foregroundSubject(s p.Snapshot, local p.PlayerState, layout *dungeon.Dungeon, suppressed bool) (*dungeon.Room, p.PlayerState, bool) {
	// In particular, do not reveal an unvisited threshold, transit, a
	// training setup, or the authored boss environment.
	if suppressed || layout == nil || local.ID == 0 || s.Victory || s.Defeat || s.WaitingHost != 0 ||
		s.WaitingForReward || s.Training.Epoch != 0 || s.King != nil || s.Lich != nil {
		return nil, p.PlayerState{}, false
	}
	viewed := spectator(s, local)
	if viewed.ID == 0 || viewed.Dead {
		return nil, p.PlayerState{}, false
	}
	room := layout.Room(viewed.RoomID)
	if room == nil || !room.Visited || !room.Bounds.Contains(viewed.Position) {
		return nil, p.PlayerState{}, false
	}
	for _, state := range s.Rooms {
		if state.ID == viewed.RoomID {
			if !state.Visited || state.Boss != "" {
				return nil, p.PlayerState{}, false
			}
			return room, viewed, state.State == dungeon.RoomActive
		}
	}
	return nil, p.PlayerState{}, false
}

func (v *foregroundReveal) update(s p.Snapshot, local p.PlayerState, layout *dungeon.Dungeon, suppressed, reduced bool, dt float32) p.PlayerState {
	room, viewed, active := foregroundSubject(s, local, layout, suppressed)
	if room == nil {
		*v = foregroundReveal{}
		return viewed
	}
	if v.room != room || v.subject != viewed.ID {
		// Never carry the previous hero's opening into another room,
		// into a passage, or across a spectator target change.
		*v = foregroundReveal{room: room, subject: viewed.ID}
	}
	v.projected = false
	// Reduce motion keeps the spatial aid, but removes its temporal tween.
	// Ordinary motion has a short reveal/restore, never a camera jump.
	if reduced {
		v.strength = 0
		if active {
			v.strength = 1
		}
	} else if finiteForeground(dt) {
		dt = min(float32(.1), max(float32(0), dt))
		if active {
			v.strength = min(1, v.strength+dt/.11)
		} else {
			v.strength = max(0, v.strength-dt/.22)
		}
	}
	return viewed
}

func (v foregroundReveal) wall(bounds dungeon.Rect, corridor, shadow bool) bool {
	return v.projected && v.strength > 0 && v.room != nil && v.room.Visited && v.room.Bounds == bounds && !corridor && !shadow
}

func (v foregroundReveal) door(id string, theme p.EnemyKind, shadow bool) bool {
	return v.projected && v.strength > 0 && v.room != nil && v.room.Visited && !shadow && theme == "" &&
		slices.Contains(v.room.DoorIDs, id)
}

func finiteForeground(x float32) bool { return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) }

var foregroundCircle = func() [16]p.Vec2 {
	var circle [16]p.Vec2
	for i := range circle {
		a := 2 * math.Pi * float64(i) / float64(len(circle))
		circle[i] = p.Vec2{X: foregroundRadius * float32(math.Cos(a)), Y: foregroundRadius * float32(math.Sin(a))}
	}
	return circle
}()

// Project using the real active GL modelview/projection (not a second,
// approximate isometric camera). Framebuffer coordinates also cover HiDPI;
// the actual projected body/ground disc scales with the user's zoom.
func (v *foregroundReveal) project(viewed p.PlayerState, camera rl.Camera3D, viewProjection rl.Matrix, width, height int32) {
	v.projected = false
	if v.strength <= 0 || v.room == nil || viewed.ID != v.subject || width <= 0 || height <= 0 {
		return
	}
	w, h := float32(width), float32(height)
	loX, loY, hiX, hiY := w*100, h*100, -w*100, -h*100
	m := viewProjection
	extend := func(q point3) bool {
		x := m.M0*q.X + m.M4*q.Y + m.M8*q.Z + m.M12
		y := m.M1*q.X + m.M5*q.Y + m.M9*q.Z + m.M13
		depth := m.M3*q.X + m.M7*q.Y + m.M11*q.Z + m.M15
		if depth <= .0001 || !finiteForeground(x) || !finiteForeground(y) || !finiteForeground(depth) {
			return false
		}
		x, y = (x/depth+1)*w*.5, (y/depth+1)*h*.5
		if !finiteForeground(x) || !finiteForeground(y) {
			return false
		}
		loX, loY, hiX, hiY = min(loX, x), min(loY, y), max(hiX, x), max(hiY, y)
		return true
	}
	for _, y := range [...]float32{0, .96, 1.8} {
		if !extend(worldPosition(viewed.Position, y)) {
			return
		}
	}
	for _, delta := range foregroundCircle {
		if !extend(worldPosition(viewed.Position.Add(delta), .14)) {
			return
		}
	}
	if hiX < 0 || hiY < 0 || loX > w || loY > h {
		return // not a visible subject of this viewport
	}
	axis := rl.Vector3Subtract(camera.Position, camera.Target)
	length := rl.Vector3Length(axis)
	if length <= .001 || !finiteForeground(length) {
		return
	}
	axis = rl.Vector3Scale(axis, 1/length)
	pivot := worldPosition(viewed.Position, .35)
	depth := rl.Vector3DotProduct(axis, pivot)
	if !finiteForeground(depth) {
		return
	}
	v.mask = [4]float32{(loX + hiX) / 2, (loY + hiY) / 2, max(h*.0333, (hiX-loX)/2+h*.018), max(h*.0333, (hiY-loY)/2+h*.018)}
	v.plane = [4]float32{axis.X, axis.Y, axis.Z, depth}
	v.projected = true
}

// Shader state is scoped to the precise colour submissions. Mask/plane
// uniforms are uploaded once for the frame, and the small mode uniform is
// restored immediately after each permitted sweep/stone post. If uniforms
// aren't available, leave the original geometry opaque.
// Native uniform arguments share a single pointer-free backing allocation
// per shader. It cannot contain a Go room pointer and does not allocate new
// slices/arrays on every foreground wall or post submission.
type foregroundPayload struct {
	mask, plane [4]float32
	cut         [2]float32
}

type foregroundUniforms struct {
	shader           rl.Shader
	mask, plane, cut int32
	payload          *foregroundPayload
	valid            bool
}

func makeForegroundUniforms(shader rl.Shader) foregroundUniforms {
	u := foregroundUniforms{shader: shader}
	if rl.IsShaderValid(shader) {
		u.mask = rl.GetShaderLocation(shader, "foregroundMask")
		u.plane = rl.GetShaderLocation(shader, "foregroundPlane")
		u.cut = rl.GetShaderLocation(shader, "foregroundCut")
		u.valid = u.mask >= 0 && u.plane >= 0 && u.cut >= 0
		if u.valid {
			u.payload = &foregroundPayload{}
		}
	}
	return u
}

func (u foregroundUniforms) prepare(v foregroundReveal) {
	if u.valid && v.projected && v.strength > 0 {
		u.payload.mask, u.payload.plane = v.mask, v.plane
		rl.SetShaderValue(u.shader, u.mask, u.payload.mask[:], rl.ShaderUniformVec4)
		rl.SetShaderValue(u.shader, u.plane, u.payload.plane[:], rl.ShaderUniformVec4)
	}
}

func (u foregroundUniforms) begin(v foregroundReveal, outerArch bool) bool {
	if !u.valid || !v.projected || v.strength <= 0 {
		return false
	}
	u.payload.cut = [2]float32{v.strength, 0}
	if outerArch {
		u.payload.cut[1] = 1
	}
	rl.SetShaderValue(u.shader, u.cut, u.payload.cut[:], rl.ShaderUniformVec2)
	return true
}

func (u foregroundUniforms) end(enabled bool) {
	if enabled {
		u.payload.cut = [2]float32{}
		rl.SetShaderValue(u.shader, u.cut, u.payload.cut[:], rl.ShaderUniformVec2)
	}
}

// Use one fragment rule in both graphics modes. A completely clear centre
// keeps the warning and silhouette crisp; the static screen-door feather
// writes depth only for remaining actual stone fragments. All shadow draws
// use their original depth shader and complete, unmodified meshes.
const foregroundRevealGLSL = `
uniform vec4 foregroundMask;
uniform vec4 foregroundPlane;
uniform vec2 foregroundCut;
bool foregroundHidden(float localX) {
    if (foregroundCut.x <= 0.0 || fragWorldPosition.y <= 0.365) return false;
    if (foregroundCut.y > 0.5 && abs(localX) <= 1.95) return false;
    vec2 delta = (gl_FragCoord.xy-foregroundMask.xy)/foregroundMask.zw;
    float amount = foregroundCut.x*(1.0-smoothstep(0.94,1.56,length(delta)));
    amount *= smoothstep(0.03,0.30,dot(fragWorldPosition,foregroundPlane.xyz)-foregroundPlane.w);
    ivec2 pix = ivec2(gl_FragCoord.xy)&3;
    const float bayer[16] = float[16](0,8,2,10,12,4,14,6,3,11,1,9,15,7,13,5);
    return (bayer[pix.x+pix.y*4]+0.5)/16.0 < amount;
}
`

// Called inside the real colour camera, after light/exploration has received
// the authoritative snapshot. Never set visibility uniforms in shadow pass.
func (r *Renderer) prepareForegroundReveal(s p.Snapshot, local p.PlayerState, modal bool, dt float32) {
	// Match the existing interaction/caption suppression: no reveal behind
	// a menu, chest, map, loading overlay or fading input-capturing modal.
	suppressed := modal || r.PortalBusy() || r.chart.open || r.HideInteraction ||
		r.HideRunDialogs || r.chest.room != "" || UIBlocksAttack()
	viewed := r.foreground.update(s, local, r.dungeon, suppressed, motion.reduced, dt)
	if r.foreground.strength > 0 && !rl.IsStereoRenderEnabled() && rl.GetMatrixTransform() == rl.MatrixIdentity() {
		vp := rl.MatrixMultiply(rl.GetMatrixModelview(), rl.GetMatrixProjection())
		r.foreground.project(viewed, r.camera, vp, int32(rl.GetRenderWidth()), int32(rl.GetRenderHeight()))
	}
	if r.stylized != nil {
		r.stylized.foreground = r.foreground
		r.stylized.foregroundUniforms.prepare(r.foreground)
	} else {
		r.geometry.foregroundUniforms.prepare(r.foreground)
	}
}
