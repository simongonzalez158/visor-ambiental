package handlers

import (
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/a-h/templ"
	"visor-ambiental/internal/middleware"
	"visor-ambiental/web/templates"
)

var userIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var userStates = map[string]bool{
	"PENDIENTE":  true,
	"HABILITADO": true,
	"BLOQUEADO":  true,
	"RECHAZADO":  true,
}

var userRoles = map[string]bool{
	"USI": true,
	"ADM": true,
}

func (h *Handler) adminUsers(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("estado")
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if state != "" && !userStates[state] {
		http.Error(w, "Estado inválido", http.StatusBadRequest)
		return
	}
	if len(query) > 100 {
		http.Error(w, "El término de búsqueda es demasiado largo", http.StatusBadRequest)
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, nombre, apellido, email, institucion, rol::text, estado::text
		FROM public.perfiles
		WHERE ($1 = '' OR estado::text = $1)
		  AND ($2 = '' OR concat_ws(' ', nombre, apellido, email, nro_documento, institucion) ILIKE '%' || $2 || '%')
		ORDER BY creado_en DESC`,
		state, query)
	if err != nil {
		log.Printf("load admin users: %v", err)
		http.Error(w, "No se pudo cargar el listado de usuarios", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	data := templates.AdminUsersData{
		Users: make([]templates.AdminUser, 0),
		State: state,
		Query: query,
	}
	for rows.Next() {
		var user templates.AdminUser
		if err := rows.Scan(&user.ID, &user.Nombre, &user.Apellido, &user.Email, &user.Institucion, &user.Rol, &user.Estado); err != nil {
			log.Printf("read admin user: %v", err)
			http.Error(w, "No se pudo leer el listado de usuarios", http.StatusInternalServerError)
			return
		}
		data.Users = append(data.Users, user)
	}
	if err := rows.Err(); err != nil {
		log.Printf("iterate admin users: %v", err)
		http.Error(w, "No se pudo leer el listado de usuarios", http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" {
		h.renderComponent(w, r, templates.AdminUsersTable(data))
		return
	}
	h.render(w, r, "Usuarios", templates.AdminUsersPage(data))
}

func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	currentUser, ok := middleware.CurrentUser(r.Context())
	if !ok {
		http.Error(w, "Acceso denegado", http.StatusForbidden)
		return
	}
	targetID := r.PathValue("id")
	if !userIDPattern.MatchString(targetID) {
		http.Error(w, "Identificador de usuario inválido", http.StatusBadRequest)
		return
	}

	state := r.FormValue("estado")
	role := r.FormValue("rol")
	if state != "" && !userStates[state] {
		http.Error(w, "Estado inválido", http.StatusBadRequest)
		return
	}
	if role != "" && !userRoles[role] {
		http.Error(w, "Rol inválido", http.StatusBadRequest)
		return
	}
	if state == "" && role == "" {
		http.Error(w, "Debes indicar un estado o un rol", http.StatusBadRequest)
		return
	}
	if strings.EqualFold(targetID, currentUser.Profile.ID) &&
		((state != "" && state != "HABILITADO") || (role != "" && role != "ADM")) {
		http.Error(w, "No puedes deshabilitar tu propia cuenta de administrador", http.StatusForbidden)
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE public.perfiles
		SET estado = COALESCE(NULLIF($1, '')::public.estado_usuario, estado),
		    rol = COALESCE(NULLIF($2, '')::public.rol_usuario, rol)
		WHERE id = $3::uuid`,
		state, role, targetID)
	if err != nil {
		log.Printf("update profile role/status: %v", err)
		http.Error(w, "No se pudo actualizar el usuario", http.StatusInternalServerError)
		return
	}
	if tag.RowsAffected() != 1 {
		http.Error(w, "Usuario no encontrado", http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/admin/usuarios", http.StatusSeeOther)
}

func (h *Handler) renderComponent(w http.ResponseWriter, r *http.Request, component templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := component.Render(r.Context(), w); err != nil {
		log.Printf("render HTMX component: %v", err)
	}
}
