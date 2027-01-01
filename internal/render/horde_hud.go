package render

import (
	"fmt"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type liveHordeStatus struct {
	title, line string
	warning     bool
}

// Use actual public activity only. A scheduled wave can be delayed by occupied
// spawn points or surviving foes, so never display a guessed countdown or
// expose the hidden encounter plan.
func hordeHUD(s p.Snapshot, roomID p.RoomID) (liveHordeStatus, bool) {
	v := s.Wave
	if roomID == "" || roomID != v.RoomID {
		return liveHordeStatus{}, false
	}
	var room *p.RoomState
	for i := range s.Rooms {
		if s.Rooms[i].ID == roomID && s.Rooms[i].Visited {
			room = &s.Rooms[i]
			break
		}
	}
	if room == nil {
		return liveHordeStatus{}, false
	}
	title := altarText("Horde", "Орда")
	if v.Number > 0 {
		title += fmt.Sprintf(altarText(" · Wave %d", " · Волна %d"), v.Number)
	}
	status := liveHordeStatus{title: title}
	if v.Phase == p.WaveComplete {
		status.line = altarText("All waves cleared", "Все волны отбиты")
		return status, true
	}
	if room.State != "active" {
		return liveHordeStatus{}, false
	}
	switch v.Phase {
	case p.WavePause, p.WaveWarning:
		status.line = altarText("Reinforcements incoming", "Готовьтесь: подкрепление")
		status.warning = true
	case p.WaveActive:
		rising := false
		for _, e := range s.Enemies {
			if e.RoomID == roomID && !e.Dead && e.State == p.Emerging {
				rising = true
				break
			}
		}
		if rising {
			status.line = altarText("Enemies rising", "Враги поднимаются")
			if v.Number > 1 {
				status.line = altarText("Reinforcements rising", "Подкрепление поднимается")
			}
			status.warning = true
		} else if room.EnemiesLeft > 0 {
			status.line = fmt.Sprintf(altarText("Enemies in the room: %d", "Врагов в зале: %d"), room.EnemiesLeft)
		} else {
			status.line = altarText("Reinforcements incoming", "Готовьтесь: подкрепление")
			status.warning = true
		}
	default:
		if v.Number != 0 {
			return liveHordeStatus{}, false
		}
		status.line = altarText("Prepare for the horde", "Готовьтесь к орде")
		status.warning = true
	}
	return status, true
}

func (r *Renderer) campaignHordeHUD(s p.Snapshot, roomID p.RoomID) (liveHordeStatus, bool) {
	// The client installs PublicMap, which intentionally does not carry the
	// server-only maze flag. Welcome.Mode is the actual public campaign mode.
	if r.Run.Mode != "maze" || s.Victory || s.Defeat || s.WaitingHost != 0 || s.King != nil || s.Lich != nil {
		return liveHordeStatus{}, false
	}
	return hordeHUD(s, roomID)
}

// The combat label planner reserves exactly the same panel rectangle.
func (v liveHordeStatus) bounds(screenW int32) rl.Rectangle {
	width := min(max(textWidth(v.title, 16), textWidth(v.line, 15))+26, screenW-32)
	return rl.NewRectangle(float32(screenW-width-16), 134, float32(width), 43)
}

func (r *Renderer) drawHordeHUD(s p.Snapshot, roomID p.RoomID) {
	view, ok := r.campaignHordeHUD(s, roomID)
	if !ok {
		return
	}
	edge, tint := uiBronze, bone
	if view.warning {
		edge, tint = rgb(0xd99556), rgb(0xffcb91)
	}
	bounds := view.bounds(int32(rl.GetScreenWidth()))
	x, y, width := int32(bounds.X), int32(bounds.Y), int32(bounds.Width)
	panel(x, y, width, 43, edge)
	if view.warning {
		rl.DrawRectangle(x+2, y+2, 3, 39, edge)
	}
	rewardLine(view.title, x+width/2, y+4, width-20, 16, gold)
	rewardLine(view.line, x+width/2, y+23, width-20, 15, tint)
}
