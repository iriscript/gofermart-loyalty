package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserServiceRegisterSuccess(t *testing.T) {
	const (
		login    = "alice"
		password = "very-secret"
		userID   = int64(17)
	)

	repo := &fakeUserRepo{
		createFn: func(context.Context, string, string) (int64, error) {
			return userID, nil
		},
	}
	tokens := newTokens()

	token, err := NewUserService(repo, tokens).Register(context.Background(), login, password)
	require.NoError(t, err)

	parsedID, err := tokens.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, userID, parsedID)

	assert.Equal(t, 1, repo.createCalls)
	assert.Equal(t, login, repo.gotLogin)
	assert.NotEmpty(t, repo.gotPasswordHash)
	assert.NotEqual(t, password, repo.gotPasswordHash)
	assert.NoError(t, auth.CheckPassword(repo.gotPasswordHash, password))
}

func TestUserServiceRegisterLoginTaken(t *testing.T) {
	repo := &fakeUserRepo{
		createFn: func(context.Context, string, string) (int64, error) {
			return 0, postgres.ErrLoginTaken
		},
	}

	token, err := NewUserService(repo, newTokens()).Register(context.Background(), "alice", "password")
	require.ErrorIs(t, err, ErrLoginTaken)
	assert.Empty(t, token)
}

func TestUserServiceRegisterRepositoryError(t *testing.T) {
	repoErr := errors.New("boom")
	repo := &fakeUserRepo{
		createFn: func(context.Context, string, string) (int64, error) {
			return 0, repoErr
		},
	}

	token, err := NewUserService(repo, newTokens()).Register(context.Background(), "alice", "password")
	require.ErrorIs(t, err, repoErr)
	assert.NotErrorIs(t, err, ErrLoginTaken)
	assert.ErrorContains(t, err, "create user")
	assert.Empty(t, token)
}

func TestUserServiceRegisterPasswordTooLongForBcrypt(t *testing.T) {
	repo := &fakeUserRepo{}

	token, err := NewUserService(repo, newTokens()).
		Register(context.Background(), "alice", strings.Repeat("a", auth.MaxPasswordBytes+1))
	require.Error(t, err)
	assert.Empty(t, token)
	assert.Zero(t, repo.createCalls)
}

func TestUserServiceLoginSuccess(t *testing.T) {
	const (
		login    = "alice"
		password = "very-secret"
		userID   = int64(23)
	)

	user := models.User{ID: userID, Login: login, PasswordHash: mustHash(t, password)}
	repo := &fakeUserRepo{
		getByLoginFn: func(context.Context, string) (models.User, error) {
			return user, nil
		},
	}
	tokens := newTokens()

	token, err := NewUserService(repo, tokens).Login(context.Background(), login, password)
	require.NoError(t, err)

	parsedID, err := tokens.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, userID, parsedID)

	assert.Equal(t, 1, repo.getByLoginCalls)
	assert.Equal(t, login, repo.gotLogin)
}

func TestUserServiceLoginUserNotFound(t *testing.T) {
	repo := &fakeUserRepo{
		getByLoginFn: func(context.Context, string) (models.User, error) {
			return models.User{}, postgres.ErrUserNotFound
		},
	}

	token, err := NewUserService(repo, newTokens()).Login(context.Background(), "nobody", "password")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	assert.Empty(t, token)
}

func TestUserServiceLoginWrongPassword(t *testing.T) {
	user := models.User{ID: 1, Login: "alice", PasswordHash: mustHash(t, "right-password")}
	repo := &fakeUserRepo{
		getByLoginFn: func(context.Context, string) (models.User, error) {
			return user, nil
		},
	}

	token, err := NewUserService(repo, newTokens()).Login(context.Background(), "alice", "wrong-password")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	assert.Empty(t, token)
}

func TestUserServiceLoginRepositoryError(t *testing.T) {
	repoErr := errors.New("boom")
	repo := &fakeUserRepo{
		getByLoginFn: func(context.Context, string) (models.User, error) {
			return models.User{}, repoErr
		},
	}

	token, err := NewUserService(repo, newTokens()).Login(context.Background(), "alice", "password")
	require.ErrorIs(t, err, repoErr)
	assert.NotErrorIs(t, err, ErrInvalidCredentials)
	assert.ErrorContains(t, err, "get user by login")
	assert.Empty(t, token)
}
