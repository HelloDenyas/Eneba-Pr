package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	// Argon2id parameters follow OWASP's 19 MiB, two-iteration baseline.
	argonMemory      = 19 * 1024
	argonIterations  = 2
	argonParallelism = 1
	saltSize         = 16
	passwordHashSize = 32
)

var (
	passwordPrefix = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", argon2.Version, argonMemory, argonIterations, argonParallelism)
	hashEncoding   = base64.RawStdEncoding.Strict()
	domainLabel    = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
)

func normalizeEmail(raw string) (string, bool) {
	email := strings.TrimSpace(raw)
	if len(email) > 254 {
		return "", false
	}
	for _, char := range email {
		if char < 33 || char > 126 {
			return "", false
		}
	}
	email = strings.ToLower(email)

	local, domain, ok := strings.Cut(email, "@")
	if !ok || len(local) == 0 || len(local) > 64 || strings.HasPrefix(local, `"`) || !strings.Contains(domain, ".") {
		return "", false
	}
	for _, label := range strings.Split(domain, ".") {
		if !domainLabel.MatchString(label) {
			return "", false
		}
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Name != "" || address.Address != email {
		return "", false
	}
	return email, true
}

func validPassword(password string) bool {
	return len(password) <= 128 && utf8.ValidString(password) && utf8.RuneCountInString(password) >= 12
}

func hashPassword(password string) (string, error) {
	var salt [saltSize]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt[:], argonIterations, argonMemory, argonParallelism, passwordHashSize)
	return passwordPrefix + hashEncoding.EncodeToString(salt[:]) + "$" + hashEncoding.EncodeToString(hash), nil
}

func verifyPassword(password, encoded string) (bool, error) {
	fields, validPrefix := strings.CutPrefix(encoded, passwordPrefix)
	saltText, hashText, ok := strings.Cut(fields, "$")
	if !validPrefix || !ok || len(saltText) != hashEncoding.EncodedLen(saltSize) ||
		len(hashText) != hashEncoding.EncodedLen(passwordHashSize) {
		return false, errors.New("invalid password hash format")
	}
	salt, saltErr := hashEncoding.DecodeString(saltText)
	expected, hashErr := hashEncoding.DecodeString(hashText)
	if saltErr != nil || hashErr != nil {
		return false, errors.New("invalid password hash encoding")
	}
	actual := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, passwordHashSize)
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}
