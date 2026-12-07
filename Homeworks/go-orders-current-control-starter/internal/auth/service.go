package auth

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid username or password")

const maxPasswordBytes = 72

type account struct {
	passwordHash []byte
	role         Role
}

type Service struct {
	tokens   *TokenService
	accounts map[string]account
}

func NewService(secret, readerPassword, writerPassword string) (*Service, error) {
	tokens, err := NewTokenService(secret)
	if err != nil {
		return nil, err
	}
	if readerPassword == "" || writerPassword == "" {
		return nil, errors.New("AUTH_READER_PASSWORD and AUTH_WRITER_PASSWORD are required")
	}
	if readerPassword == writerPassword {
		return nil, errors.New("reader and writer passwords must differ")
	}

	readerHash, err := bcrypt.GenerateFromPassword([]byte(readerPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("configure reader password: %w", err)
	}
	writerHash, err := bcrypt.GenerateFromPassword([]byte(writerPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("configure writer password: %w", err)
	}

	return &Service{
		tokens: tokens,
		accounts: map[string]account{
			"demo_reader": {passwordHash: readerHash, role: RoleReader},
			"demo_writer": {passwordHash: writerHash, role: RoleWriter},
		},
	}, nil
}

func (s *Service) Login(username, password string) (string, error) {
	if len(password) > maxPasswordBytes {
		return "", ErrInvalidCredentials
	}

	user, ok := s.accounts[username]
	if !ok {
		return "", ErrInvalidCredentials
	}

	if bcrypt.CompareHashAndPassword(user.passwordHash, []byte(password)) != nil {
		return "", ErrInvalidCredentials
	}
	return s.tokens.Issue(username, user.role)
}

func (s *Service) Verify(rawToken string) (*Claims, error) {
	return s.tokens.Verify(rawToken)
}
