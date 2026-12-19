// Package security: PBKDF2-HMAC-SHA256 password hashing, HMAC-SHA256 JWT,
// RFC 6238 TOTP. Standard library only, no external services.
package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"net/url"
	"strings"
	"time"
)

const (
	PBKDF2Iters  = 210000
	PBKDF2KeyLen = 32
	SaltLen      = 16
)

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hl := prf.Size()
	blocks := (keyLen + hl - 1) / hl
	out := make([]byte, 0, blocks*hl)
	buf := make([]byte, 4)
	for i := 1; i <= blocks; i++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(buf, uint32(i))
		prf.Write(buf)
		u := prf.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for j := 1; j < iter; j++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(nil)
			for k := range t {
				t[k] ^= u[k]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// HashPassword returns "pbkdf2-sha256$iters$salthex$keyhex".
func HashPassword(password string) (string, error) {
	salt := make([]byte, SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := pbkdf2SHA256([]byte(password), salt, PBKDF2Iters, PBKDF2KeyLen)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", PBKDF2Iters, hex.EncodeToString(salt), hex.EncodeToString(key)), nil
}

// VerifyPassword recomputes the key and compares in constant time.
func VerifyPassword(stored, password string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil {
		return false
	}
	var iters int
	if n, err := fmt.Sscanf(parts[1], "%d", &iters); n != 1 || err != nil || iters <= 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, iters, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func b64u(v []byte) string { return base64.RawURLEncoding.EncodeToString(v) }

// SignJWT builds an HS256 JWT from any JSON-marshalable claims.
func SignJWT(secret []byte, claims interface{}) (string, error) {
	head := b64u([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signing := head + "." + b64u(body)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signing))
	return signing + "." + b64u(mac.Sum(nil)), nil
}

// VerifyJWT checks the signature, then unmarshals the claims. A struct type
// implementing Expired() gets its expiry enforced here.
func VerifyJWT(secret []byte, token string, claims interface{}) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return errors.New("format de jeton invalide")
	}
	signing := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signing))
	want := b64u(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(want), []byte(parts[2])) != 1 {
		return errors.New("signature invalide")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return errors.New("charge utile invalide")
	}
	if err := json.Unmarshal(raw, claims); err != nil {
		return err
	}
	if ec, ok := claims.(interface{ Expired() bool }); ok && ec.Expired() {
		return errors.New("jeton expire")
	}
	return nil
}

// NewTokenID returns a random 24-hex-char id for orders, plans, files, etc.
func NewTokenID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// NewCode returns a random lowercase alphanumeric string (checkout ids).
func NewCode(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	limit := big.NewInt(int64(len(alphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, limit)
		if err != nil {
			panic("crypto/rand indisponible: " + err.Error())
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}

// NewNumericCode returns an n-digit random numeric code (transfer confirmation).
func NewNumericCode(n int) string {
	out := make([]byte, n)
	limit := big.NewInt(10)
	for i := range out {
		v, err := rand.Int(rand.Reader, limit)
		if err != nil {
			panic("crypto/rand indisponible: " + err.Error())
		}
		out[i] = byte('0' + v.Int64())
	}
	return string(out)
}

// NewTOTPSecret returns a base32 shared secret (no padding) for 6-digit codes.
func NewTOTPSecret() string {
	key := make([]byte, 20)
	rand.Read(key)
	return strings.TrimRight(base32.StdEncoding.EncodeToString(key), "=")
}

func totpAt(secretB32 string, counter uint64) string {
	padded := secretB32
	if m := len(padded) % 8; m != 0 {
		padded += strings.Repeat("=", 8-m)
	}
	key, err := base32.StdEncoding.DecodeString(strings.ToUpper(padded))
	if err != nil {
		return ""
	}
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, counter)
	var h hash.Hash = hmac.New(sha1.New, key)
	h.Write(buf)
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := uint32(sum[off]&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%06d", code%1000000)
}

// TOTPCode returns the current 6-digit code for a secret.
func TOTPCode(secretB32 string) string {
	return totpAt(secretB32, uint64(time.Now().Unix())/30)
}

// ValidateTOTP accepts a +/- 1 step (30 s) clock drift window.
// ValidateTOTPStep reports whether code matches the current 30-second window
// (or one step on each side for clock drift) and returns the matched counter.
// The caller stores the counter so the same code cannot be replayed inside the
// 90-second acceptance window.
func ValidateTOTPStep(secretB32, code string) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	for i := uint64(0); i <= 2; i++ {
		step := uint64(time.Now().Unix())/30 + 1 - i
		if subtle.ConstantTimeCompare([]byte(totpAt(secretB32, step)), []byte(code)) == 1 {
			return int64(step), true
		}
	}
	return 0, false
}

func ValidateTOTP(secretB32, code string) bool {
	_, ok := ValidateTOTPStep(secretB32, code)
	return ok
}

// OTPAuthURL builds the provisioning URI locally, no external QR service.
func OTPAuthURL(secretB32, issuer, account string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secretB32)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}
