package network

import (
	"crypto/rand"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"encoding/binary"
	"log"
	"sort"
	"strings"
	"time"
)

// Only the simulation loop mutates parties. Members include people choosing a hero.
type party struct {
	meta        protocol.Welcome
	description []byte
	pending     map[protocol.EntityID]protocol.ClassID
	id, host    protocol.EntityID
	limit       int
	members     map[protocol.EntityID]string
	roster      map[string]protocol.ClassID
	world       *simulation.World
	started     bool
	emptySince  time.Time
}

func (p *party) info() protocol.LobbyInfo {
	info := protocol.LobbyInfo{ID: p.id, Host: p.members[p.host], Limit: p.limit, Count: len(p.members), Started: p.started}
	for _, class := range p.pending {
		info.Taken = append(info.Taken, class)
	}
	for _, player := range p.world.Players {
		info.Taken = append(info.Taken, player.Class)
	}
	return info
}

func (s *Server) leave(id protocol.EntityID) {
	p := s.membership[id]
	if p == nil {
		return
	}
	delete(s.membership, id)
	delete(p.members, id)
	delete(p.pending, id)
	if player := p.world.Players[id]; player != nil && !p.started {
		delete(p.roster, player.Name)
	}
	p.world.RemovePlayer(id)
	if len(p.members) == 0 {
		if p.started && !p.world.Defeat && !p.world.Victory {
			p.emptySince = time.Now()
			p.host = 0
		} else {
			delete(s.rooms, p.id)
		}
		return
	}
	if p.host == id {
		p.host = 0
		for member := range p.members {
			if p.host == 0 || member < p.host {
				p.host = member
			}
		}
	}
}

func reject(reason string) protocol.Message {
	return protocol.Message{Kind: protocol.MessageError, Error: reason}
}

func (s *Server) prepareParty() (*party, error) {
	layout, seed := s.layout, s.seed
	meta := protocol.Welcome{Mode: "standard", Schema: dungeon.SchemaVersion, Generator: dungeon.GeneratorVersion}
	if s.generated {
		if s.autoSeed {
			seed = s.nextSeed.Add(1)
		}
		g, err := dungeon.Generate(seed)
		if err != nil {
			return nil, err
		}
		layout, seed = g.Layout, g.Seed
		meta.Mode, meta.Attempt, meta.Fallback = "generated", g.Attempt, g.Fallback
		if g.Fallback {
			log.Printf("seed=%d fallback to Standard: %v", seed, g.Rejections)
		}
	}
	world, err := simulation.NewWorldWithLayout(seed, layout)
	if err != nil {
		return nil, err
	}
	data, hash, err := world.Dungeon.Public().Encode()
	if err != nil {
		return nil, err
	}
	var run uint64
	if err = binary.Read(rand.Reader, binary.BigEndian, &run); err != nil {
		return nil, err
	}
	world.Dungeon.SetStartLocked(true)
	meta.RunID, meta.Seed, meta.MapHash = run, world.Seed(), hash
	return &party{world: world, description: data, meta: meta, pending: make(map[protocol.EntityID]protocol.ClassID), members: make(map[protocol.EntityID]string), roster: make(map[string]protocol.ClassID)}, nil
}

func (s *Server) lobbyRequest(id protocol.EntityID, req protocol.Message) protocol.Message {
	var prepared *party
	if req.Kind == protocol.MessageCreate {
		var err error
		prepared, err = s.prepareParty()
		if err != nil {
			return reject("Invalid dungeon: " + err.Error())
		}
	}
	return s.admit(id, req, prepared)
}

func (s *Server) admit(id protocol.EntityID, req protocol.Message, prepared *party) protocol.Message {
	if req.Kind == protocol.MessageReady {
		p := s.membership[id]
		if p == nil || p.pending[id] == "" || req.RunID != p.meta.RunID || req.MapHash != p.meta.MapHash {
			return reject("invalid map acknowledgement")
		}
		name, class := p.members[id], p.pending[id]
		if err := p.world.AddPlayer(id, name, class); err != nil {
			return reject(err.Error())
		}
		delete(p.pending, id)
		p.roster[name] = class
		snap := personalSnapshot(p.snapshot(), id)
		return protocol.Message{Kind: protocol.MessageSnapshot, Snapshot: &snap}
	}
	if req.Hello == nil || req.Hello.Protocol != protocol.Version {
		return reject("protocol version mismatch")
	}
	p := s.membership[id]
	name := strings.TrimSpace(req.Hello.Name)
	reply := protocol.Message{Kind: protocol.MessageLobbies}
	switch req.Kind {
	case protocol.MessageLeave:
		s.leave(id)
		p = nil
		fallthrough
	case protocol.MessageList:
		if p == nil {
			for _, room := range s.rooms {
				if !room.started || (room.roster[name] != "" && !room.world.Defeat && !room.world.Victory) {
					reply.Lobbies = append(reply.Lobbies, room.info())
				}
			}
			sort.Slice(reply.Lobbies, func(i, j int) bool { return reply.Lobbies[i].ID < reply.Lobbies[j].ID })
		}
	case protocol.MessageCreate, protocol.MessageEnter:
		if p != nil {
			return reject("Already in a lobby")
		}
		if name == "" || len(name) > 24 {
			return reject("name must contain 1-24 bytes")
		}
		if req.Kind == protocol.MessageCreate {
			if req.Lobby.Limit < 1 || req.Lobby.Limit > protocol.MaxParty {
				return reject("Invalid party size")
			}
			s.nextLobby++
			p = prepared
			p.id, p.host, p.limit = s.nextLobby, id, req.Lobby.Limit
			s.rooms[p.id] = p
			log.Printf("lobby=%d run=%x mode=%s seed=%d generator=%d schema=%d attempt=%d fallback=%t sha256=%x", p.id, p.meta.RunID, p.meta.Mode, p.meta.Seed, p.meta.Generator, p.meta.Schema, p.meta.Attempt, p.meta.Fallback, p.meta.MapHash)
		} else {
			p = s.rooms[req.Lobby.ID]
			if p == nil || (p.started && p.roster[name] == "") {
				return reject("Lobby unavailable")
			}
			if len(p.members) >= p.limit {
				return reject("Lobby full")
			}
			for _, other := range p.members {
				if strings.EqualFold(name, other) {
					return reject("name is already in use")
				}
			}
		}
		if p.host == 0 {
			p.host = id
		}
		p.members[id] = name
		s.membership[id] = p
	case protocol.MessageHello:
		if p == nil || p.members[id] != name {
			return reject("Lobby unavailable")
		}
		class, err := protocol.ParseClass(req.Hello.Class)
		if err != nil {
			return reject(err.Error())
		}
		if locked := p.roster[name]; locked != "" && locked != class {
			return reject("Return with your original class")
		}
		for owner, taken := range p.roster {
			if owner != name && taken == class {
				return reject("Class taken")
			}
		}
		for _, taken := range p.pending {
			if taken == class {
				return reject("Class taken")
			}
		}
		p.pending[id] = class
		meta := p.meta
		meta.ClientID, meta.PlayerID = id, id
		return protocol.Message{Kind: protocol.MessageWelcome, Welcome: &meta, Map: p.description}
	default:
		return reject("Unknown request")
	}
	if p != nil {
		reply.Lobby = p.info()
	}
	return reply
}
