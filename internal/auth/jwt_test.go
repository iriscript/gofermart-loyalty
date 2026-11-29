package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSecret = "test-jwt-secret"

func TestTokenManagerIssueParseRoundTrip(t *testing.T) {
	manager := NewTokenManager(testSecret, time.Hour)

	for _, userID := range []int64{1, 42, 9223372036854775807} {
		token, err := manager.Issue(userID)
		require.NoError(t, err)
		require.NotEmpty(t, token)

		parsed, err := manager.Parse(token)
		require.NoError(t, err)
		assert.Equal(t, userID, parsed)
	}
}

func TestTokenManagerParseWithForeignSecret(t *testing.T) {
	token, err := NewTokenManager(testSecret, time.Hour).Issue(7)
	require.NoError(t, err)

	userID, err := NewTokenManager("another-secret", time.Hour).Parse(token)
	require.Error(t, err)
	assert.Zero(t, userID)
}

func TestTokenManagerParseExpiredToken(t *testing.T) {
	manager := NewTokenManager(testSecret, -time.Hour)

	token, err := manager.Issue(7)
	require.NoError(t, err)

	userID, err := manager.Parse(token)
	require.Error(t, err)
	assert.Zero(t, userID)
}

func TestTokenManagerParseRejectsOtherSigningMethods(t *testing.T) {
	claims := jwt.RegisteredClaims{
		Subject:   "7",
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}

	hs512, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(testSecret))
	require.NoError(t, err)

	none, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	manager := NewTokenManager(testSecret, time.Hour)

	for name, token := range map[string]string{"hs512": hs512, "none": none} {
		t.Run(name, func(t *testing.T) {
			userID, err := manager.Parse(token)
			require.Error(t, err)
			assert.Zero(t, userID)
		})
	}
}

func TestTokenManagerParseNonNumericSubject(t *testing.T) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   "not-a-number",
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(testSecret))
	require.NoError(t, err)

	userID, err := NewTokenManager(testSecret, time.Hour).Parse(token)
	require.ErrorContains(t, err, "parse token subject")
	assert.Zero(t, userID)
}

func TestTokenManagerParseMalformedToken(t *testing.T) {
	manager := NewTokenManager(testSecret, time.Hour)

	for _, token := range []string{"", "garbage", "a.b.c", "Bearer something"} {
		userID, err := manager.Parse(token)
		require.ErrorContains(t, err, "parse token")
		assert.Zero(t, userID)
	}
}
