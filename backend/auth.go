package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const cookieName = "__Host-orbit"
const lifetime = 7 * 24 * time.Hour

func newToken() string {
	var raw [32]byte
	rand.Read(raw[:])
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

func dashboardKey(dir string, rotate bool) (string, error) {
	path := filepath.Join(dir, "dashboard.key")
	stat, err := os.Lstat(path)
	if !rotate && err == nil {
		if !stat.Mode().IsRegular() || stat.Mode().Perm()&0077 != 0 {
			return "", errors.New("protect dashboard.key with owner-only permissions")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		raw, err := base64.RawURLEncoding.DecodeString(string(data))
		if err != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != string(data) {
			return "", errors.New("invalid dashboard.key")
		}
		return string(data), nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	key := newToken()
	f, err := os.CreateTemp(dir, ".orbit-*.key")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(key)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	return key, err
}

type attempts struct {
	count int
	until time.Time
}
type auth struct {
	mu       sync.Mutex
	key      string
	sessions map[string]time.Time
	failures map[string]attempts
}

func (a *auth) signedIn(r *http.Request) bool {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.sessions[cookie.Value])
}
func (a *auth) signIn(host, key string) (string, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for addr, f := range a.failures {
		if now.After(f.until) {
			delete(a.failures, addr)
		}
	}
	attempt := a.failures[host]
	if attempt.count >= 10 || (attempt.count == 0 && len(a.failures) >= 1024) {
		return "", http.StatusTooManyRequests
	}
	if subtle.ConstantTimeCompare([]byte(a.key), []byte(key)) != 1 {
		if attempt.count == 0 {
			attempt.until = now.Add(time.Minute)
		}
		attempt.count++
		a.failures[host] = attempt
		return "", http.StatusUnauthorized
	}
	delete(a.failures, host)
	for token, until := range a.sessions {
		if now.After(until) {
			delete(a.sessions, token)
		}
	}
	if len(a.sessions) >= 256 {
		return "", http.StatusTooManyRequests
	}
	token := newToken()
	a.sessions[token] = now.Add(lifetime)
	return token, http.StatusOK
}
func setCookie(w http.ResponseWriter, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: seconds, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}
func loginPage(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write([]byte(strings.Replace(loginHTML, "<!--error-->", message, 1)))
}
func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if r.ParseForm() != nil {
		loginPage(w, 400, "Invalid form.")
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	token, status := a.signIn(host, strings.TrimSpace(r.PostForm.Get("key")))
	switch status {
	case http.StatusOK:
		setCookie(w, token, int(lifetime.Seconds()))
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case http.StatusTooManyRequests:
		loginPage(w, status, "Too many attempts or active sessions. Try again later.")
	default:
		loginPage(w, status, "Check your dashboard key and try again.")
	}
}
func (a *auth) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	setCookie(w, "", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
