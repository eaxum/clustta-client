package extensions

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
)

const (
	signatureSchemaVersion    = 1
	signatureAlgorithmEd25519 = "ed25519"
	officialExtensionsKeyID   = "eaxum-extensions-2026"
	officialExtensionsOwner   = "Eaxum"
)

// TrustRoot identifies a trusted Ed25519 public key for extension registries.
type TrustRoot struct {
	KeyID        string
	Owner        string
	PublicKeyB64 string
}

// RegistrySignature is the detached Ed25519 signature envelope for registry.json.
type RegistrySignature struct {
	SchemaVersion int    `json:"schemaVersion"`
	Algorithm     string `json:"algorithm"`
	KeyID         string `json:"keyId"`
	SignedAt      string `json:"signedAt"`
	PayloadSHA256 string `json:"payloadSha256"`
	Signature     string `json:"signature"`
}

// OfficialTrustRoots returns the embedded public keys trusted for official registries.
func OfficialTrustRoots() []TrustRoot {
	return []TrustRoot{
		{
			KeyID:        officialExtensionsKeyID,
			Owner:        officialExtensionsOwner,
			PublicKeyB64: "TPwQS+a5HWStU57tDv5nZ1hUdk3/EfNOe4igqo2g6Ls=",
		},
	}
}

// VerifyRegistrySignature checks whether rawSignature is a valid Ed25519 signature over rawPayload.
func VerifyRegistrySignature(rawPayload, rawSignature []byte, roots []TrustRoot) (RegistrySignature, bool) {
	if len(rawPayload) == 0 || len(rawSignature) == 0 {
		return RegistrySignature{}, false
	}
	var envelope RegistrySignature
	if err := json.Unmarshal(rawSignature, &envelope); err != nil {
		return RegistrySignature{}, false
	}
	if envelope.SchemaVersion != signatureSchemaVersion || envelope.Algorithm != signatureAlgorithmEd25519 {
		return envelope, false
	}
	payloadDigest := sha256.Sum256(rawPayload)
	if !strings.EqualFold(envelope.PayloadSHA256, hex.EncodeToString(payloadDigest[:])) {
		return envelope, false
	}
	publicKey, ok := findTrustedPublicKey(envelope.KeyID, roots)
	if !ok {
		return envelope, false
	}
	sigBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(envelope.Signature))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return envelope, false
	}
	return envelope, ed25519.Verify(publicKey, rawPayload, sigBytes)
}

func findTrustedPublicKey(keyID string, roots []TrustRoot) (ed25519.PublicKey, bool) {
	for _, root := range roots {
		if root.KeyID != keyID || strings.TrimSpace(root.PublicKeyB64) == "" {
			continue
		}
		rawKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(root.PublicKeyB64))
		if err != nil || len(rawKey) != ed25519.PublicKeySize {
			continue
		}
		return ed25519.PublicKey(rawKey), true
	}
	return nil, false
}
