package handlers

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"visor-ambiental/internal/auth"
	"visor-ambiental/web/templates"
)

func TestValidEmail(t *testing.T) {
	for _, test := range []struct {
		email string
		valid bool
	}{
		{email: "ana@example.org", valid: true},
		{email: "not-an-email", valid: false},
		{email: "Ana <ana@example.org>", valid: false},
		{email: " ana@example.org ", valid: false},
		{email: "", valid: false},
		{email: "ana@example.org\n", valid: false},
	} {
		if got := validEmail(test.email); got != test.valid {
			t.Errorf("validEmail(%q) = %v, want %v", test.email, got, test.valid)
		}
	}
}

func TestValidPassword(t *testing.T) {
	for _, test := range []struct {
		password string
		valid    bool
	}{
		{password: "Password1", valid: true},
		{password: "password1", valid: false},
		{password: "PASSWORD1", valid: false},
		{password: "Password", valid: false},
		{password: "Password!", valid: false},
		{password: "Pässword1", valid: true},
		{password: "Aa1", valid: false},
	} {
		if got := validPassword(test.password); got != test.valid {
			t.Errorf("validPassword(%q) = %v, want %v", test.password, got, test.valid)
		}
	}
}

func TestValidDocument(t *testing.T) {
	for _, test := range []struct {
		document string
		valid    bool
	}{
		{document: "1234567", valid: true},
		{document: "12345678", valid: true},
		{document: "123456789", valid: true},
		{document: "123456", valid: false},
		{document: "1234567890", valid: false},
		{document: "1234.678", valid: false},
		{document: "1234 678", valid: false},
		{document: "１２３４５６７", valid: false},
	} {
		if got := validDocument(test.document); got != test.valid {
			t.Errorf("validDocument(%q) = %v, want %v", test.document, got, test.valid)
		}
	}
}

func TestRegisterFormDataPreservesTrimmedValuesWithoutPasswords(t *testing.T) {
	request := httptest.NewRequest("POST", "/register", strings.NewReader(
		"nombre=%20Ana%20&apellido=%20P%C3%A9rez%20&email=%20ana%40example.org%20&nro_documento=%2012345678%20&institucion=%20UNSa%20&password=Password1&password_repeat=Password1",
	))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := request.ParseForm(); err != nil {
		t.Fatal(err)
	}

	data := registerFormData(request)
	if data.Nombre != "Ana" || data.Apellido != "Pérez" || data.Email != "ana@example.org" ||
		data.NroDocumento != "12345678" || data.Institucion != "UNSa" {
		t.Fatalf("registration values were not preserved: %#v", data)
	}
	if data.Errors == nil || data.Message != "" {
		t.Fatalf("unexpected form error state: %#v", data)
	}

	data.Errors["email"] = "Ingresa un email válido."
	var rendered bytes.Buffer
	if err := templates.RegisterForm(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, value := range []string{`value="Ana"`, `value="Pérez"`, `value="ana@example.org"`, `value="12345678"`, `value="UNSa"`} {
		if !strings.Contains(html, value) {
			t.Errorf("rendered form does not preserve %s", value)
		}
	}
	if strings.Contains(html, "Password1") || !strings.Contains(html, "Ingresa un email válido.") ||
		!strings.Contains(html, "border-red-500") || !strings.Contains(html, `name="password"`) {
		t.Errorf("rendered form did not clear secrets or display field errors: %s", html)
	}
}

func TestValidateRegistrationReportsFieldErrors(t *testing.T) {
	registration := auth.Registration{
		Nombre: "Ana", Apellido: "Pérez", Email: "bad-email",
		NroDocumento: "12.345.678", Institucion: "UNSa", Password: "password",
	}
	errorsByField := validateRegistration(registration, "different")
	for _, field := range []string{"email", "nro_documento", "password", "password_repeat"} {
		if errorsByField[field] == "" {
			t.Errorf("missing validation error for %q: %#v", field, errorsByField)
		}
	}
	if errorsByField["nombre"] != "" || errorsByField["apellido"] != "" || errorsByField["institucion"] != "" {
		t.Errorf("unexpected errors for valid fields: %#v", errorsByField)
	}
}
