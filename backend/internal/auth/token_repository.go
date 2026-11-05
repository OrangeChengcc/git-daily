package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"time"

	db "gitdaily/api/internal/platform/postgres/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TokenRepository struct {
	queries *db.Queries
	key     []byte
}

func NewTokenRepository(pool *pgxpool.Pool, key []byte) (*TokenRepository, error) {
	if len(key) != 32 {
		return nil, errors.New("GitHub token encryption key must be 32 bytes")
	}
	return &TokenRepository{queries: db.New(pool), key: append([]byte(nil), key...)}, nil
}

func (r *TokenRepository) SaveGitHubToken(ctx context.Context, userID string, token GitHubToken) error {
	id, err := parseUUID(userID)
	if err != nil {
		return err
	}
	access, err := r.encrypt([]byte(token.AccessToken))
	if err != nil {
		return err
	}
	refresh, err := r.encryptOptional(token.RefreshToken)
	if err != nil {
		return err
	}
	return r.queries.SaveGitHubToken(ctx, db.SaveGitHubTokenParams{
		Column1: id, AccessToken: access, RefreshToken: refresh,
		AccessTokenExpiresAt:  timestamp(token.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamp(token.RefreshTokenExpiresAt), Scopes: token.Scopes,
	})
}

func (r *TokenRepository) GetGitHubToken(ctx context.Context, userID string) (GitHubToken, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return GitHubToken{}, ErrNotFound
	}
	row, err := r.queries.GetGitHubToken(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return GitHubToken{}, ErrNotFound
	}
	if err != nil {
		return GitHubToken{}, err
	}
	if row.RevokedAt.Valid {
		return GitHubToken{}, ErrNotFound
	}
	access, err := r.decrypt(row.AccessToken)
	if err != nil {
		return GitHubToken{}, err
	}
	refresh, err := r.decrypt(row.RefreshToken)
	if err != nil && len(row.RefreshToken) > 0 {
		return GitHubToken{}, err
	}
	return GitHubToken{AccessToken: string(access), RefreshToken: string(refresh),
		AccessTokenExpiresAt: timePointer(row.AccessTokenExpiresAt), RefreshTokenExpiresAt: timePointer(row.RefreshTokenExpiresAt), Scopes: row.Scopes}, nil
}

func (r *TokenRepository) RevokeGitHubToken(ctx context.Context, userID string) error {
	id, err := parseUUID(userID)
	if err != nil {
		return err
	}
	return r.queries.RevokeGitHubToken(ctx, id)
}

func (r *TokenRepository) ListGitHubTokenUserIDs(ctx context.Context) ([]string, error) {
	ids, err := r.queries.ListGitHubTokenUserIDs(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		result = append(result, id.String())
	}
	return result, nil
}

func (r *TokenRepository) encrypt(value []byte) ([]byte, error) {
	block, err := aes.NewCipher(r.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, value, nil), nil
}

func (r *TokenRepository) encryptOptional(value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	return r.encrypt([]byte(value))
}

func (r *TokenRepository) decrypt(value []byte) ([]byte, error) {
	block, err := aes.NewCipher(r.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(value) < gcm.NonceSize() {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("invalid encrypted GitHub token")
	}
	return gcm.Open(nil, value[:gcm.NonceSize()], value[gcm.NonceSize():], nil)
}

func parseUUID(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		return pgtype.UUID{}, err
	}
	return id, nil
}

func timestamp(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}
