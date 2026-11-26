package postgres

import (
	"bytes"
	"testing"
)

func TestTokenRepositoryEncryptsAndAuthenticatesTokens(t *testing.T) {
	repository := &TokenRepository{key: bytes.Repeat([]byte{7}, 32)}
	first, err := repository.encrypt([]byte("github-access-token"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := repository.encrypt([]byte("github-access-token"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, second) {
		t.Fatal("encryption reused nonce")
	}
	plain, err := repository.decrypt(first)
	if err != nil || string(plain) != "github-access-token" {
		t.Fatalf("decrypt: %q, %v", plain, err)
	}
	first[len(first)-1] ^= 1
	if _, err := repository.decrypt(first); err == nil {
		t.Fatal("tampered token decrypted")
	}
}
