package domain

type Money int64

func (d Money) isNegative() bool {
	return d < 0
}
