package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"visor-ambiental/internal/auth"
	"visor-ambiental/internal/middleware"
	"visor-ambiental/web/templates"
)

func (h *Handler) profilePage(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.CurrentUser(r.Context())
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	authUser, err := h.auth.GetUser(r.Context(), user.Session.AccessToken)
	if err != nil {
		log.Printf("verify Supabase profile session: %v", err)
		var apiErr *auth.APIError
		if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden) {
			h.sessions.Clear(w, r)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		http.Error(w, "No se pudo verificar la sesión con Supabase Auth", http.StatusBadGateway)
		return
	}
	if authUser.ID != user.Profile.ID {
		h.sessions.Clear(w, r)
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	data := profileData(user.Profile)
	if authUser.Email != "" {
		data.Email = authUser.Email
	}
	if r.URL.Query().Get("updated") == "1" {
		data.Message = "Los cambios se guardaron correctamente."
	}
	h.render(w, r, "Mi perfil", templates.ProfilePage(data))
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	user, ok := middleware.CurrentUser(r.Context())
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	nombre := strings.TrimSpace(r.FormValue("nombre"))
	apellido := strings.TrimSpace(r.FormValue("apellido"))
	institucion := strings.TrimSpace(r.FormValue("institucion"))
	password := r.FormValue("password")
	passwordRepeat := r.FormValue("password_repeat")
	data := profileData(user.Profile)
	data.Nombre, data.Apellido, data.Institucion = nombre, apellido, institucion

	switch {
	case nombre == "" || apellido == "" || institucion == "":
		data.Message, data.IsError = "Nombre, apellido e institución son obligatorios.", true
		h.render(w, r, "Mi perfil", templates.ProfilePage(data))
		return
	case password != passwordRepeat:
		data.Message, data.IsError = "Las contraseñas no coinciden.", true
		h.render(w, r, "Mi perfil", templates.ProfilePage(data))
		return
	case password != "" && !validPassword(password):
		data.Message, data.IsError = "La contraseña debe tener al menos 8 caracteres e incluir mayúsculas, minúsculas y números.", true
		h.render(w, r, "Mi perfil", templates.ProfilePage(data))
		return
	}

	metadata := map[string]string{
		"nombre":      nombre,
		"apellido":    apellido,
		"institucion": institucion,
	}
	if err := h.auth.UpdateUser(r.Context(), user.Session.AccessToken, password, metadata); err != nil {
		log.Printf("update Supabase Auth user: %v", err)
		data.Message, data.IsError = "No se pudieron guardar los cambios en Supabase Auth.", true
		h.render(w, r, "Mi perfil", templates.ProfilePage(data))
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE public.perfiles
		SET nombre = $1, apellido = $2, institucion = $3
		WHERE id = $4::uuid`,
		nombre, apellido, institucion, user.Profile.ID)
	if err != nil {
		log.Printf("update public profile after Supabase Auth update: %v", err)
		http.Error(w, "Supabase Auth se actualizó, pero no se pudo guardar el perfil en la base de datos.", http.StatusInternalServerError)
		return
	}
	if tag.RowsAffected() != 1 {
		http.Error(w, "El perfil ya no existe", http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/perfil?updated=1", http.StatusSeeOther)
}

func profileData(profile middleware.Profile) templates.ProfileData {
	lastAccess := "Sin accesos registrados"
	if profile.UltimoAcceso != nil {
		lastAccess = profile.UltimoAcceso.In(time.Local).Format("2006-01-02 15:04 MST")
	}
	return templates.ProfileData{
		Email:       profile.Email,
		Nombre:      profile.Nombre,
		Apellido:    profile.Apellido,
		Institucion: profile.Institucion,
		Rol:         profile.Rol,
		Estado:      profile.Estado,
		LastAccess:  lastAccess,
	}
}
