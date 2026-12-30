package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

type cryptKeyFixture struct {
	w                           *World
	king, lich, approach, altar *d.Room
	gate, altarGate             *d.Door
}

func newCryptKeyFixture(t *testing.T, party bool) cryptKeyFixture {
	t.Helper()
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	if err = w.AddPlayer(1, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if party {
		if err = w.AddPlayer(2, "Scout", p.Ranger); err != nil {
			t.Fatal(err)
		}
	}
	f := cryptKeyFixture{w: w, king: w.Dungeon.Room("morgrave")}
	for _, r := range w.Dungeon.Rooms {
		if r.Role == d.RoleFinal {
			f.lich = r
			break
		}
	}
	for _, edge := range w.Dungeon.Neighbors(f.lich.ID) {
		f.approach = w.Dungeon.Room(edge.To)
		f.gate = w.Dungeon.Doors[edge.Exit]
	}
	for _, edge := range w.Dungeon.Neighbors(f.king.ID) {
		r := w.Dungeon.Room(edge.To)
		if r.Role == d.RoleAltar {
			f.altar = r
			f.altarGate = w.Dungeon.Doors[edge.Exit]
		}
	}
	if f.gate == nil || f.altarGate == nil || !f.gate.KeySealed() || !f.gate.Blocked() || w.Snapshot().CryptKey != nil {
		t.Fatal("new campaign lacked genuine crypt requirement")
	}
	return f
}
func keyDoorSnapshot(s p.Snapshot, id string) p.DoorState {
	for _, door := range s.Doors {
		if door.ID == id {
			return door
		}
	}
	return p.DoorState{}
}
func (f cryptKeyFixture) startMorgrave(t *testing.T) {
	t.Helper()
	w := f.w
	// Only the predecessor is established as cleared fixture setup;
	// actual actor spawn, room entry and every boss/key action are real.
	clearedBossApproachFixture(t, w, f.king)
	h := w.Players[1]
	h.Position = f.king.Bounds.Center().Add(p.Vec2{X: 5})
	h.RoomID = f.king.ID
	w.Step(config.FixedDelta)
	if w.king == nil || w.king.boss.Kind != p.Morgrave || f.king.State != d.RoomActive || !f.altarGate.Blocked() {
		t.Fatal("actual Morgrave encounter did not start")
	}
}
func (f cryptKeyFixture) killMorgrave(t *testing.T, death p.Vec2) p.CryptKeyState {
	t.Helper()
	w := f.w
	// Keep living heroes away from the contact point to observe the
	// genuine world drop before the independent proximity pickup.
	for i, h := range w.sortedPlayers() {
		h.Position = f.king.Bounds.Center().Add(p.Vec2{X: 6, Y: float32(i) * 2.1})
		h.RoomID = f.king.ID
		h.Input.Move = p.Vec2{}
	}
	w.king.boss.Position = death
	w.damageEnemy(w.king.boss, 999999, 1)
	w.Step(config.FixedDelta)
	s := w.Snapshot()
	if w.Victory || f.king.State != d.RoomCleared || s.CryptKey == nil || s.CryptKey.Collected || s.CryptKey.RoomID != f.king.ID || f.altarGate.Blocked() || !f.gate.KeySealed() {
		t.Fatal("real death did not drop key or unlocked wrong gate", s.CryptKey, f.king.State, w.Victory)
	}
	return *s.CryptKey
}

func TestCryptKeyRealDropSharedPickupAndGate47d(t *testing.T) {
	f := newCryptKeyFixture(t, true)
	w := f.w
	// Door reason must never identify the undiscovered final leaf. Solid
	// physical collision is present before even the approach is seen.
	if door := keyDoorSnapshot(w.Snapshot(), f.gate.ID); !door.Closed || door.KeyLocked {
		t.Fatal("hidden gate leaked reason or opened", door)
	}
	f.approach.Visited = true
	f.approach.State = d.RoomCleared
	w.Dungeon.SetCampaignBossLocks()
	if door := keyDoorSnapshot(w.Snapshot(), f.gate.ID); !door.Closed || !door.KeyLocked {
		t.Fatal("discovered approach omitted key seal", door)
	}
	h := w.Players[1]
	h.Position = f.gate.Position.Sub(f.gate.Inward.Mul(2))
	h.RoomID = w.Dungeon.FindRoom(h.Position)
	if end := w.moveHero(h.Position, f.gate.Inward.Mul(4)); end.Sub(f.gate.Position).Dot(f.gate.Inward) >= 0 {
		t.Fatal("walking bypassed missing key")
	}
	path := w.dashPath(h.Position, f.gate.Inward)
	if path[len(path)-1].Sub(f.gate.Position).Dot(f.gate.Inward) >= 0 {
		t.Fatal("dash bypassed missing key")
	}
	h.Position = f.lich.Bounds.Center()
	h.RoomID = f.lich.ID
	w.RemovePlayer(1)
	if err := w.AddPlayer(3, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if f.lich.Bounds.Contains(w.Players[3].Position) || w.lich != nil {
		t.Fatal("stale reconnect entered without key")
	}
	// Keep original fixture ID for the actual kill call.
	w.RemovePlayer(3)
	if err := w.AddPlayer(1, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	f.startMorgrave(t)
	death := f.king.Bounds.Center()
	key := f.killMorgrave(t, death)
	if key.Position != death || key.DropTick != w.Tick {
		t.Fatal("safe death position/tick not retained", key, death, w.Tick)
	}
	// A copied snapshot is immutable across collection/reconnect. No
	// time limit or later combat cleanup removes the dropped key.
	before := w.Snapshot()
	for i := 0; i < 180; i++ {
		w.Step(config.FixedDelta)
	}
	if got := w.Snapshot().CryptKey; got == nil || *got != key {
		t.Fatal("world key despawned or changed before pickup", got, key)
	}
	// Ghosts and dead heroes do not collect even at the exact position.
	fake := &Player{ID: 99, Position: key.Position, RoomID: key.RoomID}
	if w.collectCryptKeyAt(fake, key.Position) {
		t.Fatal("ghost collected campaign key")
	}
	dead := w.Players[1]
	dead.Position = key.Position
	dead.RoomID = key.RoomID
	w.damagePlayer(dead, 10000)
	w.Step(config.FixedDelta)
	if w.Snapshot().CryptKey.Collected {
		t.Fatal("dead hero collected key")
	}
	// The surviving ally acquires the shared entitlement; the protected
	// altar stays unused, and an independent prerequisite can still seal
	// the gate even after the key is owned.
	f.approach.Visited = false
	w.Dungeon.SetCampaignBossLocks()
	ally := w.Players[2]
	ally.Position = key.Position.Add(p.Vec2{X: .8})
	ally.RoomID = key.RoomID
	w.Step(config.FixedDelta)
	after := w.Snapshot()
	if after.CryptKey == nil || !after.CryptKey.Collected || after.CryptKey.CollectTick != w.Tick || before.CryptKey.Collected || !f.gate.KeySealed() || !f.gate.Blocked() {
		t.Fatal("shared pickup lost independent approach seal", after.CryptKey, before.CryptKey)
	}
	f.approach.Visited = true
	w.Dungeon.SetCampaignBossLocks()
	open := func() error {
		return w.ApplyAction(ally.ID, p.Action{Kind: p.ActionOpenCrypt, Sequence: ally.LastActionSequence + 1})
	}
	if !f.gate.Blocked() || open() == nil {
		t.Fatal("remote gate opening")
	}
	ally.Position = f.gate.Position.Sub(f.gate.Inward.Mul(1.35))
	if !w.canOpenCrypt(ally) || open() != nil || open() == nil {
		t.Fatal("manual crypt interaction")
	}
	if f.gate.Blocked() || w.awakeningFor(ally) != nil || f.altar.Visited {
		t.Fatal("key did not independently release Lich, or forced altar choice")
	}
	ally.Offer.Token = 741
	w.syncRewardLocks()
	if !f.gate.Blocked() || f.gate.KeySealed() {
		t.Fatal("key overrode ordinary reward gate")
	}
	ally.Offer.Token = 0
	w.syncRewardLocks()
	w.RemovePlayer(2)
	if err := w.AddPlayer(4, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	if k := w.Snapshot().CryptKey; k == nil || !k.Collected {
		t.Fatal("party key lost through reconnect")
	}
	ally = w.Players[4]
	ally.Position = f.gate.Position.Add(f.gate.Inward.Mul(1.7))
	ally.RoomID = f.lich.ID
	w.Step(config.FixedDelta)
	if f.lich.State != d.RoomActive || w.lich == nil || w.king != nil || !f.gate.Blocked() {
		t.Fatal("real Lich encounter failed after shared key and predecessor")
	}
	var drops, pickups int
	for _, e := range w.DrainEvents() {
		if e.Text == "Morgrave dropped the crypt key." {
			drops++
		}
		if e.Text == "The party obtained the crypt key." {
			pickups++
		}
	}
	if drops != 1 || pickups != 1 {
		t.Fatal("duplicate/missing key lifecycle events", drops, pickups)
	}
}

func TestCryptKeyWallSafetyAndActualDash47d(t *testing.T) {
	f := newCryptKeyFixture(t, false)
	w := f.w
	f.startMorgrave(t)
	// An invalid death position right inside a rim memorial is repaired
	// to nearby actual player-sized floor, never inside wall/obstacle.
	var invalid p.Vec2
	for _, prop := range w.Dungeon.Props {
		if prop.Kind == d.KnightMemorial && f.king.Bounds.Contains(prop.Position) {
			invalid = prop.Position
			break
		}
	}
	if invalid == (p.Vec2{}) || w.Dungeon.CanOccupy(invalid, config.PlayerRadius) {
		t.Fatal("missing actual rim collision fixture")
	}
	key := f.killMorgrave(t, invalid)
	if key.Position == invalid || key.Position.Distance(invalid) > 2.0 || !f.king.Bounds.Contains(key.Position) || !w.Dungeon.CanOccupy(key.Position, config.PlayerRadius) || !w.clearOfDoors(key.Position, f.king) {
		t.Fatal("key lost at rim/wall", key.Position, invalid)
	}
	// The true pickup radius and wall clipping are independent of merely
	// crossing a nearby world coordinate in some other room.
	h := w.Players[1]
	h.Position = f.king.Bounds.Center()
	h.RoomID = f.king.ID
	if w.collectCryptKeyAt(h, h.Position) {
		t.Fatal("picked up a distant key")
	}
	h.Position = key.Position
	h.RoomID = f.king.ID
	w.Step(config.FixedDelta)
	if !w.Snapshot().CryptKey.Collected {
		t.Fatal("safe repositioned key not collectible")
	}

	f = newCryptKeyFixture(t, false)
	w = f.w
	f.startMorgrave(t)
	key = f.killMorgrave(t, f.king.Bounds.Center())
	h = w.Players[1]
	h.Position = key.Position.Sub(p.Vec2{X: 2})
	h.RoomID = f.king.ID
	h.Aim = p.Vec2{X: 1}
	// Both ends of the real dash are beyond pickup distance; only the
	// actual collision-clipped swept path can collect the key.
	if err := w.dash(h); err != nil {
		t.Fatal(err)
	}
	if h.Position.Distance(key.Position) <= config.CryptKeyPickupRadius || !w.Snapshot().CryptKey.Collected {
		t.Fatal("real dash contact did not collect, or test failed to overshoot", h.Position, key)
	}
}

func TestCryptKeyNeverFromWipeOrTraining47d(t *testing.T) {
	f := newCryptKeyFixture(t, false)
	w := f.w
	f.startMorgrave(t)
	w.damagePlayer(w.Players[1], 99999)
	w.Step(config.FixedDelta)
	if !w.Defeat || w.Snapshot().CryptKey != nil || !f.gate.KeySealed() {
		t.Fatal("wipe manufactured crypt key")
	}
	// Simultaneous kill/wipe: a disconnected surviving save does not
	// rescue the connected-party wipe under the existing world policy.
	f = newCryptKeyFixture(t, true)
	w = f.w
	f.startMorgrave(t)
	w.RemovePlayer(2)
	w.damagePlayer(w.Players[1], 99999)
	w.damageEnemy(w.king.boss, 999999, 2) // a final already-fired hit
	w.Step(config.FixedDelta)
	if w.Snapshot().CryptKey != nil || !f.gate.KeySealed() {
		t.Fatal("simultaneous connected wipe minted key from a saved disconnect")
	}
	w.Step(config.FixedDelta)
	if !w.Defeat || w.Snapshot().CryptKey != nil {
		t.Fatal("terminal wipe minted key")
	}

	// A genuine training kill is intentionally not a campaign key source.
	practice := layoutWorld(t, 15, d.TrainingLayout(15))
	practice.EnableTraining("off")
	if err := practice.AddPlayer(1, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	room := practice.Dungeon.Room("king")
	hero := practice.Players[1]
	hero.Position = room.Bounds.Center().Add(p.Vec2{Y: 6})
	hero.RoomID = room.ID
	practice.Step(config.FixedDelta)
	if practice.king == nil {
		t.Fatal("training did not spawn actual boss")
	}
	practice.damageEnemy(practice.king.boss, 999999, 1)
	practice.Step(config.FixedDelta)
	if practice.Snapshot().CryptKey != nil || practice.Dungeon.CampaignCryptKeyRequired() {
		t.Fatal("training kill leaked campaign key")
	}
}
