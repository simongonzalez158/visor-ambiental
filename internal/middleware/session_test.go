package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionCookieIsSignedAndHttpOnly(t *testing.T) {
	sessions := NewSessions("a-test-secret-longer-than-thirty-two-bytes")
	request := httptest.NewRequest("GET", "https://visor.example/", nil)
	response := httptest.NewRecorder()
	session := Session{
		UserID:      "user-id",
		AccessToken: "access-token",
		ExpiresAt:   time.Now().Add(time.Hour).Unix(),
	}
	if err := sessions.Set(response, request, session); err != nil {
		t.Fatal(err)
	}

	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie flags: %#v", cookie)
	}

	request.AddCookie(cookie)
	got, ok := sessions.Read(request)
	if !ok || got.UserID != session.UserID || got.AccessToken != session.AccessToken {
		t.Fatalf("session did not round-trip: %#v, %v", got, ok)
	}

	cookie.Value += "tampered"
	tamperedRequest := httptest.NewRequest("GET", "https://visor.example/", nil)
	tamperedRequest.AddCookie(cookie)
	if _, ok := sessions.Read(tamperedRequest); ok {
		t.Fatal("tampered session cookie was accepted")
	}
}
