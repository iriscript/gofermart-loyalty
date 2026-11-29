// Package services implements the business logic of the loyalty service.
package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
)

var (
	// ErrLoginTaken means the requested login is already registered.
	ErrLoginTaken = errors.New("login already taken")
	// ErrInvalidCredentials means the login does not exist or the password does not match.
	ErrInvalidCredentials = errors.New("invalid login or password")
)

// UserRepository stores and looks up user accounts.
type UserRepository interface {
	Create(ctx context.Context, login, passwordHash string) (int64, error)
	GetByLogin(ctx context.Context, login string) (models.User, error)
}

// UserService registers and authenticates users.
type UserService struct {
	repo   UserRepository
	tokens *auth.TokenManager
}

// NewUserService returns a UserService backed by repo and issuing tokens through tokens.
func NewUserService(repo UserRepository, tokens *auth.TokenManager) *UserService {
	return &UserService{
		repo:   repo,
		tokens: tokens,
	}
}

// Register creates a user with a hashed password and returns a freshly issued access token.
func (s *UserService) Register(ctx context.Context, login, password string) (string, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", err
	}

	userID, err := s.repo.Create(ctx, login, hash)
	if err != nil {
		if errors.Is(err, postgres.ErrLoginTaken) {
			return "", ErrLoginTaken
		}
		return "", fmt.Errorf("create user: %w", err)
	}

	return s.tokens.Issue(userID)
}

// Login verifies the credentials and returns a freshly issued access token.
func (s *UserService) Login(ctx context.Context, login, password string) (string, error) {
	user, err := s.repo.GetByLogin(ctx, login)
	if err != nil {
		if errors.Is(err, postgres.ErrUserNotFound) {
			auth.BurnPasswordComparison()
			return "", ErrInvalidCredentials
		}
		return "", fmt.Errorf("get user by login: %w", err)
	}

	if err := auth.CheckPassword(user.PasswordHash, password); err != nil {
		return "", ErrInvalidCredentials
	}

	return s.tokens.Issue(user.ID)
}
