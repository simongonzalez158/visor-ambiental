package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const responseLimit = 1 << 20

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

type APIError struct {
	StatusCode int
	Endpoint   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Supabase Auth %s returned HTTP %d", e.Endpoint, e.StatusCode)
}

type Registration struct {
	Email        string
	Password     string
	Nombre       string
	Apellido     string
	NroDocumento string
	Institucion  string
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	ExpiresAt    int64  `json:"expires_at"`
	User         User   `json:"user"`
}

func NewClient(supabaseURL, apiKey string) (*Client, error) {
	parsed, err := url.Parse(supabaseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, fmt.Errorf("SUPABASE_URL must be an absolute HTTP(S) URL")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("SUPABASE_PUBLISHABLE_KEY is required")
	}
	return &Client{
		baseURL: strings.TrimRight(supabaseURL, "/") + "/auth/v1",
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Client) SignUp(ctx context.Context, registration Registration) (User, error) {
	payload := struct {
		Email    string            `json:"email"`
		Password string            `json:"password"`
		Data     map[string]string `json:"data"`
	}{
		Email:    registration.Email,
		Password: registration.Password,
		Data: map[string]string{
			"nombre":        registration.Nombre,
			"apellido":      registration.Apellido,
			"nro_documento": registration.NroDocumento,
			"institucion":   registration.Institucion,
		},
	}
	var response struct {
		User
		NestedUser *User `json:"user"`
	}
	if err := c.do(ctx, http.MethodPost, "/signup", "", payload, &response); err != nil {
		return User{}, err
	}
	if response.NestedUser != nil {
		return *response.NestedUser, nil
	}
	return response.User, nil
}

func (c *Client) SignIn(ctx context.Context, email, password string) (TokenResponse, error) {
	payload := struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}{Email: email, Password: password}
	var response TokenResponse
	err := c.do(ctx, http.MethodPost, "/token?grant_type=password", "", payload, &response)
	if err != nil {
		return TokenResponse{}, err
	}
	if response.AccessToken == "" || response.User.ID == "" {
		return TokenResponse{}, fmt.Errorf("Supabase Auth returned an incomplete session")
	}
	return response, nil
}

func (c *Client) SignOut(ctx context.Context, accessToken string) error {
	return c.do(ctx, http.MethodPost, "/logout", accessToken, nil, nil)
}

func (c *Client) RecoverPassword(ctx context.Context, email, redirectTo string) error {
	payload := struct {
		Email      string `json:"email"`
		RedirectTo string `json:"redirect_to"`
	}{Email: email, RedirectTo: redirectTo}
	return c.do(ctx, http.MethodPost, "/recover", "", payload, nil)
}

func (c *Client) GetUser(ctx context.Context, accessToken string) (User, error) {
	var user User
	if err := c.do(ctx, http.MethodGet, "/user", accessToken, nil, &user); err != nil {
		return User{}, err
	}
	return user, nil
}

func (c *Client) UpdateUser(ctx context.Context, accessToken, password string, metadata map[string]string) error {
	payload := struct {
		Password string            `json:"password,omitempty"`
		Data     map[string]string `json:"data,omitempty"`
	}{Password: password, Data: metadata}
	return c.do(ctx, http.MethodPut, "/user", accessToken, payload, nil)
}

func (c *Client) do(ctx context.Context, method, path, accessToken string, payload, result any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("encode Supabase Auth request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("create Supabase Auth request: %w", err)
	}
	request.Header.Set("apikey", c.apiKey)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("call Supabase Auth %s: %w", path, err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return &APIError{StatusCode: response.StatusCode, Endpoint: path}
	}
	if result == nil || response.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, responseLimit)).Decode(result); err != nil {
		return fmt.Errorf("decode Supabase Auth %s response: %w", path, err)
	}
	return nil
}
