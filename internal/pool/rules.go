package pool

type Rules struct {
	Margin          float64
	Coast           int64
	BurnDownForfeit float64
}

func (r Rules) Ahead(p Pace) bool { return p.Delta > r.Margin }

func (r Rules) Behind(p Pace) bool { return p.Delta < -r.Margin }

func (r Rules) Coasting(p Pace) bool { return p.ToReset < r.Coast }

func (r Rules) PaceWarn(p Pace) bool { return p.Delta > r.Margin && p.ToReset > r.Coast }

func (r Rules) BurnDown(wk Window, now int64) bool {
	return Forfeit(wk, now) >= r.BurnDownForfeit
}
