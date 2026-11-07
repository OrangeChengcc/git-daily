package projects

import "errors"

var ErrNotFound = errors.New("project or ranking not found")

var ErrInvalidDailyDate = errors.New("invalid daily recommendation date")
