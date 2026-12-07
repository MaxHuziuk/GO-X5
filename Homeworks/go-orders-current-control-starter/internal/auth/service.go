package auth

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid username or password")

const maxPasswordBytes = 72

type Service struct {
	tokens     *TokenService
	readerHash []byte
	writerHash []byte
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

	return &Service{tokens: tokens, readerHash: readerHash, writerHash: writerHash}, nil
}

func (s *Service) Login(username, password string) (string, error) {
	if len(password) > maxPasswordBytes {
		return "", ErrInvalidCredentials
	}

	role := RoleReader
	hash := s.readerHash
	if username == string(RoleWriter) {
		role = RoleWriter
		hash = s.writerHash
	}

	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || username != string(role) {
		return "", ErrInvalidCredentials
	}
	return s.tokens.Issue(username, role)
}

func (s *Service) Verify(rawToken string) (*Claims, error) {
	return s.tokens.Verify(rawToken)
}
