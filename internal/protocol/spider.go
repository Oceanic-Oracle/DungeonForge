package protocol

const CaveSpider EnemyKind = "cave_spider"
const (
	SilkWad        ProjectileKind = "silk_wad"
	FloorWeb       ProjectileKind = "floor_web"
	SpiderCircle                  = "spider_circle"
	SpiderCrouch                  = "spider_crouch"
	SpiderLeap                    = "spider_leap"
	SpiderLand                    = "spider_land"
	SpiderSpit                    = "spider_spit"
	SpiderApproach                = "spider_approach"
	SpiderClimb                   = "spider_climb"
	SpiderTraverse                = "spider_traverse"
	SpiderDescend                 = "spider_descend"
	SpiderRest                    = "spider_rest"
)

// Normal points from the wall into the arena. Lift is above the floor pose.
// Gait is cumulative distance (metres), not client time: feet stop when the actor stops.
type SpiderPose struct {
	Normal           Vec2
	Lift, Grip, Gait float32
}
