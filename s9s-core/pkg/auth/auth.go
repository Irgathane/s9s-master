package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	// Ed25519 key sizes
	PrivateKeySize = ed25519.PrivateKeySize // 64 bytes
	PublicKeySize  = ed25519.PublicKeySize  // 32 bytes
	SignatureSize  = ed25519.SignatureSize  // 64 bytes
)

var (
	// Key encoding
	KeyEncoding = base64.StdEncoding
)

// KeyPair holds an Ed25519 keypair
type KeyPair struct {
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
}

// GenerateKeyPair creates a new Ed25519 keypair
func GenerateKeyPair() (*KeyPair, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate keypair: %w", err)
	}
	return &KeyPair{
		PrivateKey: priv,
		PublicKey:  pub,
	}, nil
}

// PrivateKeyToString encodes private key to base64 string
func PrivateKeyToString(priv ed25519.PrivateKey) string {
	return KeyEncoding.EncodeToString(priv)
}

// PublicKeyToString encodes public key to base64 string
func PublicKeyToString(pub ed25519.PublicKey) string {
	return KeyEncoding.EncodeToString(pub)
}

// StringToPrivateKey decodes base64 string to private key
func StringToPrivateKey(s string) (ed25519.PrivateKey, error) {
	data, err := KeyEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("decode private key: %w", err)
	}
	if len(data) != PrivateKeySize {
		return nil, errors.New("invalid private key length")
	}
	return ed25519.PrivateKey(data), nil
}

// StringToPublicKey decodes base64 string to public key
func StringToPublicKey(s string) (ed25519.PublicKey, error) {
	data, err := KeyEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("decode public key: %w", err)
	}
	if len(data) != PublicKeySize {
		return nil, errors.New("invalid public key length")
	}
	return ed25519.PublicKey(data), nil
}

// Sign signs a message with the private key
func Sign(priv ed25519.PrivateKey, message []byte) []byte {
	return ed25519.Sign(priv, message)
}

// Verify verifies a signature with the public key
func Verify(pub ed25519.PublicKey, message, signature []byte) bool {
	if len(signature) != SignatureSize {
		return false
	}
	return ed25519.Verify(pub, message, signature)
}

// ============================================================
// Challenge-Response Authentication
// ============================================================

// Challenge is a random nonce sent by the agent
type Challenge []byte

// GenerateChallenge creates a new random challenge
func GenerateChallenge() (Challenge, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return Challenge(b), nil
}

// ChallengeString encodes challenge to base64
func (c Challenge) String() string {
	return KeyEncoding.EncodeToString(c)
}

// ParseChallenge decodes base64 challenge
func ParseChallenge(s string) (Challenge, error) {
	data, err := KeyEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return Challenge(data), nil
}

// Response is the signed challenge
type Response []byte

// CreateResponse signs the challenge with private key
func CreateResponse(priv ed25519.PrivateKey, challenge Challenge) Response {
	return Response(Sign(priv, challenge))
}

// ResponseString encodes response to base64
func (r Response) String() string {
	return KeyEncoding.EncodeToString(r)
}

// ParseResponse decodes base64 response
func ParseResponse(s string) (Response, error) {
	data, err := KeyEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return Response(data), nil
}

// VerifyResponse checks if response is valid for challenge
func VerifyResponse(pub ed25519.PublicKey, challenge Challenge, response Response) bool {
	return Verify(pub, challenge, response)
}

// ============================================================
// Token Format (for config files)
// ============================================================

// Token represents an authentication token (private key + metadata)
type Token struct {
	PrivateKey string `json:"private_key" toml:"private_key"`
	Name       string `json:"name,omitempty" toml:"name,omitempty"`
	CreatedAt  int64  `json:"created_at" toml:"created_at"`
}

// NewToken creates a token from a keypair
func NewToken(kp *KeyPair, name string) *Token {
	return &Token{
		PrivateKey: PrivateKeyToString(kp.PrivateKey),
		Name:       name,
		CreatedAt:  0, // will be set by caller
	}
}

// KeyPair returns the keypair from token
func (t *Token) KeyPair() (*KeyPair, error) {
	priv, err := StringToPrivateKey(t.PrivateKey)
	if err != nil {
		return nil, err
	}
	return &KeyPair{
		PrivateKey: priv,
		PublicKey:  priv.Public().(ed25519.PublicKey),
	}, nil
}

// PublicKeyString returns the public key as base64 string
func (t *Token) PublicKeyString() (string, error) {
	kp, err := t.KeyPair()
	if err != nil {
		return "", err
	}
	return PublicKeyToString(kp.PublicKey), nil
}

// ============================================================
// AuthorizedKeys File Format (agent side)
// ============================================================

// AuthorizedKey represents one authorized controller
type AuthorizedKey struct {
	Name        string   `json:"name" toml:"name"`
	PublicKey   string   `json:"public_key" toml:"public_key"`
	CreatedAt   int64    `json:"created_at" toml:"created_at"`
	Permissions []string `json:"permissions,omitempty" toml:"permissions,omitempty"`
}

// AuthorizedKeysFile is the on-disk format for agent config
type AuthorizedKeysFile struct {
	Keys []AuthorizedKey `json:"keys" toml:"keys"`
}

