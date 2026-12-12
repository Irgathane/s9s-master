package auth

import (
	"crypto/ed25519"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSignVerifyRoundtrip(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("s9s request payload")
	sig := Sign(kp.PrivateKey, msg)
	if !Verify(kp.PublicKey, msg, sig) {
		t.Error("valid signature rejected")
	}
	if Verify(kp.PublicKey, []byte("tampered"), sig) {
		t.Error("tampered message accepted")
	}
	if Verify(kp.PublicKey, msg, sig[:len(sig)-1]) {
		t.Error("short signature accepted")
	}
}

func TestChallengeResponse(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := GenerateChallenge()
	if err != nil {
		t.Fatal(err)
	}
	response := CreateResponse(kp.PrivateKey, challenge)
	if !VerifyResponse(kp.PublicKey, challenge, response) {
		t.Error("valid challenge response rejected")
	}

	encoded := challenge.String()
	decoded, err := ParseChallenge(encoded)
	if err != nil || string(decoded) != string(challenge) {
		t.Error("challenge base64 roundtrip failed")
	}
	respEncoded := response.String()
	respDecoded, err := ParseResponse(respEncoded)
	if err != nil || !VerifyResponse(kp.PublicKey, challenge, respDecoded) {
		t.Error("response base64 roundtrip failed")
	}
}

func TestKeyEncodingRoundtrip(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	priv, err := StringToPrivateKey(PrivateKeyToString(kp.PrivateKey))
	if err != nil || !priv.Equal(kp.PrivateKey) {
		t.Error("private key roundtrip failed")
	}
	pub, err := StringToPublicKey(PublicKeyToString(kp.PublicKey))
	if err != nil || !pub.Equal(kp.PublicKey) {
		t.Error("public key roundtrip failed")
	}
	if _, err := StringToPrivateKey("not base64!"); err == nil {
		t.Error("invalid base64 accepted")
	}
	if _, err := StringToPrivateKey("aGVsbG8="); err == nil {
		t.Error("wrong-length key accepted")
	}
}

func TestTokenRoundtrip(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	token := NewToken(kp, "controller")
	got, err := token.KeyPair()
	if err != nil || !got.PrivateKey.Equal(kp.PrivateKey) {
		t.Error("token keypair roundtrip failed")
	}
	pub, err := token.PublicKeyString()
	if err != nil || pub != PublicKeyToString(kp.PublicKey) {
		t.Error("token public key mismatch")
	}
}

// The private key must never leave the controller.
func TestBuildAuthMetadataNeverLeaksPrivateKey(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	token := NewToken(kp, "controller")
	md := BuildAuthMetadata(token)

	if md[MetadataPublicKey] != PublicKeyToString(kp.PublicKey) {
		t.Error("public key missing from metadata")
	}
	for k, v := range md {
		if v == token.PrivateKey || strings.Contains(v, token.PrivateKey) {
			t.Errorf("metadata key %q leaks the private key", k)
		}
	}
	if len(md) != 1 {
		t.Errorf("expected only the public key, got %d entries", len(md))
	}

	bad := BuildAuthMetadata(&Token{PrivateKey: "garbage"})
	if len(bad) != 0 {
		t.Error("invalid token should produce empty metadata")
	}
}

// signedMD builds request metadata with a caller-chosen timestamp so tests
// can exercise the replay window.
func signedMD(t *testing.T, priv ed25519.PrivateKey, method string, payload []byte, ts int64) map[string][]string {
	t.Helper()
	sig := Sign(priv, RequestSigningMessage(method, payload, ts))
	return map[string][]string{
		MetadataPublicKey: {PublicKeyToString(priv.Public().(ed25519.PublicKey))},
		MetadataTimestamp: {strconv.FormatInt(ts, 10)},
		MetadataSignature: {KeyEncoding.EncodeToString(sig)},
	}
}

func TestParseAuthorizedKeysFile(t *testing.T) {
	kp, _ := GenerateKeyPair()
	pub := PublicKeyToString(kp.PublicKey)
	data := []byte(`
[agent]
listen_addr = "0.0.0.0:5999"

[[agent.authorized_keys]]
name = "controller"
public_key = "` + pub + `"
created_at = 1700000000
`)
	keys, err := ParseAuthorizedKeysFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys.Keys) != 1 || keys.Keys[0].Name != "controller" || keys.Keys[0].PublicKey != pub {
		t.Errorf("keys not parsed: %+v", keys)
	}
	if _, err := ParseAuthorizedKeysFile([]byte("[agent")); err == nil {
		t.Error("broken TOML accepted")
	}
	empty, err := ParseAuthorizedKeysFile([]byte("[agent]\n"))
	if err != nil || len(empty.Keys) != 0 {
		t.Errorf("keyless config should parse to zero keys: %+v err=%v", empty, err)
	}
}

