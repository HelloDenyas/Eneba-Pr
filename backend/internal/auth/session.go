package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

const sessionLifetime = 7 * 24 * time.Hour

var tokenEncoding = base64.RawURLEncoding.Strict()

type sessionHash [sha256.Size]byte

type session struct {
	token     string
	hash      sessionHash
	expiresAt time.Time
}

// User is the public representation of an authenticated account.
type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

func newSession() (session, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return session{}, err
	}
	return session{
		token:     tokenEncoding.EncodeToString(token[:]),
		hash:      sha256.Sum256(token[:]),
		expiresAt: time.Now().UTC().Add(sessionLifetime),
	}, nil
}

func (a *Auth) sessionHash(r *http.Request) *sessionHash {
	cookies := r.CookiesNamed(a.cookieName)
	if len(cookies) != 1 || len(cookies[0].Value) != tokenEncoding.EncodedLen(32) {
		return nil
	}
	raw, err := tokenEncoding.DecodeString(cookies[0].Value)
	if err != nil {
		return nil
	}
	hash := sessionHash(sha256.Sum256(raw))
	return &hash
}

func (a *Auth) setCookie(w http.ResponseWriter, value string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     a.cookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.secure,
	})
}

func insertSession(ctx context.Context, tx pgx.Tx, userID int64, issued session, previous *sessionHash) error {
	if previous != nil {
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE token_hash = $1", previous[:]); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)",
		issued.hash[:], userID, issued.expiresAt)
	return err
}

func (a *Auth) findSessionUser(ctx context.Context, hash sessionHash) (User, error) {
	var user User
	err := a.pool.QueryRow(ctx, `
SELECT u.id, u.email
FROM sessions AS s JOIN users AS u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > now()
`, hash[:]).Scan(&user.ID, &user.Email)
	return user, err
}
