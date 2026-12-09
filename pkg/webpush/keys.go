package webpush

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
)

var (
	// ErrPublicKeyInvalid means the VAPID public key is not a base64url P-256 point.
	ErrPublicKeyInvalid = errors.New("webpush: VAPID public key invalid")
	// ErrPrivateKeyInvalid means the VAPID private key is not a base64url P-256 scalar.
	ErrPrivateKeyInvalid = errors.New("webpush: VAPID private key invalid")
	// ErrKeysMismatch means the private key does not derive the public key.
	ErrKeysMismatch = errors.New("webpush: VAPID private key does not match public key")
)

// ValidateKeys checks a base64url VAPID key pair: the public key is a valid
// uncompressed P-256 point, the private key a valid P-256 scalar, and the
// private key derives the public key. It returns nil or one of
// ErrPublicKeyInvalid, ErrPrivateKeyInvalid, ErrKeysMismatch.
func ValidateKeys(publicKey, privateKey string) error {
	publicBytes, err := decodeKey(publicKey)
	if err != nil {
		return ErrPublicKeyInvalid
	}
	if _, err := ecdh.P256().NewPublicKey(publicBytes); err != nil {
		return ErrPublicKeyInvalid
	}
	privateBytes, err := decodeKey(privateKey)
	if err != nil {
		return ErrPrivateKeyInvalid
	}
	parsedPrivate, err := ecdh.P256().NewPrivateKey(privateBytes)
	if err != nil {
		return ErrPrivateKeyInvalid
	}
	if !bytes.Equal(parsedPrivate.PublicKey().Bytes(), publicBytes) {
		return ErrKeysMismatch
	}
	return nil
}

// decodeKey accepts padded and unpadded base64url, as webpush-go does.
func decodeKey(key string) ([]byte, error) {
	if decoded, err := base64.URLEncoding.DecodeString(key); err == nil {
		return decoded, nil
	}
	return base64.RawURLEncoding.DecodeString(key)
}
