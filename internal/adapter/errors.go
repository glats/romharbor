package adapter

type HTTPStatusError interface {
	error
	HTTPStatusCode() int
}

type InvalidURLError interface {
	error
	IsInvalidURL() bool
}

type RangeNotSatisfiableError interface {
	error
	IsRangeNotSatisfiable() bool
}

type LeaseLostError interface {
	error
	IsLeaseLost() bool
}
