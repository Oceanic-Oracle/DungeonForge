package main

import (
	p "dungeonforge/internal/protocol"
	"time"
)

// Lobby IDs are only unique on one host. The address originally selected
// from a verified discovery response remains authoritative for re-entry;
// creation always uses the primary embedded (or explicit override) host.
func frontEndpoint(primary, rejoinAddress string, rejoin p.EntityID, request p.MessageKind, target, party p.LobbyInfo) string {
	if rejoin != 0 && rejoinAddress != "" {
		return rejoinAddress
	}
	if request == p.MessageEnter && target.Endpoint != "" {
		return target.Endpoint
	}
	if party.ID != 0 && party.Endpoint != "" {
		return party.Endpoint
	}
	return primary
}

// The handshake acknowledgement is a real ready player snapshot. Automatic
// start is a client convenience for solo/training only, not a bypass of the
// authoritative server's host-start check.
func shouldAutoStartSolo(s p.Snapshot, local p.EntityID, already bool) bool {
	return !already && local != 0 && s.WaitingHost == local && s.LobbyLimit == 1
}

// The server's inactivity limit is checked every two seconds. Allow a short,
// fixed window for an occupied slot in the *same* run to expire naturally;
// never evict a live member or keep retrying a permanent refusal.
const (
	rejoinSlotRetryWindow  = 20 * time.Second
	rejoinSlotRetryCadence = 3 * time.Second
)

func shouldRetryOccupiedRejoin(now, until time.Time, occupied bool) bool {
	return occupied && !until.IsZero() && now.Add(rejoinSlotRetryCadence).Before(until)
}
