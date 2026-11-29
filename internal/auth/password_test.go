package auth

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashPasswordAndCheckPassword(t *testing.T) {
	const password = "s3cret-password"

	hash, err := HashPassword(password)
	require.NoError(t, err)
	require.NotEmpty(t, hash)
	require.NotEqual(t, password, hash)

	require.NoError(t, CheckPassword(hash, password))
	require.Error(t, CheckPassword(hash, "another-password"))
	require.Error(t, CheckPassword(hash, ""))
}

func TestHashPasswordProducesDifferentHashes(t *testing.T) {
	const password = "same-password"

	first, err := HashPassword(password)
	require.NoError(t, err)

	second, err := HashPassword(password)
	require.NoError(t, err)

	assert.NotEqual(t, first, second)
	assert.NoError(t, CheckPassword(first, password))
	assert.NoError(t, CheckPassword(second, password))
}

func TestHashPasswordTooLongForBcrypt(t *testing.T) {
	_, err := HashPassword(strings.Repeat("a", MaxPasswordBytes+1))
	assert.Error(t, err)
}

func TestCheckPasswordWithMalformedHash(t *testing.T) {
	assert.Error(t, CheckPassword("not-a-bcrypt-hash", "password"))
	assert.Error(t, CheckPassword("", "password"))
}

func TestPasswordTooLong(t *testing.T) {
	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{name: "empty", password: "", want: false},
		{name: "short", password: "password", want: false},
		{name: "exactly max bytes", password: strings.Repeat("a", MaxPasswordBytes), want: false},
		{name: "one byte over max", password: strings.Repeat("a", MaxPasswordBytes+1), want: true},
		{name: "multibyte runes over max bytes", password: strings.Repeat("ё", 37), want: true},
		{name: "multibyte runes within max bytes", password: strings.Repeat("ё", 36), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, PasswordTooLong(tt.password))
		})
	}
}

func TestBurnPasswordComparison(t *testing.T) {
	assert.NotPanics(t, BurnPasswordComparison)
}
