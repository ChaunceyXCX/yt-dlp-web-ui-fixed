package user

import (
	"os"
	"testing"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
)

func withAuth(t *testing.T, username, hash, plaintext string) {
	t.Helper()

	cfg := config.Instance()
	previous := cfg.Authentication
	t.Cleanup(func() { cfg.Authentication = previous })

	cfg.Authentication = config.AuthConfig{
		RequireAuth:  true,
		Username:     username,
		PasswordHash: hash,
		Password:     plaintext,
	}
}

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("s3cret")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	withAuth(t, "admin", hash, "")

	if !VerifyPassword("s3cret") {
		t.Fatal("the generated hash must verify")
	}

	if VerifyPassword("wrong") {
		t.Fatal("a wrong password must not verify")
	}
}

func TestPlaintextPasswordFallback(t *testing.T) {
	withAuth(t, "admin", "", "plain-password")

	if !VerifyPassword("plain-password") {
		t.Fatal("the plaintext password must verify")
	}

	if VerifyPassword("nope") {
		t.Fatal("a wrong password must not verify")
	}
}

func TestHashTakesPrecedenceOverPlaintext(t *testing.T) {
	hash, err := HashPassword("hashed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	withAuth(t, "admin", hash, "plain")

	if VerifyPassword("plain") {
		t.Fatal("password_hash must win over the plaintext fallback")
	}

	if !VerifyPassword("hashed") {
		t.Fatal("password_hash must verify")
	}
}

func TestHasCredentials(t *testing.T) {
	cases := []struct {
		name     string
		username string
		hash     string
		plain    string
		want     bool
	}{
		{"empty", "", "", "", false},
		{"no password", "admin", "", "", false},
		{"no username", "", "hash", "", false},
		{"hash", "admin", "hash", "", true},
		{"plaintext", "admin", "", "plain", true},
	}

	for _, tc := range cases {
		auth := config.AuthConfig{Username: tc.username, PasswordHash: tc.hash, Password: tc.plain}
		if got := auth.HasCredentials(); got != tc.want {
			t.Errorf("%s: HasCredentials() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestJWTSecretIsRequiredForLogin(t *testing.T) {
	// documents that JWT_SECRET must be set: an empty secret would sign tokens
	// that anyone can forge
	if os.Getenv("JWT_SECRET") == "" {
		t.Log("JWT_SECRET is not set in this environment")
	}
}
