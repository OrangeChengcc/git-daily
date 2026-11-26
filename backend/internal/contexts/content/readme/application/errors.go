package application

import "errors"

var ErrInvalidProjectID = errors.New("invalid project ID")
var ErrProjectNotFound = errors.New("project not found")
var ErrReadmeUnavailable = errors.New("README unavailable")
