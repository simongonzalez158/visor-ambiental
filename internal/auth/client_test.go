package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSignUpSendsProfileMetadataAndAPIKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/auth/v1/signup" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("apikey"); got != "test-publishable-key" {
			t.Errorf("apikey = %q", got)
		}
		var payload struct {
			Email    string            `json:"email"`
			Password string            `json:"password"`
			Data     map[string]string `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if payload.Data["nombre"] != "Ana" || payload.Data["apellido"] != "Pérez" ||
			payload.Data["nro_documento"] != "12345678" || payload.Data["institucion"] != "UNSa" {
			t.Errorf("unexpected metadata: %#v", payload.Data)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"user-id","email":"ana@example.org"}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-publishable-key")
	if err != nil {
		t.Fatal(err)
	}
	user, err := client.SignUp(context.Background(), Registration{
		Email: "ana@example.org", Password: "Password123",
		Nombre: "Ana", Apellido: "Pérez", NroDocumento: "12345678", Institucion: "UNSa",
	})
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "user-id" || user.Email != "ana@example.org" {
		t.Fatalf("unexpected user: %#v", user)
	}
}

func TestSignInUsesPasswordGrantAndParsesSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/auth/v1/token" || r.URL.Query().Get("grant_type") != "password" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		if got := r.Header.Get("apikey"); got != "test-publishable-key" {
			t.Errorf("apikey = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"access-token","expires_in":3600,"user":{"id":"user-id","email":"ana@example.org"}}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-publishable-key")
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.SignIn(context.Background(), "ana@example.org", "Password123")
	if err != nil {
		t.Fatal(err)
	}
	if session.AccessToken != "access-token" || session.User.ID != "user-id" || session.ExpiresIn != 3600 {
		t.Fatalf("unexpected session: %#v", session)
	}
}

func TestRecoverPasswordSendsEmailAndRedirectTo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/auth/v1/recover" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		if got := r.URL.Query().Get("redirect_to"); got != "https://visor.example.org/reset-password" {
			t.Errorf("query redirect_to = %q", got)
		}
		if got := r.Header.Get("apikey"); got != "test-publishable-key" {
			t.Errorf("apikey = %q", got)
		}
		var payload struct {
			Email      string `json:"email"`
			RedirectTo string `json:"redirect_to"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if payload.Email != "ana@example.org" || payload.RedirectTo != "https://visor.example.org/reset-password" {
			t.Errorf("unexpected recovery request: %#v", payload)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-publishable-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.RecoverPassword(context.Background(), "ana@example.org", "https://visor.example.org/reset-password"); err != nil {
		t.Fatal(err)
	}
}

func TestSignUpRecognizesExistingUserError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":"user_already_exists","message":"User already registered"}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-publishable-key")
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.SignUp(context.Background(), Registration{Email: "ana@example.org", Password: "Password123"})
	if err != ErrUserAlreadyExists {
		t.Fatalf("SignUp error = %v, want ErrUserAlreadyExists", err)
	}
}

func TestUserAndLogoutEndpointsUseAccessToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
			t.Errorf("authorization = %q", got)
		}
		if got := r.Header.Get("apikey"); got != "test-publishable-key" {
			t.Errorf("apikey = %q", got)
		}

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/auth/v1/user":
			_, _ = w.Write([]byte(`{"id":"user-id","email":"ana@example.org"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/auth/v1/user":
			var payload struct {
				Password string            `json:"password"`
				Data     map[string]string `json:"data"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode user update: %v", err)
			}
			if payload.Password != "NewPassword123" || payload.Data["nombre"] != "Ana" {
				t.Errorf("unexpected user update: %#v", payload)
			}
		case r.Method == http.MethodPost && r.URL.Path == "/auth/v1/logout":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-publishable-key")
	if err != nil {
		t.Fatal(err)
	}
	user, err := client.GetUser(context.Background(), "access-token")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "user-id" {
		t.Fatalf("user id = %q", user.ID)
	}
	if err := client.UpdateUser(context.Background(), "access-token", "NewPassword123", map[string]string{"nombre": "Ana"}); err != nil {
		t.Fatal(err)
	}
	if err := client.SignOut(context.Background(), "access-token"); err != nil {
		t.Fatal(err)
	}
}
