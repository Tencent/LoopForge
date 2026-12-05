package repo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/credcrypt"
	"agentflow/internal/domain"
	"gorm.io/gorm"
)

const apiTokenSessionSealPrefix = "s1:"

var (
	ErrAPITokenNotFound       = errors.New("api_token_not_found")
	ErrAPITokenNotRetrievable = errors.New("api_token_not_retrievable")
	ErrAPITokenDecrypt        = errors.New("api_token_decrypt_failed")
)

func apiTokenAAD(userID int64, id string) string {
	return "api-token|" + strconv.FormatInt(userID, 10) + "|" + strings.TrimSpace(id)
}

func apiTokenFallbackAEAD() (cipher.AEAD, bool) {
	var secret string
	for _, name := range []string{"AGENTFLOW_SESSION_SECRET", "SESSION_SECRET"} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			secret = v
			break
		}
	}
	if secret == "" {
		return nil, false
	}
	sum := sha256.Sum256([]byte("loopforge/api-token/session-fallback/v1\x00" + secret))
	block, err := aes.NewCipher(sum[:])
	clear(sum[:])
	if err != nil {
		return nil, false
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, false
	}
	return aead, true
}

// SealAPIToken encrypts a newly generated API token for owner-only retrieval.
// When neither credcrypt nor session secret is configured, it returns "" so
// the caller keeps hash-only verification.
func (r *TokensRepo) SealAPIToken(userID int64, id, plain string) (string, error) {
	if userID <= 0 || strings.TrimSpace(id) == "" || plain == "" {
		return "", errors.New("api token seal requires userId, id, and plaintext")
	}
	aad := apiTokenAAD(userID, id)
	if r.users != nil {
		if kr := r.users.credentialKeyring(); kr != nil {
			return kr.Seal([]byte(plain), aad)
		}
	}
	aead, ok := apiTokenFallbackAEAD()
	if !ok {
		return "", nil
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(plain), []byte(aad))
	return apiTokenSessionSealPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (r *TokensRepo) openAPIToken(userID int64, id, stored string) (string, error) {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return "", ErrAPITokenNotRetrievable
	}
	aad := apiTokenAAD(userID, id)
	if credcrypt.IsSealed(stored) {
		var kr *credcrypt.Keyring
		if r.users != nil {
			kr = r.users.credentialKeyring()
		}
		if kr == nil {
			return "", ErrAPITokenDecrypt
		}
		plain, err := kr.Open(stored, aad)
		if err != nil {
			return "", ErrAPITokenDecrypt
		}
		return string(plain), nil
	}
	if encoded, ok := strings.CutPrefix(stored, apiTokenSessionSealPrefix); ok {
		aead, hasKey := apiTokenFallbackAEAD()
		if !hasKey {
			return "", ErrAPITokenDecrypt
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(raw) < aead.NonceSize() {
			return "", ErrAPITokenDecrypt
		}
		nonce, ciphertext := raw[:aead.NonceSize()], raw[aead.NonceSize():]
		plain, err := aead.Open(nil, nonce, ciphertext, []byte(aad))
		if err != nil {
			return "", ErrAPITokenDecrypt
		}
		return string(plain), nil
	}
	return "", ErrAPITokenDecrypt
}

// APITokens returns every token owned by a user, including revoked tokens so
// the owner can audit old credentials.
// The returned slice is always non-nil so JSON callers receive [] instead of
// null for an owner that has no tokens yet.
func (r *TokensRepo) APITokens(userID int64) []domain.APIToken {
	out := make([]domain.APIToken, 0)
	if userID <= 0 {
		return out
	}
	var rows []apiTokenRow
	if err := r.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&rows).Error; err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out
}

func (r *TokensRepo) PutAPIToken(token domain.APIToken) error {
	if strings.TrimSpace(token.ID) == "" || token.UserID <= 0 || strings.TrimSpace(token.TokenHash) == "" {
		return errors.New("api token id, userId, and tokenHash are required")
	}
	if token.CreatedAt.IsZero() {
		token.CreatedAt = time.Now().UTC()
	}
	return r.DB.Create(&apiTokenRow{
		ID: token.ID, UserID: token.UserID, Name: token.Name, Prefix: token.Prefix,
		TokenHash: token.TokenHash, SealedToken: token.SealedToken, LastUsedAt: token.LastUsedAt,
		ExpiresAt: token.ExpiresAt, Created: token.CreatedAt, RevokedAt: token.RevokedAt,
	}).Error
}

// RevealAPIToken decrypts an active token belonging to userID so the owner can
// select it directly when copying MCP setup prompts.
func (r *TokensRepo) RevealAPIToken(id string, userID int64, now time.Time) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" || userID <= 0 {
		return "", ErrAPITokenNotFound
	}
	var row apiTokenRow
	if err := r.DB.Where("id = ? AND user_id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", id, userID, now).
		Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrAPITokenNotFound
		}
		return "", err
	}
	return r.openAPIToken(userID, id, row.SealedToken)
}

// ActiveAPITokenByHash validates a token hash and updates last_used_at at most
// once every five minutes to avoid turning every API call into a database write.
// A non-nil error means the lookup itself failed, not that the token is invalid.
func (r *TokensRepo) ActiveAPITokenByHash(hash string, now time.Time) (domain.APIToken, bool, error) {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return domain.APIToken{}, false, nil
	}
	var row apiTokenRow
	if err := r.DB.Where("token_hash = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", hash, now).
		Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.APIToken{}, false, nil
		}
		return domain.APIToken{}, false, err
	}
	token := row.toDomain()
	if token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) >= 5*time.Minute {
		if err := r.DB.Model(&apiTokenRow{}).
			Where("id = ? AND (last_used_at IS NULL OR last_used_at < ?)", token.ID, now.Add(-5*time.Minute)).
			Update("last_used_at", now).Error; err == nil {
			used := now
			token.LastUsedAt = &used
		}
	}
	return token, true, nil
}

func (r *TokensRepo) RevokeAPIToken(id string, userID int64, now time.Time) bool {
	if strings.TrimSpace(id) == "" || userID <= 0 {
		return false
	}
	res := r.DB.Model(&apiTokenRow{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).
		Updates(map[string]any{"revoked_at": now, "sealed_token": ""})
	if res.Error != nil {
		return false
	}
	return res.RowsAffected > 0
}

func (r apiTokenRow) toDomain() domain.APIToken {
	token := domain.APIToken{
		ID: r.ID, UserID: r.UserID, Name: r.Name, Prefix: r.Prefix,
		TokenHash: r.TokenHash, Retrievable: strings.TrimSpace(r.SealedToken) != "",
		CreatedAt: r.Created,
	}
	if r.LastUsedAt != nil {
		t := *r.LastUsedAt
		token.LastUsedAt = &t
	}
	if r.ExpiresAt != nil {
		t := *r.ExpiresAt
		token.ExpiresAt = &t
	}
	if r.RevokedAt != nil {
		t := *r.RevokedAt
		token.RevokedAt = &t
	}
	return token
}