func TestRequestSigningRoundtrip(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	token := NewToken(kp, "controller")
	keys := &AuthorizedKeysFile{Keys: []AuthorizedKey{
		{Name: "controller", PublicKey: PublicKeyToString(kp.PublicKey)},
	}}
	method := "/s9s.v1.SystemdService/ListUnits"
	payload := []byte("serialized request")

	md, err := BuildRequestMetadata(token, method, payload)
	if err != nil {
		t.Fatal(err)
	}
	multi := map[string][]string{}
	for k, v := range md {
		multi[k] = []string{v}
	}
	ak, err := VerifyRequestMetadata(multi, method, payload, keys, time.Now())
	if err != nil || ak.Name != "controller" {
		t.Fatalf("valid signed request rejected: %v", err)
	}

	// Tampered payload, wrong method, unknown key: all rejected.
	if _, err := VerifyRequestMetadata(multi, method, []byte("tampered"), keys, time.Now()); err == nil {
		t.Error("tampered payload accepted")
	}
	if _, err := VerifyRequestMetadata(multi, "/s9s.v1.SystemdService/ControlUnit", payload, keys, time.Now()); err == nil {
		t.Error("wrong method accepted")
	}
	other, _ := GenerateKeyPair()
	emptyKeys := &AuthorizedKeysFile{Keys: []AuthorizedKey{
		{Name: "other", PublicKey: PublicKeyToString(other.PublicKey)},
	}}
	if _, err := VerifyRequestMetadata(multi, method, payload, emptyKeys, time.Now()); err == nil {
		t.Error("unknown key accepted")
	}
}

func TestRequestSigningReplayWindow(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	keys := &AuthorizedKeysFile{Keys: []AuthorizedKey{
		{Name: "c", PublicKey: PublicKeyToString(kp.PublicKey)},
	}}
	method := "/s9s.v1.HostService/HealthCheck"
	payload := []byte("x")
	now := time.Now()

	for _, offset := range []time.Duration{-400 * time.Second, 400 * time.Second} {
		ts := now.Add(offset).UnixMicro()
		md := signedMD(t, kp.PrivateKey, method, payload, ts)
		if _, err := VerifyRequestMetadata(md, method, payload, keys, now); err == nil {
			t.Errorf("timestamp %v outside window accepted", offset)
		}
	}
	// Inside the window, even with a correctly signed old-ish timestamp: ok.
	ts := now.Add(-299 * time.Second).UnixMicro()
	md := signedMD(t, kp.PrivateKey, method, payload, ts)
	if _, err := VerifyRequestMetadata(md, method, payload, keys, now); err != nil {
		t.Errorf("timestamp inside window rejected: %v", err)
	}
}

func TestRequestSigningMissingFields(t *testing.T) {
	kp, _ := GenerateKeyPair()
	keys := &AuthorizedKeysFile{Keys: []AuthorizedKey{
		{Name: "c", PublicKey: PublicKeyToString(kp.PublicKey)},
	}}
	now := time.Now()
	method := "/m"
	payload := []byte("p")

	full := signedMD(t, kp.PrivateKey, method, payload, now.UnixMicro())
	for _, drop := range []string{MetadataPublicKey, MetadataTimestamp, MetadataSignature} {
		md := map[string][]string{}
		for k, v := range full {
			if k != drop {
				md[k] = v
			}
		}
		if _, err := VerifyRequestMetadata(md, method, payload, keys, now); err == nil {
			t.Errorf("missing %s accepted", drop)
		}
	}

	badTS := signedMD(t, kp.PrivateKey, method, payload, now.UnixMicro())
	badTS[MetadataTimestamp] = []string{"not-a-number"}
	if _, err := VerifyRequestMetadata(badTS, method, payload, keys, now); err == nil {
		t.Error("unparsable timestamp accepted")
	}
}

func TestVerifyAuthMetadata(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	pubStr := PublicKeyToString(kp.PublicKey)
	keys := &AuthorizedKeysFile{Keys: []AuthorizedKey{
		{Name: "controller", PublicKey: pubStr},
	}}

	ak, err := VerifyAuthMetadata(map[string][]string{MetadataPublicKey: {pubStr}}, keys)
	if err != nil || ak.Name != "controller" {
		t.Errorf("authorized key rejected: %v", err)
	}

	other, _ := GenerateKeyPair()
	_, err = VerifyAuthMetadata(map[string][]string{
		MetadataPublicKey: {PublicKeyToString(other.PublicKey)},
	}, keys)
	if err == nil {
		t.Error("unauthorized key accepted")
	}

	_, err = VerifyAuthMetadata(map[string][]string{}, keys)
	if err == nil {
		t.Error("missing public key accepted")
	}
}
