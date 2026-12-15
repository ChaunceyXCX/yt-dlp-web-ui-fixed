package user

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"golang.org/x/crypto/bcrypt"
)

const TOKEN_COOKIE_NAME = "jwt-yt-dlp-webui"

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	auth := config.Instance().Authentication

	if !auth.HasCredentials() {
		http.Error(w, "authentication is enabled but no username/password is configured on the server", http.StatusInternalServerError)
		return
	}

	if !VerifyPassword(req.Password) || auth.Username != req.Username {
		http.Error(w, "invalid username or password", http.StatusBadRequest)
		return
	}

	expiresAt := time.Now().Add(time.Hour * 24 * 30)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"expiresAt": expiresAt,
		"username":  req.Username,
	})

	tokenString, err := token.SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if err := json.NewEncoder(w).Encode(tokenString); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func Logout(w http.ResponseWriter, r *http.Request) {
	cookie := &http.Cookie{
		Name:     TOKEN_COOKIE_NAME,
		HttpOnly: true,
		Secure:   false,
		Expires:  time.Now(),
		Value:    "",
		Path:     "/",
	}

	http.SetCookie(w, cookie)
}

// VerifyPassword checks the submitted password against the configured bcrypt
// hash, falling back to a constant time comparison with the plaintext password.
func VerifyPassword(password string) bool {
	auth := config.Instance().Authentication

	if auth.PasswordHash != "" {
		return bcrypt.CompareHashAndPassword([]byte(auth.PasswordHash), []byte(password)) == nil
	}

	if auth.Password == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(auth.Password), []byte(password)) == 1
}

// HashPassword returns a bcrypt hash suitable for authentication.password_hash.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hash), nil
}

// Config reports which authentication methods are available.
//
// It is intentionally public: the login page needs it to hide the OpenID
// button when no provider is configured (the endpoint used to redirect to an
// empty authorization url instead).
func Config(w http.ResponseWriter, r *http.Request) {
	cfg := config.Instance()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		RequireAuth  bool `json:"require_auth"`
		OpenID       bool `json:"openid"`
		HasPassword  bool `json:"has_password"`
		HasPlaintext bool `json:"has_plaintext_password"`
	}{
		RequireAuth:  cfg.Authentication.RequireAuth,
		OpenID:       cfg.OpenId.UseOpenId,
		HasPassword:  cfg.Authentication.HasCredentials(),
		HasPlaintext: cfg.Authentication.Password != "" && cfg.Authentication.PasswordHash == "",
	})
}
