package security

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

// RFC 7914 reference vector for PBKDF2-HMAC-SHA256:
// P="password", S="salt", c=1, dkLen=32.
func TestPBKDF2KnownVector(t *testing.T) {
	want := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	got := hex.EncodeToString(pbkdf2SHA256([]byte("password"), []byte("salt"), 1, 32))
	if got != want {
		t.Fatalf("pbkdf2 = %s, want %s", got, want)
	}
}

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("Maitre2025!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		t.Fatalf("format de hash inattendu: %q", hash)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$210000$") {
		t.Fatalf("iterations attendues 210000, hash = %q", hash)
	}
	if !VerifyPassword(hash, "Maitre2025!") {
		t.Fatal("le bon mot de passe doit etre accepte")
	}
	if VerifyPassword(hash, "Maitre2025") {
		t.Fatal("un mot de passe faux doit etre refuse")
	}
	if VerifyPassword("n'importe-quoi", "Maitre2025!") {
		t.Fatal("un hash malforme doit etre refuse")
	}
}

func TestHashPasswordUniqueSalt(t *testing.T) {
	a, _ := HashPassword("Prof2025!")
	b, _ := HashPassword("Prof2025!")
	if a == b {
		t.Fatal("deux hachages du meme mot de passe doivent differer (sel unique)")
	}
	if !VerifyPassword(a, "Prof2025!") || !VerifyPassword(b, "Prof2025!") {
		t.Fatal("les deux hachages doivent verifier le mot de passe")
	}
}

type testClaims struct {
	Sub string `json:"sub"`
	Exp int64  `json:"exp"`
}

func (c *testClaims) Expired() bool { return time.Now().Unix() > c.Exp }

func TestJWTRoundTrip(t *testing.T) {
	secret := []byte("secret-de-test-1234567890-abcdef")
	tok, err := SignJWT(secret, &testClaims{Sub: "u-amina", Exp: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		t.Fatalf("SignJWT: %v", err)
	}
	if len(strings.Split(tok, ".")) != 3 {
		t.Fatalf("un JWT doit avoir 3 segments, recu %q", tok)
	}
	var out testClaims
	if err := VerifyJWT(secret, tok, &out); err != nil {
		t.Fatalf("VerifyJWT: %v", err)
	}
	if out.Sub != "u-amina" {
		t.Fatalf("sub = %q, want u-amina", out.Sub)
	}
}

func TestJWTRejectsWrongSecretAndTampering(t *testing.T) {
	secret := []byte("secret-de-test-1234567890-abcdef")
	tok, _ := SignJWT(secret, &testClaims{Sub: "u-karim", Exp: time.Now().Add(time.Hour).Unix()})

	var out testClaims
	if err := VerifyJWT([]byte("un-autre-secret-de-32-octets-minimum"), tok, &out); err == nil {
		t.Fatal("une signature avec un autre secret doit echouer")
	}
	parts := strings.Split(tok, ".")
	// Le dernier caractere d'une signature base64url porte des bits non
	// significatifs: le falsifier la-dessus peut laisser le jeton identique.
	// On inverse donc le premier caractere, dont les 6 bits comptent toujours.
	flip := "B"
	if parts[2][:1] == "B" {
		flip = "A"
	}
	tampered := parts[0] + "." + parts[1] + "." + flip + parts[2][1:]
	if tampered == tok {
		t.Fatal("la falsification ne change pas le jeton")
	}
	if err := VerifyJWT(secret, tampered, &out); err == nil {
		t.Fatal("une signature modifiee doit echouer")
	}
	if err := VerifyJWT(secret, "pas-un-jwt", &out); err == nil {
		t.Fatal("un jeton malforme doit echouer")
	}
}

func TestJWTExpiry(t *testing.T) {
	secret := []byte("secret-de-test-1234567890-abcdef")
	tok, _ := SignJWT(secret, &testClaims{Sub: "u-sara", Exp: time.Now().Add(-time.Minute).Unix()})
	var out testClaims
	if err := VerifyJWT(secret, tok, &out); err == nil {
		t.Fatal("un jeton expire doit etre refuse")
	}
}

func TestTOTP(t *testing.T) {
	secret := NewTOTPSecret()
	if secret == "" || strings.Contains(secret, "=") {
		t.Fatalf("secret base32 sans padding attendu, recu %q", secret)
	}
	code := TOTPCode(secret)
	if len(code) != 6 {
		t.Fatalf("code a 6 chiffres attendu, recu %q", code)
	}
	if !ValidateTOTP(secret, code) {
		t.Fatal("le code courant doit etre valide")
	}
	if ValidateTOTP(secret, "12345") {
		t.Fatal("un code de 5 chiffres doit etre refuse")
	}
	if ValidateTOTP(secret, "abcdef") {
		t.Fatal("un code non numerique doit etre refuse")
	}
	url := OTPAuthURL(secret, "Plateforme", "amina.belkacem@plateforme.dz")
	if !strings.HasPrefix(url, "otpauth://totp/") || !strings.Contains(url, "secret="+secret) {
		t.Fatalf("URL otpauth invalide: %q", url)
	}
}

func TestTokenIDsAndCodes(t *testing.T) {
	id := NewTokenID()
	if len(id) != 24 {
		t.Fatalf("id de 24 caracteres attendu, recu %q", id)
	}
	if id == NewTokenID() {
		t.Fatal("deux identifiants doivent differer")
	}
	c := NewCode(10)
	if len(c) != 10 {
		t.Fatalf("code de 10 caracteres attendu, recu %q", c)
	}
	n := NewNumericCode(6)
	if len(n) != 6 {
		t.Fatalf("code numerique de 6 chiffres attendu, recu %q", n)
	}
	for _, r := range n {
		if r < '0' || r > '9' {
			t.Fatalf("code numerique attendu, recu %q", n)
		}
	}
}
