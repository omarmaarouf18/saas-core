package handlerutil

import (
	"math"
	"net/http"
	"strconv"
)

// ParsePaginationParams reads the "page" and "limit" query parameters of a list
// request. page starts at 1 and defaults to 1. limit must be 1..maxLimit; a
// missing, malformed or out-of-range value, one above maxLimit included, falls
// back to defaultLimit.
//
// page is capped so that page*limit never overflows int64: a page far past the
// end reads as an empty page, not as a negative offset.
func ParsePaginationParams(r *http.Request, defaultLimit, maxLimit int64) (page, limit int64) {
	page, limit = parsePagination(r, defaultLimit, maxLimit)
	if limit > maxLimit {
		limit = defaultLimit
	}
	return page, limit
}

// ParsePaginationParamsClamped is ParsePaginationParams for the endpoints that
// answer a limit above maxLimit with maxLimit rows instead of defaultLimit.
func ParsePaginationParamsClamped(r *http.Request, defaultLimit, maxLimit int64) (page, limit int64) {
	page, limit = parsePagination(r, defaultLimit, maxLimit)
	return page, min(limit, maxLimit)
}

// parsePagination returns a bounded page and a positive limit that may still
// be above maxLimit. maxLimit must be positive and at least defaultLimit.
func parsePagination(r *http.Request, defaultLimit, maxLimit int64) (page, limit int64) {
	q := r.URL.Query()
	page = min(positiveIntOr(q.Get("page"), 1), math.MaxInt64/maxLimit)
	return page, positiveIntOr(q.Get("limit"), defaultLimit)
}

func positiveIntOr(s string, def int64) int64 {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		return n
	}
	return def
}
