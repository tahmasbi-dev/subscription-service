package domain

type Duration struct {
	Days int
}

func NewDuration(days int) Duration {
	return Duration{
		Days: days,
	}
}

func (d *Duration) Day() int {
	return d.Days
}
