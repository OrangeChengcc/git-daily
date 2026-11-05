package favorites

import (
	"net/http"

	"gitdaily/api/internal/auth"
)

type CurrentUserResolver interface {
	CurrentUser(http.ResponseWriter, *http.Request) (auth.User, error)
}
