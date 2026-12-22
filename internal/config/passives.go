package config

import p "dungeonforge/internal/protocol"

const (
	AltarRadius                = 2.4
	CounterWindow              = 4
	RushWindow                 = 2
	BlessingWindow             = 6
	ResolveHP                  = 40
	HopeHP                     = 35
	AimDistance                = 6
	RhythmPeriod               = 3
	CrowdTargets               = 2
	Counter        p.PassiveID = "counter"
	Resolve        p.PassiveID = "resolve"
	Crowd          p.PassiveID = "crowd"
	Rush           p.PassiveID = "rush"
	Prey           p.PassiveID = "prey"
	FarAim         p.PassiveID = "far_aim"
	Roll           p.PassiveID = "roll"
	Rhythm         p.PassiveID = "rhythm"
	Blessing       p.PassiveID = "blessing"
	Hope           p.PassiveID = "hope"
	Flame          p.PassiveID = "flame"
	Focus          p.PassiveID = "focus"
)

var Passives = map[p.ClassID][]p.PassiveID{
	p.Guardian: {Counter, Resolve, Crowd, Rush},
	p.Ranger:   {Prey, FarAim, Roll, Rhythm},
	p.Cleric:   {Blessing, Hope, Flame, Focus},
}

// Fractions for damage, healing and regeneration. Flat mana for Crowd and
// Rhythm, seconds for Roll.
var PassiveValues = map[p.PassiveID][3]float32{
	Counter: {.25, .4, .55}, Resolve: {.10, .15, .20}, Crowd: {3, 5, 7}, Rush: {.12, .18, .24},
	Prey: {.18, .27, .36}, FarAim: {.10, .15, .20}, Roll: {.5, .75, 1}, Rhythm: {4, 6, 8},
	Blessing: {.35, .55, .75}, Hope: {.15, .25, .35}, Flame: {.15, .25, .35}, Focus: {.15, .25, .35},
}
