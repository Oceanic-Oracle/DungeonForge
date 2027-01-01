package config

import (
	"encoding/hex"
	"encoding/json"

	p "dungeonforge/internal/protocol"
)

// Identity of the public, verified map description from Welcome. This is not
// the server's executable version or a replay: the public description does
// not contain encounter plans, reward RNG, party choices or combat rules.
type RunMapSignature struct {
	Generator    int    `json:"generator"`
	Schema       int    `json:"schema"`
	PublicSHA256 string `json:"public_sha256"`
	Attempt      int    `json:"attempt"`
	Fallback     bool   `json:"fallback"`
}

func runMapSignature(run p.Welcome) *RunMapSignature {
	if run.Generator <= 0 || run.Schema <= 0 || run.Attempt < 0 || run.MapHash == ([32]byte{}) {
		return nil
	}
	return &RunMapSignature{Generator: run.Generator, Schema: run.Schema, PublicSHA256: hex.EncodeToString(run.MapHash[:]), Attempt: run.Attempt, Fallback: run.Fallback}
}

func (s *RunMapSignature) Known() bool {
	if s == nil || s.Generator <= 0 || s.Schema <= 0 || s.Attempt < 0 || len(s.PublicSHA256) != 64 {
		return false
	}
	var digest [32]byte
	_, err := hex.Decode(digest[:], []byte(s.PublicSHA256))
	return err == nil && digest != ([32]byte{})
}

// Old run records may have neither optional layout nor build data. Keep
// their genuine statistics, and also keep a run whose optional metadata
// is damaged or from an unknown shape, marking only that field unknown. Base record validation still
// belongs to LoadHistory; bad base fields are not silently accepted.
func (r *RunRecord) UnmarshalJSON(data []byte) error {
	type alias RunRecord
	var aux struct {
		alias
		Layout json.RawMessage `json:"layout"`
		Build  json.RawMessage `json:"build"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*r = RunRecord(aux.alias)
	r.Layout = nil
	var layout RunMapSignature
	if len(aux.Layout) != 0 && json.Unmarshal(aux.Layout, &layout) == nil && layout.Known() {
		r.Layout = &layout
	}
	r.Build = nil
	var build RunBuild
	if len(aux.Build) != 0 && json.Unmarshal(aux.Build, &build) == nil && build.Known() {
		r.Build = &build
	}
	return nil
}
