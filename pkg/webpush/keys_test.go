package webpush

import (
	"testing"

	webpushgo "github.com/SherClockHolmes/webpush-go"
	"github.com/stretchr/testify/require"
)

func generatedKeys(t *testing.T) (publicKey, privateKey string) {
	t.Helper()
	privateKey, publicKey, err := webpushgo.GenerateVAPIDKeys()
	require.NoError(t, err)
	return publicKey, privateKey
}

func TestValidateKeys(t *testing.T) {
	publicKey, privateKey := generatedKeys(t)
	otherPublic, otherPrivate := generatedKeys(t)

	require.NoError(t, ValidateKeys(publicKey, privateKey))
	require.ErrorIs(t, ValidateKeys("", privateKey), ErrPublicKeyInvalid)
	require.ErrorIs(t, ValidateKeys("not a key", privateKey), ErrPublicKeyInvalid)
	require.ErrorIs(t, ValidateKeys(publicKey, ""), ErrPrivateKeyInvalid)
	require.ErrorIs(t, ValidateKeys(publicKey, "not a key"), ErrPrivateKeyInvalid)
	require.ErrorIs(t, ValidateKeys("", ""), ErrPublicKeyInvalid)
	require.ErrorIs(t, ValidateKeys(publicKey, otherPrivate), ErrKeysMismatch)
	require.ErrorIs(t, ValidateKeys(otherPublic, privateKey), ErrKeysMismatch)
}

func TestValidateKeys_AcceptsPaddedBase64URL(t *testing.T) {
	publicKey, privateKey := generatedKeys(t)

	// A P-256 scalar is 32 bytes (44 padded chars) and a point 65 bytes (88 padded).
	require.NoError(t, ValidateKeys(publicKey+"=", privateKey+"="))
}
