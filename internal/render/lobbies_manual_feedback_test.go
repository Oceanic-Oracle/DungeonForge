package render

import (
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestManualDiscoveryFeedbackMatchesActiveSearch(t *testing.T) {
	m := Menu{Settings: config.DefaultClientSettings()}
	m.selectFront(lobbyListScreen)
	m.SetManualAddress(" 26.4.3.2 ") // Normalize only; no external network.
	m.DiscoveryBusy = false
	m.Lobbies = []p.LobbyInfo{{ID: 1, Host: "Healthy local", Endpoint: "127.0.0.1:7777", Count: 1, Limit: 2}}
	generation, revision, address := m.FrontGeneration(), m.ManualSearchRevision(), m.ManualEndpoint
	if address != "26.4.3.2:7777" {
		t.Fatal(address)
	}
	m.ApplyManualDiscoveryStatus(generation, revision, address, true)
	if m.manualDiscoveryCaption() != "Entered server unavailable" || len(m.Lobbies) != 1 || m.Lobbies[0].Host != "Healthy local" {
		t.Fatal("explicit failure did not preserve unrelated healthy room", m.manualDiscoveryCaption(), m.Lobbies)
	}
	// A different endpoint result cannot overwrite or clear this feedback.
	m.ApplyManualDiscoveryStatus(generation, revision, "26.4.3.5:7777", false)
	if m.manualDiscoveryCaption() == "" {
		t.Fatal("wrong address cleared current feedback")
	}
	// Even a repeat search for exactly the same endpoint is a new revision.
	m.searchManual()
	if m.ManualSearchRevision() == revision || m.manualDiscoveryCaption() != "" || !m.DiscoveryRefresh {
		t.Fatal("new search did not clear feedback")
	}
	m.ApplyManualDiscoveryStatus(generation, revision, address, true)
	if m.manualDiscoveryCaption() != "" {
		t.Fatal("late response from previous same-address search")
	}
	revision = m.ManualSearchRevision()
	m.ApplyManualDiscoveryStatus(generation, revision, address, true)
	if m.manualDiscoveryCaption() == "" {
		t.Fatal("matching new search feedback was lost")
	}
	// Typing another address invalidates the feedback immediately, even
	// before submitting the new search; the currently displayed text also
	// blocks a late response if the stored endpoint has not changed yet.
	previous := m.manual.value
	m.manual.value = "26.4.3.5"
	if m.manualDiscoveryCaption() != "" {
		t.Fatal("status shown for a different visible input")
	}
	m.manualInputEdited(previous)
	if m.manualDiscoveryIssue != "" || m.ManualSearchRevision() == revision {
		t.Fatal("edit did not invalidate manual feedback")
	}
	m.ApplyManualDiscoveryStatus(generation, revision, address, true)
	if m.manualDiscoveryIssue != "" {
		t.Fatal("edited search applied late failure")
	}
	m.searchManual()
	newAddress, newRevision := m.ManualEndpoint, m.ManualSearchRevision()
	m.ApplyManualDiscoveryStatus(generation, newRevision, address, true)
	if m.manualDiscoveryCaption() != "" || newAddress != "26.4.3.5:7777" {
		t.Fatal("wrong endpoint result applied after new search")
	}
	m.ApplyManualDiscoveryStatus(generation, newRevision, newAddress, true)
	m.Home()
	m.selectFront(lobbyListScreen)
	m.ApplyManualDiscoveryStatus(generation, m.ManualSearchRevision(), newAddress, true)
	if m.manualDiscoveryCaption() != "" {
		t.Fatal("old front generation applied after reopening")
	}
	// The exact normalized IPv6 input can set and then clear the feedback.
	m.SetManualAddress("::1")
	generation, revision, address = m.FrontGeneration(), m.ManualSearchRevision(), m.ManualEndpoint
	if address != "[::1]:7777" {
		t.Fatal(address)
	}
	m.ApplyManualDiscoveryStatus(generation, revision, address, true)
	if m.manualDiscoveryCaption() != "Entered server unavailable" {
		t.Fatal("normalized IPv6 feedback missing")
	}
	m.ApplyManualDiscoveryStatus(generation, revision, address, false)
	if m.manualDiscoveryCaption() != "" {
		t.Fatal("successful manual refresh did not clear failure")
	}
}
