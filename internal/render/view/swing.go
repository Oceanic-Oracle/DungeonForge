package view

func smoothStep(value float32) float32 { return value * value * (3 - 2*value) }
func MeleeSwing(progress float32) float32 {
	if progress <= 0 {
		return 0
	}
	if progress >= 1 {
		return 0
	}
	switch {
	case progress < .3:
		return -.9 * smoothStep(progress/.3)
	case progress < .6:
		return -.9 + (1.45+.9)*smoothStep((progress-.3)/.3)
	default:
		return 1.45 * (1 - smoothStep((progress-.6)/.4))
	}
}
