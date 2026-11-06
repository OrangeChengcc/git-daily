package auth

type AuthResponse struct {
	User         *User `json:"user"`
	LoginEnabled bool  `json:"loginEnabled"`
}
