package service

const (
	defaultPaginationLimit = 10
	maxPaginationLimit     = 100
)

func normalizePagination(limit, offset int) (int, int) {
	switch {
	case limit <= 0:
		limit = defaultPaginationLimit
	case limit > maxPaginationLimit:
		limit = maxPaginationLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
