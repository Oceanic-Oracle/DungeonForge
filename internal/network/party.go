package network

import (
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"sort"
	"strings"
	"time"
)

// Only the simulation loop mutates parties. Members include people choosing a hero.
type party struct {
	id, host   protocol.EntityID
	limit      int
	members    map[protocol.EntityID]string
	roster     map[string]protocol.ClassID
	world      *simulation.World
	started    bool
	emptySince time.Time
}

func (p *party) info() protocol.LobbyInfo {
	info := protocol.LobbyInfo{ID: p.id, Host: p.members[p.host], Limit: p.limit, Count: len(p.members), Started: p.started}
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

func (s *Server) lobbyRequest(id protocol.EntityID, req protocol.Message) protocol.Message {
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
			p = &party{id: s.nextLobby, host: id, limit: req.Lobby.Limit, members: make(map[protocol.EntityID]string), roster: make(map[string]protocol.ClassID), world: simulation.NewWorld(s.seed)}
			p.world.Dungeon.Doors["start_out"].Closed = true
			s.rooms[p.id] = p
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
		if err = p.world.AddPlayer(id, name, class); err != nil {
			return reject(err.Error())
		}
		p.roster[name] = class
		return protocol.Message{Kind: protocol.MessageWelcome, Welcome: &protocol.Welcome{ClientID: id, PlayerID: id, Seed: p.world.Seed()}}
	default:
		return reject("Unknown request")
	}
	if p != nil {
		reply.Lobby = p.info()
	}
	return reply
}
