package postgres

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TokenRepository struct {
	queries *queries
	key     []byte
}

func NewTokenRepository(database *gorm.DB, key []byte) (*TokenRepository, error) {
	if len(key) != 32 {
		return nil, errors.New("GitHub token encryption key must be 32 bytes")
	}
	return &TokenRepository{queries: newQueries(database), key: append([]byte(nil), key...)}, nil
}

func (r *TokenRepository) SaveGitHubToken(ctx context.Context, userID string, token application.GitHubToken) error {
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
	return r.queries.SaveGitHubToken(ctx, saveGitHubTokenParams{
		Column1: id, AccessToken: access, RefreshToken: refresh,
		AccessTokenExpiresAt:  timestamp(token.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamp(token.RefreshTokenExpiresAt), Scopes: token.Scopes,
	})
}

func (r *TokenRepository) GetGitHubToken(ctx context.Context, userID string) (application.GitHubToken, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return application.GitHubToken{}, application.ErrNotFound
	}
	row, err := r.queries.GetGitHubToken(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return application.GitHubToken{}, application.ErrNotFound
	}
	if err != nil {
		return application.GitHubToken{}, err
	}
	if row.RevokedAt.Valid {
		return application.GitHubToken{}, application.ErrNotFound
	}
	access, err := r.decrypt(row.AccessToken)
	if err != nil {
		return application.GitHubToken{}, err
	}
	refresh, err := r.decrypt(row.RefreshToken)
	if err != nil && len(row.RefreshToken) > 0 {
		return application.GitHubToken{}, err
	}
	return application.GitHubToken{AccessToken: string(access), RefreshToken: string(refresh),
		AccessTokenExpiresAt: timePointer(row.AccessTokenExpiresAt), RefreshTokenExpiresAt: timePointer(row.RefreshTokenExpiresAt), Scopes: row.Scopes}, nil
}

func (r *TokenRepository) UpdateGitHubToken(ctx context.Context, userID string, update func(application.GitHubToken) (application.GitHubToken, error)) (application.GitHubToken, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return application.GitHubToken{}, application.ErrNotFound
	}
	var updated application.GitHubToken
	err = r.queries.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Keep the row locked throughout the upstream refresh and encrypted write.
		// Sign-ins and revocations also take this row lock when writing.
		var row userGithubTokenRow
		if err := tx.Select("user_id").Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", id).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return application.ErrNotFound
			}
			return err
		}
		locked := &TokenRepository{queries: r.queries.WithTx(tx), key: r.key}
		current, err := locked.GetGitHubToken(ctx, userID)
		if err != nil {
			return err
		}
		updated, err = update(current)
		if err != nil {
			return err
		}
		return locked.SaveGitHubToken(ctx, userID, updated)
	})
	if err != nil {
		return application.GitHubToken{}, err
	}
	return updated, nil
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
