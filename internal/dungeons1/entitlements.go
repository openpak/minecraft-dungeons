package dungeons1

import (
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"strings"
)

// ridcrSalt is the 16-byte client salt appended to requestId before MD5 hashing
// in Minecraft Dungeons v1.17.0.0's entitlements validator.
const ridcrSalt = "dWQ7LC6!FQB0rwQ4"

// EntitlementSigner signs Mojang-compatible RS256 JWTs for POST /entitlements/*.
type EntitlementSigner struct {
	key *rsa.PrivateKey
}

// NewEntitlementSigner constructs a signer from an RSA private key.
func NewEntitlementSigner(key *rsa.PrivateKey) *EntitlementSigner {
	if key == nil {
		return nil
	}
	return &EntitlementSigner{key: key}
}

// LoadEntitlementSigner loads a PKCS#8 or PKCS#1 RSA private key from a PEM file.
// Returns (nil, nil) when path is empty or does not exist.
func LoadEntitlementSigner(path string) (*EntitlementSigner, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read entitlements key: %w", err)
	}
	return ParseEntitlementSigner(raw)
}

// ParseEntitlementSigner parses a PEM-encoded PKCS#8 or PKCS#1 RSA private key.
func ParseEntitlementSigner(pemBytes []byte) (*EntitlementSigner, error) {
	blk, _ := pem.Decode(pemBytes)
	if blk == nil {
		return nil, fmt.Errorf("parse entitlements key: invalid PEM")
	}
	if k, err := x509.ParsePKCS8PrivateKey(blk.Bytes); err == nil {
		rk, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("parse entitlements key: expected RSA key, got %T", k)
		}
		return &EntitlementSigner{key: rk}, nil
	}
	rk, err := x509.ParsePKCS1PrivateKey(blk.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse entitlements key: %w", err)
	}
	return &EntitlementSigner{key: rk}, nil
}

// PublicKey returns the RSA public key matching this signer.
func (s *EntitlementSigner) PublicKey() *rsa.PublicKey {
	if s == nil || s.key == nil {
		return nil
	}
	return &s.key.PublicKey
}

// ComputeRIDCR computes the client's 16-char lowercase hex request-ID challenge
// response: md5(requestId + "dWQ7LC6!FQB0rwQ4")[5:21].
func ComputeRIDCR(requestID string) string {
	sum := md5.Sum([]byte(requestID + ridcrSalt))
	return hex.EncodeToString(sum[:])[5:21]
}

func (s *EntitlementSigner) signRS256(payload any) (string, error) {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	pl := base64.RawURLEncoding.EncodeToString(body)
	signingInput := hdr + "." + pl
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// BuildResponse constructs the signed JSON payload for POST /entitlements/<platform>.
func (s *EntitlementSigner) BuildResponse(signerID, requestID, platform string, names []string) (map[string]any, error) {
	type itemWire struct {
		Name          string `json:"name"`
		Signature     string `json:"signature"`
		GameReference string `json:"gameReference"`
	}
	type entName struct {
		Name string `json:"name"`
	}
	items := make([]itemWire, 0, len(names))
	ents := make([]entName, 0, len(names))
	for _, name := range names {
		sig, err := s.signRS256(map[string]any{
			"signerId": signerID,
			"name":     name,
		})
		if err != nil {
			return nil, fmt.Errorf("sign item %s: %w", name, err)
		}
		items = append(items, itemWire{
			Name:          name,
			Signature:     sig,
			GameReference: "dungeons",
		})
		ents = append(ents, entName{Name: name})
	}
	outer, err := s.signRS256(map[string]any{
		"signerId":     signerID,
		"ridcr":        ComputeRIDCR(requestID),
		"platform":     platform,
		"entitlements": ents,
	})
	if err != nil {
		return nil, fmt.Errorf("sign envelope: %w", err)
	}
	return map[string]any{
		"items":     items,
		"signature": outer,
	}, nil
}
