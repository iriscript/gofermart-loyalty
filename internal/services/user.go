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
	ErrLoginTaken         = errors.New("login already taken")
	ErrInvalidCredentials = errors.New("invalid login or password")
)

type UserRepository interface {
	Create(ctx context.Context, login, passwordHash string) (int64, error)
	GetByLogin(ctx context.Context, login string) (models.User, error)
}

type UserService struct {
	repo   UserRepository
	tokens *auth.TokenManager
}

func NewUserService(repo UserRepository, tokens *auth.TokenManager) *UserService {
	return &UserService{
		repo:   repo,
		tokens: tokens,
	}
}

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
