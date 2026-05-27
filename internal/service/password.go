package service

import (
	"errors"
	"strings"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

const (
	passwordMinLength     = 12
	passwordMaxLength     = 128
	loginFailureThreshold = 5
	loginLockMinutes      = 15
)

func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func VerifyPassword(password, hash string) bool {
	if strings.TrimSpace(hash) == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func ValidatePassword(password string) error {
	if strings.TrimSpace(password) != password {
		return errors.New("password cannot start or end with whitespace")
	}
	if len(password) < passwordMinLength {
		return errors.New("password must be at least 12 characters")
	}
	if len(password) > passwordMaxLength {
		return errors.New("password must be at most 128 characters")
	}
	var hasLower, hasUpper, hasDigit, hasSymbol bool
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsDigit(r):
			hasDigit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			hasSymbol = true
		}
	}
	if !hasLower || !hasUpper || !hasDigit || !hasSymbol {
		return errors.New("password must include uppercase, lowercase, number, and symbol")
	}
	return nil
}

func GenerateTemporaryPassword() (string, error) {
	token, err := randomToken(18)
	if err != nil {
		return "", err
	}
	return "ViHi1!" + token, nil
}
