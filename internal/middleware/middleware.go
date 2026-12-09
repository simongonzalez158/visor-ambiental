package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Profile struct {
	ID           string
	Email        string
	Nombre       string
	Apellido     string
	Institucion  string
	Rol          string
	Estado       string
	UltimoAcceso *time.Time
}

type User struct {
	Profile Profile
	Session Session
}

type Middleware struct {
	pool     *pgxpool.Pool
	sessions *Sessions
}

type contextKey struct{}

func New(pool *pgxpool.Pool, sessions *Sessions) *Middleware {
	return &Middleware{pool: pool, sessions: sessions}
}

func (m *Middleware) LoadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := m.sessions.Read(r)
		if !ok {
			if _, err := r.Cookie(sessionCookieName); err == nil {
				m.sessions.Clear(w, r)
			}
			next.ServeHTTP(w, r)
			return
		}

		var profile Profile
		var lastAccess pgtype.Timestamptz
		err := m.pool.QueryRow(r.Context(), `
			SELECT id::text, email, nombre, apellido, institucion,
			       rol::text, estado::text, ultimo_acceso
			FROM public.perfiles
			WHERE id = $1`,
			session.UserID,
		).Scan(
			&profile.ID, &profile.Email, &profile.Nombre, &profile.Apellido,
			&profile.Institucion, &profile.Rol, &profile.Estado, &lastAccess,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			m.sessions.Clear(w, r)
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			log.Printf("load authenticated profile: %v", err)
			http.Error(w, "No se pudo verificar el perfil", http.StatusServiceUnavailable)
			return
		}
		if lastAccess.Valid {
			timestamp := lastAccess.Time
			profile.UltimoAcceso = &timestamp
		}

		user := User{Profile: profile, Session: session}
		ctx := context.WithValue(r.Context(), contextKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *Middleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := CurrentUser(r.Context())
		if !ok || user.Profile.Estado != "HABILITADO" {
			if ok {
				m.sessions.Clear(w, r)
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Middleware) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := CurrentUser(r.Context())
		if !ok || user.Profile.Rol != "ADM" {
			http.Error(w, "Acceso denegado", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func CurrentUser(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(contextKey{}).(User)
	return user, ok
}
