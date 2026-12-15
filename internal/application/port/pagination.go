package port

const (
	DefaultPageLimit = 50
	MaxPageLimit     = 200
)

// PageRequest selects a window of a list result.
type PageRequest struct {
	Limit  int
	Offset int
}

// Normalize clamps the request to valid bounds.
func (p PageRequest) Normalize() PageRequest {
	if p.Limit <= 0 {
		p.Limit = DefaultPageLimit
	}
	if p.Limit > MaxPageLimit {
		p.Limit = MaxPageLimit
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}

// Page is one window of a list result with the total number of matches.
type Page[T any] struct {
	Items []T
	Total int
	PageRequest
}
