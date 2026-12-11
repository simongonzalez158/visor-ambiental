package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"visor-ambiental/internal/auth"
	"visor-ambiental/internal/middleware"
	"visor-ambiental/web/templates"
)

type Handler struct {
	pool       *pgxpool.Pool
	auth       *auth.Client
	sessions   *middleware.Sessions
	middleware *middleware.Middleware
}

func New(pool *pgxpool.Pool, authClient *auth.Client, sessions *middleware.Sessions) *Handler {
	return &Handler{
		pool:       pool,
		auth:       authClient,
		sessions:   sessions,
		middleware: middleware.New(pool, sessions),
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /", h.home)
	mux.HandleFunc("GET /api/capas/salta", h.saltaLayer)
	mux.HandleFunc("GET /api/capas/ecorregiones", h.ecoregionsLayer)
	mux.HandleFunc("GET /api/puntos", h.pointsLayer)
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("GET /register", h.registerPage)
	mux.HandleFunc("POST /register", h.register)
	mux.HandleFunc("GET /forgot-password", h.forgotPasswordPage)
	mux.HandleFunc("POST /forgot-password", h.forgotPassword)
	mux.HandleFunc("GET /reset-password", h.resetPasswordPage)
	mux.HandleFunc("POST /reset-password", h.resetPassword)
	mux.HandleFunc("POST /logout", h.logout)

	mux.Handle("GET /perfil", h.middleware.RequireAuth(http.HandlerFunc(h.profilePage)))
	mux.Handle("POST /perfil", h.middleware.RequireAuth(http.HandlerFunc(h.updateProfile)))
	mux.Handle("GET /puntos/nuevo", h.middleware.RequireAuth(http.HandlerFunc(h.newPointPage)))
	mux.Handle("POST /puntos/nuevo", h.middleware.RequireAuth(http.HandlerFunc(h.createPoint)))
	mux.Handle("GET /puntos/subcategorias", h.middleware.RequireAuth(http.HandlerFunc(h.pointSubcategories)))
	mux.Handle("GET /puntos", h.middleware.RequireAuth(http.HandlerFunc(h.pointsList)))
	mux.Handle("GET /puntos/{id}", http.HandlerFunc(h.pointDetail))
	mux.Handle("GET /puntos/{id}/editar", h.middleware.RequireAuth(http.HandlerFunc(h.editPointPage)))
	mux.Handle("POST /puntos/{id}/editar", h.middleware.RequireAuth(http.HandlerFunc(h.updatePoint)))
	mux.Handle("POST /puntos/{id}/eliminar", h.middleware.RequireAuth(http.HandlerFunc(h.deletePoint)))
	mux.Handle("GET /puntos/{id}/denunciar", h.middleware.RequireAuth(http.HandlerFunc(h.reportPointPage)))
	mux.Handle("POST /puntos/{id}/denunciar", h.middleware.RequireAuth(http.HandlerFunc(h.reportPoint)))
	mux.Handle("POST /admin/puntos/{id}/estado", h.middleware.RequireAuth(h.middleware.RequireAdmin(http.HandlerFunc(h.moderatePoint))))
	mux.Handle("GET /admin/usuarios", h.middleware.RequireAuth(h.middleware.RequireAdmin(http.HandlerFunc(h.adminUsers))))
	mux.Handle("POST /admin/usuarios/{id}/estado", h.middleware.RequireAuth(h.middleware.RequireAdmin(http.HandlerFunc(h.updateUser))))
}

func (h *Handler) LoadUser(next http.Handler) http.Handler {
	return h.middleware.LoadUser(next)
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	data := templates.MapPageData{
		Categories: make([]templates.MapCategory, 0),
		Ecoregions: make([]templates.MapEcoregion, 0),
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT c.nombre, s.id,
		       COALESCE(s.nombre, ''),
		       CASE WHEN s.color_hex ~ '^#[[:xdigit:]]{6}$' THEN s.color_hex ELSE '#10B981' END
		FROM public.categorias c
		LEFT JOIN public.subcategorias s
		  ON s.categoria_id = c.id AND s.nombre = ANY($1::text[])
		WHERE c.nombre IN ('Biota', 'Clima y meteorología', 'Geografía Física', 'Hidrografía')
		ORDER BY c.nombre ASC, s.nombre ASC`, officialMapSubcategories)
	if err != nil {
		log.Printf("load map categories: %v", err)
		http.Error(w, "No se pudieron cargar las categorías del mapa", http.StatusInternalServerError)
		return
	}
	categoriesByName := make(map[string]int)
	for rows.Next() {
		var name, subcategoryName, color string
		var subcategoryID *int
		if err := rows.Scan(&name, &subcategoryID, &subcategoryName, &color); err != nil {
			rows.Close()
			log.Printf("read map category: %v", err)
			http.Error(w, "No se pudieron leer las categorías del mapa", http.StatusInternalServerError)
			return
		}
		categoryIndex, exists := categoriesByName[name]
		if !exists {
			categoryIndex = len(data.Categories)
			categoriesByName[name] = categoryIndex
			data.Categories = append(data.Categories, templates.MapCategory{Name: name, Subcategories: make([]templates.MapSubcategory, 0)})
		}
		if subcategoryID != nil {
			data.Categories[categoryIndex].Subcategories = append(data.Categories[categoryIndex].Subcategories, templates.MapSubcategory{
				ID: *subcategoryID, Name: subcategoryName, Color: color,
			})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		log.Printf("iterate map categories: %v", err)
		http.Error(w, "No se pudieron leer las categorías del mapa", http.StatusInternalServerError)
		return
	}
	rows.Close()

	rows, err = h.pool.Query(r.Context(), `
		SELECT id, nombre, COALESCE(source_id, id::text)
		FROM public.ecorregiones
		ORDER BY nombre ASC`)
	if err != nil {
		log.Printf("load map ecoregions: %v", err)
		http.Error(w, "No se pudieron cargar las ecorregiones del mapa", http.StatusInternalServerError)
		return
	}
	for rows.Next() {
		var ecoregion templates.MapEcoregion
		if err := rows.Scan(&ecoregion.ID, &ecoregion.Name, &ecoregion.SourceID); err != nil {
			rows.Close()
			log.Printf("read map ecoregion: %v", err)
			http.Error(w, "No se pudieron leer las ecorregiones del mapa", http.StatusInternalServerError)
			return
		}
		data.Ecoregions = append(data.Ecoregions, ecoregion)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		log.Printf("iterate map ecoregions: %v", err)
		http.Error(w, "No se pudieron leer las ecorregiones del mapa", http.StatusInternalServerError)
		return
	}
	rows.Close()

	if user, ok := middleware.CurrentUser(r.Context()); ok && user.Profile.Estado == "HABILITADO" &&
		(user.Profile.Rol == "USI" || user.Profile.Rol == "ADM") {
		data.User = &templates.MapUser{ID: user.Profile.ID}
	}
	h.render(w, r, "Mapa ambiental de Salta", templates.MapPage(data))
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	connected := h.pool.Ping(r.Context()) == nil
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if !connected {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	if err := templates.DatabaseStatus(connected).Render(r.Context(), w); err != nil {
		log.Printf("render database status: %v", err)
	}
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	message := ""
	switch r.URL.Query().Get("reason") {
	case "pending":
		message = "Tu cuenta aún aguarda la aprobación de un administrador."
	case "disabled":
		message = "Tu cuenta no tiene acceso habilitado."
	case "password_reset":
		message = "Tu contraseña se actualizó correctamente. Inicia sesión con la nueva contraseña."
	}
	h.render(w, r, "Iniciar sesión", templates.LoginPage(templates.LoginFormData{Message: message}))
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")
	if !validEmail(email) || password == "" {
		h.renderLoginError(w, r, email, "Email o contraseña incorrectos.")
		return
	}

	session, err := h.auth.SignIn(r.Context(), email, password)
	if err != nil {
		log.Printf("Supabase sign in failed: %v", err)
		h.renderLoginError(w, r, email, "Email o contraseña incorrectos.")
		return
	}

	var state string
	err = h.pool.QueryRow(r.Context(), `
		SELECT estado::text
		FROM public.perfiles
		WHERE id = $1::uuid`, session.User.ID).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		h.revokeToken(session.AccessToken)
		h.renderLoginError(w, r, email, "No se encontró el perfil asociado a esta cuenta.")
		return
	}
	if err != nil {
		h.revokeToken(session.AccessToken)
		log.Printf("load login profile: %v", err)
		http.Error(w, "No se pudo verificar el perfil", http.StatusInternalServerError)
		return
	}
	switch state {
	case "PENDIENTE":
		h.revokeToken(session.AccessToken)
		h.renderLoginError(w, r, email, "Tu cuenta aún aguarda la aprobación de un administrador.")
		return
	case "BLOQUEADO", "RECHAZADO":
		h.revokeToken(session.AccessToken)
		h.renderLoginError(w, r, email, "Tu cuenta no tiene acceso habilitado.")
		return
	case "HABILITADO":
	default:
		h.revokeToken(session.AccessToken)
		h.renderLoginError(w, r, email, "Tu cuenta no tiene acceso habilitado.")
		return
	}

	if _, err := h.pool.Exec(r.Context(), `
		UPDATE public.perfiles
		SET ultimo_acceso = NOW()
		WHERE id = $1::uuid`, session.User.ID); err != nil {
		h.revokeToken(session.AccessToken)
		log.Printf("update last login: %v", err)
		http.Error(w, "No se pudo actualizar el último acceso", http.StatusInternalServerError)
		return
	}

	expiresAt := session.ExpiresAt
	if expiresAt == 0 {
		expiresIn := session.ExpiresIn
		if expiresIn <= 0 {
			expiresIn = 3600
		}
		expiresAt = time.Now().Add(time.Duration(expiresIn) * time.Second).Unix()
	}
	err = h.sessions.Set(w, r, middleware.Session{
		UserID:      session.User.ID,
		AccessToken: session.AccessToken,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		h.revokeToken(session.AccessToken)
		log.Printf("create session cookie: %v", err)
		http.Error(w, "No se pudo crear la sesión", http.StatusInternalServerError)
		return
	}
	redirect(w, r, "/")
}

func (h *Handler) registerPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "Registrarse", templates.RegisterPage(templates.RegisterFormData{}, r.URL.Query().Get("registered") == "1"))
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	data := registerFormData(r)
	registration := auth.Registration{
		Nombre:       data.Nombre,
		Apellido:     data.Apellido,
		Email:        data.Email,
		NroDocumento: data.NroDocumento,
		Institucion:  data.Institucion,
		Password:     r.FormValue("password"),
	}
	passwordRepeat := r.FormValue("password_repeat")
	data.Errors = validateRegistration(registration, passwordRepeat)
	if len(data.Errors) != 0 {
		h.renderRegisterError(w, r, data)
		return
	}

	var documentExists bool
	if err := h.pool.QueryRow(r.Context(), `
		SELECT EXISTS (
			SELECT 1
			FROM public.perfiles
			WHERE nro_documento = $1
		)`, registration.NroDocumento).Scan(&documentExists); err != nil {
		log.Printf("check registration document: %v", err)
		http.Error(w, "No se pudo verificar el número de documento", http.StatusInternalServerError)
		return
	}
	if documentExists {
		data.Errors["nro_documento"] = "Este número de documento ya está registrado."
		h.renderRegisterError(w, r, data)
		return
	}
	var emailExists bool
	if err := h.pool.QueryRow(r.Context(), `
		SELECT EXISTS (
			SELECT 1
			FROM public.perfiles
			WHERE lower(email) = lower($1)
		)`, registration.Email).Scan(&emailExists); err != nil {
		log.Printf("check registration email: %v", err)
		http.Error(w, "No se pudo verificar el email", http.StatusInternalServerError)
		return
	}
	if emailExists {
		data.Errors["email"] = "Ya existe una cuenta asociada a este email."
		h.renderRegisterError(w, r, data)
		return
	}

	user, err := h.auth.SignUp(r.Context(), registration)
	if err != nil {
		if errors.Is(err, auth.ErrUserAlreadyExists) {
			data.Errors["email"] = "Ya existe una cuenta asociada a este email."
			h.renderRegisterError(w, r, data)
			return
		}
		log.Printf("Supabase sign up failed: %v", err)
		data.Message = "No se pudo crear la cuenta. Verifica los datos e inténtalo nuevamente."
		data.Errors["email"] = "No se pudo registrar este email."
		h.renderRegisterError(w, r, data)
		return
	}
	if user.ID == "" {
		log.Printf("Supabase sign up returned no user id")
		http.Error(w, "Supabase no devolvió el usuario registrado", http.StatusBadGateway)
		return
	}
	redirect(w, r, "/register?registered=1")
}

func (h *Handler) forgotPasswordPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "Recuperar contraseña", templates.ForgotPasswordPage(templates.RecoveryFormData{}))
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	email := strings.TrimSpace(r.FormValue("email"))
	if !validEmail(email) {
		h.render(w, r, "Recuperar contraseña", templates.ForgotPasswordPage(templates.RecoveryFormData{
			Email: email, Message: "Ingresa un email válido.", IsError: true,
		}))
		return
	}
	baseURL := requestBaseURL(r)
	if baseURL == "" {
		http.Error(w, "No se pudo determinar la URL pública del servidor", http.StatusBadRequest)
		return
	}
	if err := h.auth.RecoverPassword(r.Context(), email, baseURL+"/reset-password"); err != nil {
		log.Printf("request Supabase password recovery: %v", err)
	}
	h.render(w, r, "Recuperar contraseña", templates.ForgotPasswordPage(templates.RecoveryFormData{
		Message: "Si existe una cuenta asociada a ese email, recibirás un enlace para restablecer la contraseña.",
	}))
}

func (h *Handler) resetPasswordPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "Restablecer contraseña", templates.ResetPasswordPage(templates.ResetPasswordFormData{}))
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	token := strings.TrimSpace(r.FormValue("access_token"))
	password := r.FormValue("password")
	passwordRepeat := r.FormValue("password_repeat")
	data := templates.ResetPasswordFormData{}
	switch {
	case token == "":
		data.Message, data.IsError = "El enlace de recuperación no es válido. Solicita uno nuevo.", true
	case !validPassword(password):
		data.Message, data.IsError = "La contraseña debe tener al menos 8 caracteres e incluir mayúsculas, minúsculas y números.", true
	case password != passwordRepeat:
		data.Message, data.IsError = "Las contraseñas no coinciden.", true
	}
	if data.Message != "" {
		h.render(w, r, "Restablecer contraseña", templates.ResetPasswordPage(data))
		return
	}
	if err := h.auth.UpdateUser(r.Context(), token, password, nil); err != nil {
		log.Printf("update password in Supabase Auth: %v", err)
		data.Message, data.IsError = "No se pudo actualizar la contraseña. Solicita un nuevo enlace e inténtalo otra vez.", true
		h.render(w, r, "Restablecer contraseña", templates.ResetPasswordPage(data))
		return
	}
	redirect(w, r, "/login?reason=password_reset")
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if session, ok := h.sessions.Read(r); ok {
		h.revokeToken(session.AccessToken)
	}
	h.sessions.Clear(w, r)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, title string, content templ.Component) {
	nav := templates.NavData{}
	if user, ok := middleware.CurrentUser(r.Context()); ok {
		nav.SignedIn = user.Profile.Estado == "HABILITADO"
		nav.Administrator = nav.SignedIn && user.Profile.Rol == "ADM"
		if nav.SignedIn {
			nav.Name = strings.TrimSpace(user.Profile.Nombre + " " + user.Profile.Apellido)
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := templates.Layout(nav, title, content).Render(r.Context(), w); err != nil {
		log.Printf("render %s page: %v", title, err)
	}
}

func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido o demasiado grande", http.StatusBadRequest)
		return false
	}
	return true
}

func validEmail(value string) bool {
	if len(value) == 0 || len(value) > 254 {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}

func validPassword(value string) bool {
	if utf8.RuneCountInString(value) < 8 {
		return false
	}
	var upper, lower, digit bool
	for _, character := range value {
		upper = upper || unicode.IsUpper(character)
		lower = lower || unicode.IsLower(character)
		digit = digit || unicode.IsDigit(character)
	}
	return upper && lower && digit
}

func validDocument(value string) bool {
	if len(value) < 7 || len(value) > 9 {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func registerFormData(r *http.Request) templates.RegisterFormData {
	return templates.RegisterFormData{
		Nombre:       strings.TrimSpace(r.FormValue("nombre")),
		Apellido:     strings.TrimSpace(r.FormValue("apellido")),
		Email:        strings.TrimSpace(r.FormValue("email")),
		NroDocumento: strings.TrimSpace(r.FormValue("nro_documento")),
		Institucion:  strings.TrimSpace(r.FormValue("institucion")),
		Errors:       make(map[string]string),
	}
}

func validateRegistration(registration auth.Registration, passwordRepeat string) map[string]string {
	errorsByField := make(map[string]string)
	if registration.Nombre == "" {
		errorsByField["nombre"] = "El nombre es obligatorio."
	}
	if registration.Apellido == "" {
		errorsByField["apellido"] = "El apellido es obligatorio."
	}
	if !validEmail(registration.Email) {
		errorsByField["email"] = "Ingresa un email válido."
	}
	if !validDocument(registration.NroDocumento) {
		errorsByField["nro_documento"] = "El documento debe tener entre 7 y 9 dígitos numéricos."
	}
	if registration.Institucion == "" {
		errorsByField["institucion"] = "La institución es obligatoria."
	}
	if !validPassword(registration.Password) {
		errorsByField["password"] = "Debe tener al menos 8 caracteres e incluir mayúsculas, minúsculas y números."
	}
	if registration.Password != passwordRepeat {
		errorsByField["password_repeat"] = "Las contraseñas no coinciden."
	}
	return errorsByField
}

func (h *Handler) renderLoginError(w http.ResponseWriter, r *http.Request, email, message string) {
	data := templates.LoginFormData{Email: email, Message: message}
	if isHTMX(r) {
		h.renderComponent(w, r, templates.LoginForm(data))
		return
	}
	h.render(w, r, "Iniciar sesión", templates.LoginPage(data))
}

func (h *Handler) renderRegisterError(w http.ResponseWriter, r *http.Request, data templates.RegisterFormData) {
	if isHTMX(r) {
		h.renderComponent(w, r, templates.RegisterForm(data))
		return
	}
	h.render(w, r, "Registrarse", templates.RegisterPage(data, false))
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func redirect(w http.ResponseWriter, r *http.Request, location string) {
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", location)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func requestBaseURL(r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if host == "" {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])); forwarded == "http" || forwarded == "https" {
		scheme = forwarded
	}
	return scheme + "://" + host
}

func (h *Handler) revokeToken(accessToken string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.auth.SignOut(ctx, accessToken); err != nil {
		log.Printf("revoke Supabase Auth token: %v", err)
	}
}
