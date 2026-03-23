// Package cdn provides CDN upload/download with AES encryption.
package cdn

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
)

// EncryptAesEcb encrypts plaintext with AES-128-ECB and PKCS7 padding.
func EncryptAesEcb(plaintext, key []byte) ([]byte, error) {
	if len(key) != 16 {
		return nil, fmt.Errorf("AES-128-ECB requires 16-byte key, got %d", len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	// PKCS7 padding
	padded := pkcs7Pad(plaintext, aes.BlockSize)

	// ECB mode encryption
	ciphertext := make([]byte, len(padded))
	for i := 0; i < len(padded); i += aes.BlockSize {
		block.Encrypt(ciphertext[i:i+aes.BlockSize], padded[i:i+aes.BlockSize])
	}

	return ciphertext, nil
}

// DecryptAesEcb decrypts ciphertext with AES-128-ECB and removes PKCS7 padding.
func DecryptAesEcb(ciphertext, key []byte) ([]byte, error) {
	if len(key) != 16 {
		return nil, fmt.Errorf("AES-128-ECB requires 16-byte key, got %d", len(key))
	}
	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("ciphertext length must be multiple of %d", aes.BlockSize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	// ECB mode decryption
	plaintext := make([]byte, len(ciphertext))
	for i := 0; i < len(ciphertext); i += aes.BlockSize {
		block.Decrypt(plaintext[i:i+aes.BlockSize], ciphertext[i:i+aes.BlockSize])
	}

	// Remove PKCS7 padding
	return pkcs7Unpad(plaintext)
}

// AesEcbPaddedSize computes the ciphertext size for a given plaintext size.
func AesEcbPaddedSize(plaintextSize int) int {
	// PKCS7 always adds at least 1 byte, up to blockSize bytes
	return ((plaintextSize + 1 + aes.BlockSize - 1) / aes.BlockSize) * aes.BlockSize
}

// pkcs7Pad pads data to a multiple of blockSize using PKCS7.
func pkcs7Pad(data []byte, blockSize int) []byte {
	padding := blockSize - (len(data) % blockSize)
	pad := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(data, pad...)
}

// pkcs7Unpad removes PKCS7 padding.
func pkcs7Unpad(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty data")
	}
	padding := int(data[len(data)-1])
	if padding > len(data) || padding > aes.BlockSize {
		return nil, fmt.Errorf("invalid padding")
	}
	for i := len(data) - padding; i < len(data); i++ {
		if data[i] != byte(padding) {
			return nil, fmt.Errorf("invalid padding")
		}
	}
	return data[:len(data)-padding], nil
}

// ParseAesKey parses a base64-encoded AES key.
// Two encodings are supported:
//   - base64(raw 16 bytes) for images
//   - base64(hex string of 16 bytes) for file/voice/video
func ParseAesKey(aesKeyBase64 string) ([]byte, error) {
	decoded, err := base64.StdEncoding.DecodeString(aesKeyBase64)
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}

	if len(decoded) == 16 {
		return decoded, nil
	}

	// Check if it's a 32-char hex string
	if len(decoded) == 32 {
		hexStr := string(decoded)
		matched, _ := regexp.MatchString("^[0-9a-fA-F]{32}$", hexStr)
		if matched {
			return hex.DecodeString(hexStr)
		}
	}

	return nil, fmt.Errorf("aes_key must decode to 16 raw bytes or 32-char hex string, got %d bytes", len(decoded))
}

// ecbEncrypter is a helper for ECB encryption.
type ecbEncrypter struct {
	b         cipher.Block
	blockSize int
}

// ecbDecrypter is a helper for ECB decryption.
type ecbDecrypter struct {
	b         cipher.Block
	blockSize int
}
