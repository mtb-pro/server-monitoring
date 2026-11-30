package apperror

import "errors"

var (
	ErrNotFound   = errors.New("not_found")
	ErrNotAllowed = errors.New("not_allowed")
)