// ParseAuthorizedKeysFile loads authorized keys from agent-config TOML
// ([[agent.authorized_keys]] entries, as s9s-keygen auth-config emits).
func ParseAuthorizedKeysFile(data []byte) (*AuthorizedKeysFile, error) {
	var wrapper struct {
		Agent struct {
			Keys []AuthorizedKey `toml:"authorized_keys"`
		} `toml:"agent"`
	}
	if err := toml.Unmarshal(data, &wrapper); err != nil {
		return nil, fmt.Errorf("parse authorized keys: %w", err)
	}
	return &AuthorizedKeysFile{Keys: wrapper.Agent.Keys}, nil
}

// VerifyRequest verifies a gRPC request signature
// The request should include a signature of the request payload
func VerifyRequest(pub ed25519.PublicKey, payload, signature []byte) bool {
	return Verify(pub, payload, signature)
}

// ============================================================
// gRPC Metadata Keys
// ============================================================

const (
	// Metadata keys for gRPC auth
	MetadataChallenge = "x-s9s-challenge"  // base64 challenge (agent -> controller)
	MetadataResponse  = "x-s9s-response"   // base64 signed challenge (controller -> agent)
	MetadataPublicKey = "x-s9s-public-key" // base64 public key (controller -> agent)
	MetadataTimestamp = "x-s9s-timestamp"  // unix micro timestamp
	MetadataSignature = "x-s9s-signature"  // base64 signature, see RequestSigningMessage
)

// BuildAuthMetadata creates gRPC metadata for authenticated calls.
// Only the public key ever leaves the controller; the private key stays local.
func BuildAuthMetadata(token *Token) map[string]string {
	kp, err := token.KeyPair()
	if err != nil {
		return map[string]string{}
	}
	return map[string]string{
		MetadataPublicKey: PublicKeyToString(kp.PublicKey),
	}
}

// VerifyAuthMetadata verifies gRPC metadata on agent side
func VerifyAuthMetadata(md map[string][]string, authorizedKeys *AuthorizedKeysFile) (*AuthorizedKey, error) {
	// Extract public key from metadata
	pubKeyVals := md[MetadataPublicKey]
	if len(pubKeyVals) == 0 {
		return nil, errors.New("missing public key in metadata")
	}
	pubKey, err := StringToPublicKey(pubKeyVals[0])
	if err != nil {
		return nil, fmt.Errorf("invalid public key: %w", err)
	}

	// Find matching authorized key
	for _, ak := range authorizedKeys.Keys {
		authPub, err := StringToPublicKey(ak.PublicKey)
		if err != nil {
			continue
		}
		if ed25519.PublicKey(authPub).Equal(pubKey) {
			return &ak, nil
		}
	}

	return nil, errors.New("unauthorized: public key not found")
}

// ============================================================
// Per-request signing (v2 spec: method + SHA-256(payload) + timestamp)
// ============================================================

// RequestTimeWindow bounds how far a request timestamp may drift from the
// agent's clock. Key validity has no expiry; this only limits replay.
const RequestTimeWindow = 300 * time.Second

// RequestSigningMessage is the exact byte layout both sides sign/verify:
// full method name, hex SHA-256 of the serialized request, decimal µs
// timestamp, each on its own line.
func RequestSigningMessage(method string, payload []byte, timestampUs int64) []byte {
	sum := sha256.Sum256(payload)
	return []byte(method + "\n" + hex.EncodeToString(sum[:]) + "\n" + strconv.FormatInt(timestampUs, 10))
}

// BuildRequestMetadata creates the signed gRPC metadata for one RPC.
func BuildRequestMetadata(token *Token, method string, payload []byte) (map[string]string, error) {
	kp, err := token.KeyPair()
	if err != nil {
		return nil, fmt.Errorf("token keypair: %w", err)
	}
	ts := time.Now().UnixMicro()
	sig := Sign(kp.PrivateKey, RequestSigningMessage(method, payload, ts))
	return map[string]string{
		MetadataPublicKey: PublicKeyToString(kp.PublicKey),
		MetadataTimestamp: strconv.FormatInt(ts, 10),
		MetadataSignature: KeyEncoding.EncodeToString(sig),
	}, nil
}

// VerifyRequestMetadata checks one RPC on the agent side: the key must be
// authorized, the timestamp inside the window, and the signature valid for
// this exact method and payload. now is a parameter so tests can fake time.
func VerifyRequestMetadata(md map[string][]string, method string, payload []byte, keys *AuthorizedKeysFile, now time.Time) (*AuthorizedKey, error) {
	ak, err := VerifyAuthMetadata(md, keys)
	if err != nil {
		return nil, err
	}

	tsVals := md[MetadataTimestamp]
	if len(tsVals) == 0 {
		return nil, errors.New("missing timestamp in metadata")
	}
	ts, err := strconv.ParseInt(tsVals[0], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid timestamp: %w", err)
	}
	drift := now.Sub(time.UnixMicro(ts))
	if drift < -RequestTimeWindow || drift > RequestTimeWindow {
		return nil, errors.New("request timestamp outside the allowed window")
	}

	sigVals := md[MetadataSignature]
	if len(sigVals) == 0 {
		return nil, errors.New("missing signature in metadata")
	}
	sig, err := KeyEncoding.DecodeString(sigVals[0])
	if err != nil {
		return nil, fmt.Errorf("invalid signature encoding: %w", err)
	}
	pub, err := StringToPublicKey(ak.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("authorized key corrupt: %w", err)
	}
	if !Verify(pub, RequestSigningMessage(method, payload, ts), sig) {
		return nil, errors.New("signature does not match method/payload/timestamp")
	}
	return ak, nil
}
