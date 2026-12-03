package view

func MeleeSwing(progress float32) float32 {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	return -1.2 + progress*2.4
}
