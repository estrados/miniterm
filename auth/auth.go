package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/joho/godotenv"
)

const (
	cookieName    = "miniterminal_session"
	sessionMaxAge = 24 * time.Hour
)

var (
	validUser string
	validPass string

	sessionsMu sync.RWMutex
	sessions   = make(map[string]time.Time)
)

// Init loads credentials from .env and environment. Must be called before handlers.
func Init() {
	_ = godotenv.Overload()

	validUser = os.Getenv("MINI_USER")
	validPass = os.Getenv("MINI_PASS")

	if validUser == "" || validPass == "" {
		log.Fatal("MINI_USER and MINI_PASS must be set (via .env or environment)")
	}
}

// Middleware wraps an http.Handler with session-based authentication.
// Unauthenticated requests are redirected to /login.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil || !validSession(cookie.Value) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// LoginHandler handles GET /login (render form) and POST /login (validate).
func LoginHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, loginPage(""))
		case http.MethodPost:
			user := r.FormValue("username")
			pass := r.FormValue("password")

			userOK := subtle.ConstantTimeCompare([]byte(user), []byte(validUser)) == 1
			passOK := subtle.ConstantTimeCompare([]byte(pass), []byte(validPass)) == 1

			if !userOK || !passOK {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				fmt.Fprint(w, loginPage("Invalid username or password"))
				return
			}

			token := newSession()
			http.SetCookie(w, &http.Cookie{
				Name:     cookieName,
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				MaxAge:   int(sessionMaxAge.Seconds()),
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func newSession() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	token := hex.EncodeToString(b)

	sessionsMu.Lock()
	sessions[token] = time.Now().Add(sessionMaxAge)
	sessionsMu.Unlock()

	return token
}

func validSession(token string) bool {
	sessionsMu.RLock()
	expiry, ok := sessions[token]
	sessionsMu.RUnlock()

	if !ok {
		return false
	}
	if time.Now().After(expiry) {
		sessionsMu.Lock()
		delete(sessions, token)
		sessionsMu.Unlock()
		return false
	}
	return true
}

func loginPage(errMsg string) string {
	errHTML := ""
	if errMsg != "" {
		errHTML = `<p style="color:#f7768e;margin-bottom:16px">` + errMsg + `</p>`
	}

	return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>miniterminal — login</title>
  <style>
    *, *::before, *::after { margin:0; padding:0; box-sizing:border-box; }
    body {
      background: #1a1b26;
      color: #c0caf5;
      font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
      display: flex;
      align-items: center;
      justify-content: center;
      height: 100vh;
    }
    .card {
      background: #24283b;
      border-radius: 8px;
      padding: 32px;
      width: 320px;
    }
    h1 { font-size: 20px; margin-bottom: 24px; }
    label { display: block; font-size: 14px; margin-bottom: 4px; color: #7aa2f7; }
    input[type="text"], input[type="password"] {
      width: 100%;
      padding: 8px 10px;
      margin-bottom: 16px;
      border: 1px solid #414868;
      border-radius: 4px;
      background: #1a1b26;
      color: #c0caf5;
      font-size: 14px;
    }
    input:focus { outline: none; border-color: #7aa2f7; }
    button {
      width: 100%;
      padding: 10px;
      background: #7aa2f7;
      color: #1a1b26;
      border: none;
      border-radius: 4px;
      font-size: 14px;
      font-weight: 600;
      cursor: pointer;
    }
    button:hover { background: #89b4fa; }
  </style>
</head>
<body>
  <div class="card">
    <h1>miniterminal</h1>
    ` + errHTML + `
    <form method="POST" action="/login">
      <label for="username">Username</label>
      <input type="text" id="username" name="username" autofocus required>
      <label for="password">Password</label>
      <input type="password" id="password" name="password" required>
      <button type="submit">Log in</button>
    </form>
  </div>
</body>
</html>`
}
