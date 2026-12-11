package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"visor-ambiental/internal/middleware"
	"visor-ambiental/web/templates"
)

const pointsPageSize = 15

func canEditPoint(role string, owner bool, state string) bool {
	if state == "RECHAZADO" {
		return false
	}
	switch state {
	case "PENDIENTE", "DENUNCIADO":
		return owner || role == "ADM"
	case "APROBADO":
		return owner || role == "ADM"
	default:
		return false
	}
}

func canEditPointMetadata(role string, owner bool, state string) bool {
	if state == "RECHAZADO" {
		return false
	}
	if role == "ADM" {
		return true
	}
	return owner && (state == "PENDIENTE" || state == "DENUNCIADO")
}

func canDeletePoint(role string, owner bool, state string) bool {
	switch {
	case role == "USI" && owner && state == "PENDIENTE":
		return true
	case role == "ADM" && (state == "DENUNCIADO" || state == "RECHAZADO"):
		return true
	default:
		return false
	}
}

func validCoordinateRange(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsInf(lat, 0) &&
		!math.IsNaN(lng) && !math.IsInf(lng, 0) &&
		lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

type saltaBoundaryQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func pointInsideSalta(ctx context.Context, queryer saltaBoundaryQuery, lng, lat float64) (bool, error) {
	var inside bool
	err := queryer.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM public.limites_salta
			WHERE ST_Contains(geom, ST_SetSRID(ST_MakePoint($1, $2), 4326))
		)`, lng, lat).Scan(&inside)
	return inside, err
}

func validSightings(sightings []templates.PointSighting) map[string]string {
	errorsByField := make(map[string]string)
	for index, sighting := range sightings {
		if sighting.Fecha == "" {
			errorsByField["av_fecha"] = fmt.Sprintf("El avistamiento %d requiere una fecha.", index+1)
		} else if _, err := time.Parse("2006-01-02", sighting.Fecha); err != nil {
			errorsByField["av_fecha"] = fmt.Sprintf("La fecha del avistamiento %d no es válida.", index+1)
		}
		if strings.TrimSpace(sighting.Descripcion) == "" {
			errorsByField["av_descripcion"] = fmt.Sprintf("El avistamiento %d requiere una descripción.", index+1)
		}
		if sighting.NroTaxones != "" {
			number, err := strconv.Atoi(sighting.NroTaxones)
			if err != nil || number < 0 {
				errorsByField["av_nro_taxones"] = fmt.Sprintf("El número de taxones del avistamiento %d debe ser un entero no negativo.", index+1)
			}
		}
	}
	return errorsByField
}

func validatePointForm(data templates.PointFormData, sightings []templates.PointSighting) map[string]string {
	errorsByField := validSightings(sightings)
	if errorsByField == nil {
		errorsByField = make(map[string]string)
	}
	if strings.TrimSpace(data.Titulo) == "" {
		errorsByField["titulo"] = "El título es obligatorio."
	}
	if strings.TrimSpace(data.Descripcion) == "" {
		errorsByField["descripcion"] = "La descripción es obligatoria."
	}
	if data.TipoGeo != "Punto" && data.TipoGeo != "Transecta" && data.TipoGeo != "Área" {
		errorsByField["tipo_geo"] = "Seleccioná una geometría válida."
	}
	if data.CategoriaID < 1 || data.SubcategoriaID < 1 {
		errorsByField["categoria_id"] = "La categoría y subcategoría son obligatorias."
	}
	lat, latErr := strconv.ParseFloat(data.Lat, 64)
	lng, lngErr := strconv.ParseFloat(data.Lng, 64)
	if latErr != nil || lngErr != nil || !validCoordinateRange(lat, lng) {
		errorsByField["coordinates"] = "Ingresá una latitud entre -90 y 90 y una longitud entre -180 y 180."
	}
	if data.Altura != "" {
		altitude, err := strconv.ParseFloat(data.Altura, 64)
		if err != nil || math.IsNaN(altitude) || math.IsInf(altitude, 0) || altitude < -500 || altitude > 9000 {
			errorsByField["altura"] = "La altura debe ser un número entre -500 y 9000 metros."
		}
	}
	if strings.TrimSpace(data.Mes) == "" {
		errorsByField["mes"] = "El mes de relevamiento es obligatorio."
	} else {
		month, err := strconv.Atoi(data.Mes)
		if err != nil || month < 1 || month > 12 {
			errorsByField["mes"] = "El mes de relevamiento debe estar entre 1 y 12."
		}
	}
	if strings.TrimSpace(data.Ano) == "" {
		errorsByField["ano"] = "El año de relevamiento es obligatorio."
	} else {
		year, err := strconv.Atoi(data.Ano)
		if err != nil || year < 1900 || year > 2200 {
			errorsByField["ano"] = "El año de relevamiento debe estar entre 1900 y 2200."
		}
	}
	if len(data.Web) > 0 {
		parsed, err := url.ParseRequestURI(data.Web)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			errorsByField["web"] = "La dirección web debe comenzar con http:// o https://."
		}
	}
	return errorsByField
}

func parsePointID(value string) (int, error) {
	id, err := strconv.Atoi(value)
	if err != nil || id < 1 {
		return 0, errors.New("invalid point ID")
	}
	return id, nil
}

func pointFormValuesFromRequest(r *http.Request) (templates.PointFormData, []templates.PointSighting) {
	data := templates.PointFormData{
		Titulo:      strings.TrimSpace(r.FormValue("titulo")),
		Descripcion: strings.TrimSpace(r.FormValue("descripcion")),
		TipoGeo:     strings.TrimSpace(r.FormValue("tipo_geo")),
		Altura:      strings.TrimSpace(r.FormValue("altura")),
		Fuente:      strings.TrimSpace(r.FormValue("fuente")),
		Web:         strings.TrimSpace(r.FormValue("web")),
		Mes:         strings.TrimSpace(r.FormValue("mes")),
		Ano:         strings.TrimSpace(r.FormValue("ano")),
		Lat:         strings.TrimSpace(r.FormValue("lat")),
		Lng:         strings.TrimSpace(r.FormValue("lng")),
	}
	data.CategoriaID, _ = strconv.Atoi(r.FormValue("categoria_id"))
	data.SubcategoriaID, _ = strconv.Atoi(r.FormValue("subcategoria_id"))
	dates := r.Form["av_fecha"]
	descriptions := r.Form["av_descripcion"]
	taxons := r.Form["av_nro_taxones"]
	length := max(len(dates), len(descriptions), len(taxons))
	sightings := make([]templates.PointSighting, 0, length)
	for index := 0; index < length; index++ {
		var sighting templates.PointSighting
		if index < len(dates) {
			sighting.Fecha = strings.TrimSpace(dates[index])
		}
		if index < len(descriptions) {
			sighting.Descripcion = strings.TrimSpace(descriptions[index])
		}
		if index < len(taxons) {
			sighting.NroTaxones = strings.TrimSpace(taxons[index])
		}
		sightings = append(sightings, sighting)
	}
	data.Avistamientos = sightings
	return data, sightings
}

func (h *Handler) pointCategories(r *http.Request) ([]templates.PointOption, error) {
	rows, err := h.pool.Query(r.Context(), `SELECT id, nombre FROM public.categorias ORDER BY nombre`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := make([]templates.PointOption, 0)
	for rows.Next() {
		var option templates.PointOption
		if err := rows.Scan(&option.ID, &option.Name); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}

func (h *Handler) pointSubcategoryOptions(r *http.Request, categoryID int) ([]templates.PointSubcategory, error) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, categoria_id, nombre
		FROM public.subcategorias
		WHERE categoria_id = $1
		ORDER BY nombre`, categoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := make([]templates.PointSubcategory, 0)
	for rows.Next() {
		var option templates.PointSubcategory
		if err := rows.Scan(&option.ID, &option.CategoryID, &option.Name); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}

func (h *Handler) pointSubcategories(w http.ResponseWriter, r *http.Request) {
	categoryValue := r.URL.Query().Get("categoria_id")
	categoryID := 0
	var err error
	if categoryValue != "" {
		categoryID, err = strconv.Atoi(categoryValue)
	}
	if err != nil || categoryID < 0 {
		http.Error(w, "Categoría inválida", http.StatusBadRequest)
		return
	}
	options, err := h.pointSubcategoryOptions(r, categoryID)
	if err != nil {
		log.Printf("load point subcategories: %v", err)
		http.Error(w, "No se pudieron cargar las subcategorías", http.StatusInternalServerError)
		return
	}
	h.renderComponent(w, r, templates.SubcategoryOptions(options, 0))
}

func (h *Handler) newPointPage(w http.ResponseWriter, r *http.Request) {
	data := templates.PointFormData{TipoGeo: "Punto", Action: "/puntos/nuevo", Errors: map[string]string{}}
	if err := h.loadPointFormOptions(r, &data); err != nil {
		log.Printf("load new point form options: %v", err)
		http.Error(w, "No se pudieron cargar los datos del formulario", http.StatusInternalServerError)
		return
	}
	h.render(w, r, "Nuevo punto ambiental", templates.PointFormPage(data))
}

func (h *Handler) loadPointFormOptions(r *http.Request, data *templates.PointFormData) error {
	categories, err := h.pointCategories(r)
	if err != nil {
		return err
	}
	data.Categories = categories
	subcategories, err := h.pointSubcategoryOptions(r, data.CategoriaID)
	if err != nil {
		return err
	}
	data.Subcategories = subcategories
	return nil
}

func (h *Handler) renderPointFormError(w http.ResponseWriter, r *http.Request, data templates.PointFormData, status int) {
	if err := h.loadPointFormOptions(r, &data); err != nil {
		log.Printf("reload point form options: %v", err)
		http.Error(w, "No se pudieron cargar los datos del formulario", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if isHTMX(r) {
		h.renderComponent(w, r, templates.PointFormPage(data))
		return
	}
	title := "Nuevo punto ambiental"
	if data.ID != 0 {
		title = "Editar punto ambiental"
	}
	h.render(w, r, title, templates.PointFormPage(data))
}

func (h *Handler) createPoint(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	user, ok := middleware.CurrentUser(r.Context())
	if !ok || (user.Profile.Rol != "USI" && user.Profile.Rol != "ADM") {
		http.Error(w, "Acceso denegado", http.StatusForbidden)
		return
	}
	data, sightings := pointFormValuesFromRequest(r)
	data.Action = "/puntos/nuevo"
	data.Errors = validatePointForm(data, sightings)
	if len(data.Errors) != 0 {
		h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
		return
	}
	lat, _ := strconv.ParseFloat(data.Lat, 64)
	lng, _ := strconv.ParseFloat(data.Lng, 64)

	inSalta, err := pointInsideSalta(r.Context(), h.pool, lng, lat)
	if err != nil {
		log.Printf("validate point inside Salta: %v", err)
		http.Error(w, "No se pudo validar la ubicación", http.StatusInternalServerError)
		return
	}
	if !inSalta {
		data.Errors["coordinates"] = "Las coordenadas deben estar dentro de los límites de Salta."
		h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
		return
	}
	var categoryValid bool
	if err := h.pool.QueryRow(r.Context(), `
		SELECT EXISTS (SELECT 1 FROM public.subcategorias WHERE id = $1 AND categoria_id = $2)`,
		data.SubcategoriaID, data.CategoriaID).Scan(&categoryValid); err != nil {
		log.Printf("validate point category relationship: %v", err)
		http.Error(w, "No se pudo validar la categoría", http.StatusInternalServerError)
		return
	}
	if !categoryValid {
		data.Errors["categoria_id"] = "La subcategoría no pertenece a la categoría seleccionada."
		h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin point creation: %v", err)
		http.Error(w, "No se pudo iniciar el alta del punto", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	status := "PENDIENTE"
	if user.Profile.Rol == "ADM" {
		status = "APROBADO"
	}
	var pointID int
	err = tx.QueryRow(r.Context(), `
		INSERT INTO public.puntos
			(titulo, descripcion, institucion, fuente, web, ano, mes, tipo_geo, geom, altura,
			 categoria_id, subcategoria_id, ecorregion_id, usuario_id, estado)
		SELECT $1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''),
		       $8::public.tipo_geometria, ST_SetSRID(ST_MakePoint($9, $10), 4326), NULLIF($11, '')::numeric,
		       $12, $13, e.id, $14::uuid, $15::public.estado_punto
		FROM public.ecorregiones e
		WHERE ST_Intersects(e.geom, ST_SetSRID(ST_MakePoint($9, $10), 4326))
		ORDER BY e.id
		LIMIT 1
		RETURNING id`,
		data.Titulo, data.Descripcion, user.Profile.Institucion, data.Fuente, data.Web,
		data.Ano, data.Mes, data.TipoGeo, lng, lat, data.Altura,
		data.CategoriaID, data.SubcategoriaID, user.Profile.ID, status,
	).Scan(&pointID)
	if errors.Is(err, pgx.ErrNoRows) {
		data.Errors["coordinates"] = "No se encontró una ecorregión para estas coordenadas."
		h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		log.Printf("insert environmental point: %v", err)
		http.Error(w, "No se pudo guardar el punto", http.StatusInternalServerError)
		return
	}
	if err := insertSightings(r, tx, pointID, sightings); err != nil {
		log.Printf("insert point sightings: %v", err)
		http.Error(w, "No se pudieron guardar los avistamientos", http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO public.historial_estados_punto (punto_id, estado_anterior, estado_nuevo, usuario_id)
		VALUES ($1, NULL, $2::public.estado_punto, $3::uuid)`, pointID, status, user.Profile.ID); err != nil {
		log.Printf("insert initial point history: %v", err)
		http.Error(w, "No se pudo registrar el historial del punto", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit point creation: %v", err)
		http.Error(w, "No se pudo confirmar el alta del punto", http.StatusInternalServerError)
		return
	}
	redirect(w, r, fmt.Sprintf("/puntos/%d", pointID))
}

func insertSightings(r *http.Request, tx pgx.Tx, pointID int, sightings []templates.PointSighting) error {
	for _, sighting := range sightings {
		var taxons any
		if sighting.NroTaxones != "" {
			number, err := strconv.Atoi(sighting.NroTaxones)
			if err != nil {
				return err
			}
			taxons = number
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO public.avistamientos (punto_id, fecha, descripcion, nro_taxones)
			VALUES ($1, $2::date, $3, $4)`, pointID, sighting.Fecha, sighting.Descripcion, taxons); err != nil {
			return err
		}
	}
	return nil
}

func parsePositiveFilter(value, label string) (int, error) {
	if value == "" {
		return 0, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil || number < 1 {
		return 0, fmt.Errorf("%s inválido", label)
	}
	return number, nil
}

func (h *Handler) pointsList(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.CurrentUser(r.Context())
	if !ok || (user.Profile.Rol != "USI" && user.Profile.Rol != "ADM") {
		http.Error(w, "Acceso denegado", http.StatusForbidden)
		return
	}
	query := r.URL.Query()
	state := query.Get("estado")
	if state == "" {
		state = "TODOS"
	}
	if state != "TODOS" && !pointStates[state] {
		http.Error(w, "Estado de punto inválido", http.StatusBadRequest)
		return
	}
	categoryID, err := parsePositiveFilter(query.Get("categoria_id"), "categoría")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	subcategoryID, err := parsePositiveFilter(query.Get("subcategoria_id"), "subcategoría")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ecoregionID, err := parsePositiveFilter(query.Get("ecorregion_id"), "ecorregión")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if categoryID == 0 && subcategoryID != 0 {
		http.Error(w, "La subcategoría requiere una categoría", http.StatusBadRequest)
		return
	}
	from, until := query.Get("desde"), query.Get("hasta")
	for _, date := range []string{from, until} {
		if date != "" {
			if _, err := time.Parse("2006-01-02", date); err != nil {
				http.Error(w, "Fecha de filtro inválida", http.StatusBadRequest)
				return
			}
		}
	}
	if from != "" && until != "" && from > until {
		http.Error(w, "La fecha desde no puede ser posterior a la fecha hasta", http.StatusBadRequest)
		return
	}
	search := strings.TrimSpace(query.Get("q"))
	if utf8.RuneCountInString(search) > 100 {
		http.Error(w, "El término de búsqueda es demasiado largo", http.StatusBadRequest)
		return
	}
	page := 1
	if value := query.Get("page"); value != "" {
		page, err = strconv.Atoi(value)
		if err != nil || page < 1 {
			http.Error(w, "Página inválida", http.StatusBadRequest)
			return
		}
	}
	userID := ""
	if user.Profile.Rol == "ADM" {
		userID = query.Get("usuario_id")
		if userID != "" && !userIDPattern.MatchString(userID) {
			http.Error(w, "Usuario inválido", http.StatusBadRequest)
			return
		}
	}

	args := make([]any, 0, 10)
	where := "TRUE"
	add := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if user.Profile.Rol != "ADM" {
		where += " AND p.usuario_id = " + add(user.Profile.ID) + "::uuid"
	}
	if state != "TODOS" {
		where += " AND p.estado = " + add(state) + "::public.estado_punto"
	}
	if categoryID > 0 {
		where += " AND p.categoria_id = " + add(categoryID)
	}
	if subcategoryID > 0 {
		where += " AND p.subcategoria_id = " + add(subcategoryID)
	}
	if ecoregionID > 0 {
		where += " AND p.ecorregion_id = " + add(ecoregionID)
	}
	if from != "" {
		where += " AND p.creado_en::date >= " + add(from) + "::date"
	}
	if until != "" {
		where += " AND p.creado_en::date <= " + add(until) + "::date"
	}
	if userID != "" {
		where += " AND p.usuario_id = " + add(userID) + "::uuid"
	}
	if search != "" {
		where += " AND (p.titulo ILIKE " + add("%"+search+"%") + " OR p.descripcion ILIKE " + add("%"+search+"%") + ")"
	}
	var total int
	if err := h.pool.QueryRow(r.Context(), `
		SELECT COUNT(*) FROM public.puntos p WHERE `+where, args...).Scan(&total); err != nil {
		log.Printf("count points list: %v", err)
		http.Error(w, "No se pudo cargar el listado", http.StatusInternalServerError)
		return
	}
	pages := (total + pointsPageSize - 1) / pointsPageSize
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	listArgs := append(append([]any(nil), args...), pointsPageSize, (page-1)*pointsPageSize)
	rows, err := h.pool.Query(r.Context(), `
		SELECT p.id, p.titulo, c.nombre, s.nombre, p.estado::text,
		       to_char(p.creado_en AT TIME ZONE 'America/Argentina/Salta', 'DD/MM/YYYY HH24:MI'),
		       concat_ws(' ', u.nombre, u.apellido), p.usuario_id::text
		FROM public.puntos p
		JOIN public.categorias c ON c.id = p.categoria_id
		JOIN public.subcategorias s ON s.id = p.subcategoria_id
		JOIN public.perfiles u ON u.id = p.usuario_id
		WHERE `+where+`
		ORDER BY p.creado_en DESC
		LIMIT $`+strconv.Itoa(len(args)+1)+` OFFSET $`+strconv.Itoa(len(args)+2), listArgs...)
	if err != nil {
		log.Printf("load points list: %v", err)
		http.Error(w, "No se pudo cargar el listado", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	data := templates.PointsListData{
		Items: make([]templates.PointListItem, 0), State: state, CategoriaID: categoryID,
		SubcatID: subcategoryID, EcoregionID: ecoregionID, UsuarioID: userID, Desde: from,
		Hasta: until, Query: search, Page: page, Pages: pages, Total: total,
		Admin: user.Profile.Rol == "ADM",
	}
	for rows.Next() {
		var item templates.PointListItem
		var ownerID string
		if err := rows.Scan(&item.ID, &item.Titulo, &item.Categoria, &item.Subcategoria, &item.Estado, &item.CreadoEn, &item.Autor, &ownerID); err != nil {
			log.Printf("read point list row: %v", err)
			http.Error(w, "No se pudo leer el listado", http.StatusInternalServerError)
			return
		}
		item.Owner = strings.EqualFold(ownerID, user.Profile.ID)
		item.CanEdit = canEditPointMetadata(user.Profile.Rol, item.Owner, item.Estado)
		item.CanDelete = canDeletePoint(user.Profile.Rol, item.Owner, item.Estado)
		item.CanReport = user.Profile.Estado == "HABILITADO" && item.Estado == "APROBADO"
		data.Items = append(data.Items, item)
	}
	if err := rows.Err(); err != nil {
		log.Printf("iterate points list: %v", err)
		http.Error(w, "No se pudo leer el listado", http.StatusInternalServerError)
		return
	}
	if err := h.loadPointListOptions(r, &data); err != nil {
		log.Printf("load point list filters: %v", err)
		http.Error(w, "No se pudieron cargar los filtros", http.StatusInternalServerError)
		return
	}
	if page > 1 {
		data.PreviousURL = pointListURL(r, page-1)
	}
	if page < pages {
		data.NextURL = pointListURL(r, page+1)
	}
	if isHTMX(r) {
		h.renderComponent(w, r, templates.PointsTable(data))
		return
	}
	h.render(w, r, "Gestión de Puntos", templates.PointsListPage(data))
}

func pointListURL(r *http.Request, page int) string {
	values := r.URL.Query()
	values.Set("page", strconv.Itoa(page))
	return "/puntos?" + values.Encode()
}

func (h *Handler) loadPointListOptions(r *http.Request, data *templates.PointsListData) error {
	categories, err := h.pointCategories(r)
	if err != nil {
		return err
	}
	data.Categories = categories
	subcategories, err := h.pointSubcategoryOptions(r, data.CategoriaID)
	if err != nil {
		return err
	}
	data.Subcategories = subcategories
	rows, err := h.pool.Query(r.Context(), `SELECT id, nombre FROM public.ecorregiones ORDER BY nombre`)
	if err != nil {
		return err
	}
	data.Ecoregions = make([]templates.PointOption, 0)
	for rows.Next() {
		var option templates.PointOption
		if err := rows.Scan(&option.ID, &option.Name); err != nil {
			rows.Close()
			return err
		}
		data.Ecoregions = append(data.Ecoregions, option)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if data.Admin {
		rows, err = h.pool.Query(r.Context(), `SELECT id::text, concat_ws(' ', nombre, apellido) FROM public.perfiles ORDER BY nombre, apellido`)
		if err != nil {
			return err
		}
		data.Users = make([]templates.PointUser, 0)
		for rows.Next() {
			var option templates.PointUser
			if err := rows.Scan(&option.ID, &option.Name); err != nil {
				rows.Close()
				return err
			}
			data.Users = append(data.Users, option)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	return nil
}

func (h *Handler) pointDetail(w http.ResponseWriter, r *http.Request) {
	id, err := parsePointID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var data templates.PointDetailData
	var ownerID string
	err = h.pool.QueryRow(r.Context(), `
		SELECT p.id, p.titulo, p.descripcion, p.estado::text, c.nombre, s.nombre,
		       to_char(p.creado_en AT TIME ZONE 'America/Argentina/Salta', 'DD/MM/YYYY HH24:MI'),
		       p.tipo_geo::text, ST_Y(p.geom::geometry), ST_X(p.geom::geometry), e.nombre,
		       COALESCE(p.altura::text, ''), p.fuente, p.web, COALESCE(p.mes, ''), COALESCE(p.ano, ''),
		       concat_ws(' ', u.nombre, u.apellido), u.institucion, p.usuario_id::text
		FROM public.puntos p
		JOIN public.categorias c ON c.id = p.categoria_id
		JOIN public.subcategorias s ON s.id = p.subcategoria_id
		JOIN public.ecorregiones e ON e.id = p.ecorregion_id
		JOIN public.perfiles u ON u.id = p.usuario_id
		WHERE p.id = $1`, id).Scan(
		&data.ID, &data.Titulo, &data.Descripcion, &data.Estado, &data.Categoria, &data.Subcategoria,
		&data.CreadoEn, &data.TipoGeo, &data.Lat, &data.Lng, &data.Ecoregion, &data.Altura,
		&data.Fuente, &data.Web, &data.Mes, &data.Ano, &data.Autor, &data.Institucion, &ownerID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("load point detail: %v", err)
		http.Error(w, "No se pudo cargar el punto", http.StatusInternalServerError)
		return
	}
	if data.Web != "" {
		webURL, err := url.ParseRequestURI(data.Web)
		if err != nil || (webURL.Scheme != "http" && webURL.Scheme != "https") || webURL.Host == "" {
			data.Web = ""
		}
	}
	user, signedIn := middleware.CurrentUser(r.Context())
	owner := signedIn && strings.EqualFold(ownerID, user.Profile.ID)
	admin := signedIn && user.Profile.Estado == "HABILITADO" && user.Profile.Rol == "ADM"
	if data.Estado != "APROBADO" && !(owner && user.Profile.Estado == "HABILITADO") && !admin {
		http.NotFound(w, r)
		return
	}
	if signedIn && user.Profile.Estado == "HABILITADO" {
		data.CanEdit = canEditPointMetadata(user.Profile.Rol, owner, data.Estado)
		data.CanDelete = canDeletePoint(user.Profile.Rol, owner, data.Estado)
		data.CanReport = data.Estado == "APROBADO" && (user.Profile.Rol == "USI" || user.Profile.Rol == "ADM")
		data.CanAddSighting = owner && user.Profile.Rol == "USI" && data.Estado == "APROBADO"
		data.CanModerate = admin && data.Estado == "PENDIENTE"
	}
	if err := h.loadPointDetailRelated(r, id, &data); err != nil {
		log.Printf("load point detail history and sightings: %v", err)
		http.Error(w, "No se pudo cargar el detalle del punto", http.StatusInternalServerError)
		return
	}
	data.Message = r.URL.Query().Get("error")
	h.render(w, r, data.Titulo, templates.PointDetailPage(data))
}

func mapValues(values map[string]string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	return result
}

func (h *Handler) loadPointDetailRelated(r *http.Request, id int, data *templates.PointDetailData) error {
	rows, err := h.pool.Query(r.Context(), `SELECT to_char(fecha, 'DD/MM/YYYY'), descripcion, COALESCE(nro_taxones::text, '') FROM public.avistamientos WHERE punto_id = $1 ORDER BY fecha DESC, id DESC`, id)
	if err != nil {
		return err
	}
	data.Avistamientos = make([]templates.PointSighting, 0)
	for rows.Next() {
		var sighting templates.PointSighting
		if err := rows.Scan(&sighting.Fecha, &sighting.Descripcion, &sighting.NroTaxones); err != nil {
			rows.Close()
			return err
		}
		data.Avistamientos = append(data.Avistamientos, sighting)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	rows, err = h.pool.Query(r.Context(), `
		SELECT COALESCE(h.estado_anterior::text, 'INICIAL'), h.estado_nuevo::text,
		       COALESCE(h.motivo, ''), concat_ws(' ', u.nombre, u.apellido),
		       to_char(h.creado_en AT TIME ZONE 'America/Argentina/Salta', 'DD/MM/YYYY HH24:MI')
		FROM public.historial_estados_punto h
		JOIN public.perfiles u ON u.id = h.usuario_id
		WHERE h.punto_id = $1 ORDER BY h.creado_en, h.id`, id)
	if err != nil {
		return err
	}
	data.Timeline = make([]templates.PointTimeline, 0)
	for rows.Next() {
		var event templates.PointTimeline
		if err := rows.Scan(&event.Anterior, &event.Nuevo, &event.Motivo, &event.Usuario, &event.Fecha); err != nil {
			rows.Close()
			return err
		}
		data.Timeline = append(data.Timeline, event)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	err = h.pool.QueryRow(r.Context(), `
		SELECT motivo FROM public.denuncias_punto WHERE punto_id = $1 ORDER BY creado_en DESC, id DESC LIMIT 1`, id).Scan(&data.LastReport)
	if errors.Is(err, pgx.ErrNoRows) {
		data.LastReport = ""
		return nil
	}
	return err
}

func (h *Handler) editPointPage(w http.ResponseWriter, r *http.Request) {
	id, err := parsePointID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	user, _ := middleware.CurrentUser(r.Context())
	data, ownerID, state, err := h.loadPointForm(r, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("load point edit form: %v", err)
		http.Error(w, "No se pudo cargar el punto", http.StatusInternalServerError)
		return
	}
	owner := strings.EqualFold(ownerID, user.Profile.ID)
	if state == "RECHAZADO" {
		http.Error(w, "No se pueden editar puntos rechazados", http.StatusForbidden)
		return
	}
	if !canEditPoint(user.Profile.Rol, owner, state) {
		http.Error(w, "No tenés permiso para editar este punto", http.StatusForbidden)
		return
	}
	if state == "APROBADO" && user.Profile.Rol == "USI" {
		http.Redirect(w, r, fmt.Sprintf("/puntos/%d", id), http.StatusSeeOther)
		return
	}
	data.Action = fmt.Sprintf("/puntos/%d/editar", id)
	data.Errors = map[string]string{}
	if err := h.loadPointFormOptions(r, &data); err != nil {
		log.Printf("load point edit options: %v", err)
		http.Error(w, "No se pudieron cargar las opciones", http.StatusInternalServerError)
		return
	}
	h.render(w, r, "Editar punto", templates.PointFormPage(data))
}

func (h *Handler) loadPointForm(r *http.Request, id int) (templates.PointFormData, string, string, error) {
	var data templates.PointFormData
	var ownerID, state string
	err := h.pool.QueryRow(r.Context(), `
		SELECT p.id, p.titulo, p.descripcion, p.tipo_geo::text, COALESCE(p.altura::text, ''),
		       p.fuente, p.web, p.institucion, COALESCE(p.mes, ''), COALESCE(p.ano, ''),
		       ST_Y(p.geom::geometry)::text, ST_X(p.geom::geometry)::text,
		       p.categoria_id, p.subcategoria_id, p.usuario_id::text, p.estado::text
		FROM public.puntos p WHERE p.id = $1`, id).Scan(
		&data.ID, &data.Titulo, &data.Descripcion, &data.TipoGeo, &data.Altura,
		&data.Fuente, &data.Web, &data.Institucion, &data.Mes, &data.Ano, &data.Lat, &data.Lng,
		&data.CategoriaID, &data.SubcategoriaID, &ownerID, &state,
	)
	if err != nil {
		return data, "", "", err
	}
	return data, ownerID, state, nil
}

func (h *Handler) updatePoint(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	id, err := parsePointID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	user, _ := middleware.CurrentUser(r.Context())
	data, sightings := pointFormValuesFromRequest(r)
	data.ID = id
	data.Action = fmt.Sprintf("/puntos/%d/editar", id)

	current, ownerID, state, err := h.loadPointForm(r, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("load point before update: %v", err)
		http.Error(w, "No se pudo cargar el punto", http.StatusInternalServerError)
		return
	}
	owner := strings.EqualFold(ownerID, user.Profile.ID)
	data.Institucion = current.Institucion
	if state == "RECHAZADO" || !canEditPoint(user.Profile.Rol, owner, state) {
		http.Error(w, "No tenés permiso para editar este punto", http.StatusForbidden)
		return
	}
	metadataAllowed := canEditPointMetadata(user.Profile.Rol, owner, state)
	if !metadataAllowed {
		if user.Profile.Rol != "USI" || !owner || state != "APROBADO" || r.FormValue("solo_avistamientos") != "1" {
			http.Error(w, "No podés modificar los metadatos de un punto aprobado", http.StatusForbidden)
			return
		}
		data = current
		data.ID, data.Action = id, fmt.Sprintf("/puntos/%d/editar", id)
		data.Avistamientos = sightings
		data.Errors = validSightings(sightings)
		if len(sightings) == 0 {
			data.Errors["avistamientos"] = "Agregá al menos un avistamiento."
		}
		if len(data.Errors) > 0 {
			values := r.URL.Query()
			values.Set("error", strings.Join(mapValues(data.Errors), " "))
			r.URL.RawQuery = values.Encode()
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnprocessableEntity)
			h.pointDetail(w, r)
			return
		}
	} else {
		data.Errors = validatePointForm(data, sightings)
		if len(data.Errors) > 0 {
			h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
			return
		}
		lat, _ := strconv.ParseFloat(data.Lat, 64)
		lng, _ := strconv.ParseFloat(data.Lng, 64)
		inSalta, err := pointInsideSalta(r.Context(), h.pool, lng, lat)
		if err != nil {
			log.Printf("validate edited point inside Salta: %v", err)
			http.Error(w, "No se pudo validar la ubicación", http.StatusInternalServerError)
			return
		}
		if !inSalta {
			data.Errors["coordinates"] = "Las coordenadas deben estar dentro de los límites de Salta."
			h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
			return
		}
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin point update: %v", err)
		http.Error(w, "No se pudo iniciar la edición", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	var lockedState, lockedOwner string
	if err := tx.QueryRow(r.Context(), `SELECT estado::text, usuario_id::text FROM public.puntos WHERE id=$1 FOR UPDATE`, id).Scan(&lockedState, &lockedOwner); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			log.Printf("lock point for update: %v", err)
			http.Error(w, "No se pudo validar el punto", http.StatusInternalServerError)
		}
		return
	}
	if lockedState != state || !strings.EqualFold(lockedOwner, user.Profile.ID) && strings.EqualFold(ownerID, user.Profile.ID) {
		http.Error(w, "El punto cambió durante la edición. Volvé a cargarlo.", http.StatusConflict)
		return
	}
	if lockedState == "RECHAZADO" || !canEditPoint(user.Profile.Rol, strings.EqualFold(lockedOwner, user.Profile.ID), lockedState) ||
		(!metadataAllowed && lockedState != "APROBADO") {
		http.Error(w, "No tenés permiso para editar este punto", http.StatusForbidden)
		return
	}
	newState := state
	if metadataAllowed {
		switch {
		case user.Profile.Rol == "ADM" && state == "APROBADO":
			newState = "APROBADO"
		case user.Profile.Rol == "ADM":
			newState = "APROBADO"
		default:
			newState = "PENDIENTE"
		}
		lat, _ := strconv.ParseFloat(data.Lat, 64)
		lng, _ := strconv.ParseFloat(data.Lng, 64)
		var categoryValid bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM public.subcategorias WHERE id=$1 AND categoria_id=$2)`, data.SubcategoriaID, data.CategoriaID).Scan(&categoryValid); err != nil {
			log.Printf("validate edited category: %v", err)
			http.Error(w, "No se pudo validar la categoría", http.StatusInternalServerError)
			return
		}
		if !categoryValid {
			data.Errors = map[string]string{"categoria_id": "La subcategoría no pertenece a la categoría seleccionada."}
			h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
			return
		}
		tag, err := tx.Exec(r.Context(), `
			UPDATE public.puntos p
			SET titulo=$1, descripcion=$2, institucion=$3, fuente=$4, web=$5,
			    ano=NULLIF($6, ''), mes=NULLIF($7, ''), tipo_geo=$8::public.tipo_geometria,
			    geom=ST_SetSRID(ST_MakePoint($9, $10), 4326), altura=NULLIF($11, '')::numeric,
			    categoria_id=$12, subcategoria_id=$13, ecorregion_id=e.id,
			    estado=$14::public.estado_punto,
			    motivo_rechazo=NULL,
			    actualizado_en=now()
			FROM public.ecorregiones e
			WHERE p.id=$15
			  AND ST_Intersects(e.geom, ST_SetSRID(ST_MakePoint($9, $10), 4326))`, data.Titulo, data.Descripcion,
			data.Institucion, data.Fuente, data.Web, data.Ano, data.Mes, data.TipoGeo,
			lng, lat, data.Altura, data.CategoriaID, data.SubcategoriaID, newState, id)
		if err != nil {
			log.Printf("update point metadata: %v", err)
			http.Error(w, "No se pudo actualizar el punto", http.StatusInternalServerError)
			return
		}
		if tag.RowsAffected() == 0 {
			data.Errors = map[string]string{"coordinates": "No se encontró una ecorregión para estas coordenadas."}
			h.renderPointFormError(w, r, data, http.StatusUnprocessableEntity)
			return
		}
	}
	if err := insertSightings(r, tx, id, sightings); err != nil {
		log.Printf("insert sightings while editing point: %v", err)
		http.Error(w, "No se pudieron guardar los avistamientos", http.StatusInternalServerError)
		return
	}
	reason := "Edición del punto"
	if !metadataAllowed {
		reason = "Se agregó un avistamiento"
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO public.historial_estados_punto (punto_id, estado_anterior, estado_nuevo, usuario_id, motivo)
		VALUES ($1, $2::public.estado_punto, $3::public.estado_punto, $4::uuid, $5)`,
		id, state, newState, user.Profile.ID, reason); err != nil {
		log.Printf("insert point update history: %v", err)
		http.Error(w, "No se pudo registrar el historial del punto", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit point update: %v", err)
		http.Error(w, "No se pudo confirmar la edición", http.StatusInternalServerError)
		return
	}
	redirect(w, r, fmt.Sprintf("/puntos/%d", id))
}

func (h *Handler) deletePoint(w http.ResponseWriter, r *http.Request) {
	id, err := parsePointID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	user, _ := middleware.CurrentUser(r.Context())
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin point deletion: %v", err)
		http.Error(w, "No se pudo iniciar la eliminación", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	var ownerID, state string
	err = tx.QueryRow(r.Context(), `SELECT usuario_id::text, estado::text FROM public.puntos WHERE id=$1 FOR UPDATE`, id).Scan(&ownerID, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("load point before deletion: %v", err)
		http.Error(w, "No se pudo validar el punto", http.StatusInternalServerError)
		return
	}
	if !canDeletePoint(user.Profile.Rol, strings.EqualFold(ownerID, user.Profile.ID), state) {
		http.Error(w, "No tenés permiso para eliminar este punto", http.StatusForbidden)
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM public.puntos WHERE id=$1`, id); err != nil {
		log.Printf("delete point: %v", err)
		http.Error(w, "No se pudo eliminar el punto", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit point deletion: %v", err)
		http.Error(w, "No se pudo confirmar la eliminación", http.StatusInternalServerError)
		return
	}
	redirect(w, r, "/puntos")
}

func (h *Handler) moderatePoint(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	id, err := parsePointID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	user, _ := middleware.CurrentUser(r.Context())
	targetState := r.FormValue("estado")
	motive := strings.TrimSpace(r.FormValue("motivo"))
	if targetState != "APROBADO" && targetState != "RECHAZADO" {
		http.Error(w, "Estado de moderación inválido", http.StatusBadRequest)
		return
	}
	if targetState == "RECHAZADO" && (motive == "" || utf8.RuneCountInString(motive) > 255) {
		http.Error(w, "El motivo de rechazo es obligatorio y no puede superar 255 caracteres", http.StatusBadRequest)
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin point moderation: %v", err)
		http.Error(w, "No se pudo iniciar la moderación", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	var oldState string
	if err := tx.QueryRow(r.Context(), `SELECT estado::text FROM public.puntos WHERE id=$1 FOR UPDATE`, id).Scan(&oldState); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			log.Printf("lock point for moderation: %v", err)
			http.Error(w, "No se pudo validar el punto", http.StatusInternalServerError)
		}
		return
	}
	if oldState != "PENDIENTE" {
		http.Error(w, "Solo se pueden moderar puntos pendientes", http.StatusConflict)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE public.puntos SET estado=$1::public.estado_punto,
			motivo_rechazo=NULLIF($2, ''), actualizado_en=now()
		WHERE id=$3`, targetState, motive, id); err != nil {
		log.Printf("update point moderation state: %v", err)
		http.Error(w, "No se pudo actualizar el estado", http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO public.historial_estados_punto (punto_id, estado_anterior, estado_nuevo, usuario_id, motivo)
		VALUES ($1, $2::public.estado_punto, $3::public.estado_punto, $4::uuid, NULLIF($5, ''))`,
		id, oldState, targetState, user.Profile.ID, motive); err != nil {
		log.Printf("insert moderation history: %v", err)
		http.Error(w, "No se pudo registrar el historial de moderación", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit point moderation: %v", err)
		http.Error(w, "No se pudo confirmar la moderación", http.StatusInternalServerError)
		return
	}
	if isHTMX(r) {
		var item templates.PointListItem
		var ownerID string
		err := h.pool.QueryRow(r.Context(), `
			SELECT p.id, p.titulo, c.nombre, s.nombre, p.estado::text,
			       to_char(p.creado_en AT TIME ZONE 'America/Argentina/Salta', 'DD/MM/YYYY HH24:MI'),
			       concat_ws(' ', u.nombre, u.apellido), p.usuario_id::text
			FROM public.puntos p
			JOIN public.categorias c ON c.id=p.categoria_id
			JOIN public.subcategorias s ON s.id=p.subcategoria_id
			JOIN public.perfiles u ON u.id=p.usuario_id
			WHERE p.id=$1`, id).Scan(
			&item.ID, &item.Titulo, &item.Categoria, &item.Subcategoria, &item.Estado,
			&item.CreadoEn, &item.Autor, &ownerID,
		)
		if err != nil {
			log.Printf("load moderated point row: %v", err)
			http.Error(w, "No se pudo actualizar la fila del punto", http.StatusInternalServerError)
			return
		}
		item.CanEdit = canEditPointMetadata("ADM", false, item.Estado)
		item.CanDelete = canDeletePoint("ADM", false, item.Estado)
		item.CanReport = item.Estado == "APROBADO"
		h.renderComponent(w, r, templates.PointListRow(item, true))
		return
	}
	redirect(w, r, fmt.Sprintf("/puntos/%d", id))
}

func (h *Handler) reportPointPage(w http.ResponseWriter, r *http.Request) {
	id, err := parsePointID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var state string
	if err := h.pool.QueryRow(r.Context(), `SELECT estado::text FROM public.puntos WHERE id=$1`, id).Scan(&state); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			log.Printf("load point for report form: %v", err)
			http.Error(w, "No se pudo cargar el punto", http.StatusInternalServerError)
		}
		return
	}
	if state != "APROBADO" {
		http.Error(w, "Solo se pueden denunciar puntos aprobados", http.StatusConflict)
		return
	}
	h.render(w, r, "Denunciar punto", templates.PointReportPage(id, "", ""))
}

func (h *Handler) reportPoint(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	id, err := parsePointID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	user, _ := middleware.CurrentUser(r.Context())
	motive := strings.TrimSpace(r.FormValue("motivo"))
	if motive == "" || utf8.RuneCountInString(motive) > 2000 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		h.render(w, r, "Denunciar punto", templates.PointReportPage(id, motive, "El motivo es obligatorio y no puede superar 2000 caracteres."))
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin point report: %v", err)
		http.Error(w, "No se pudo iniciar la denuncia", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	var oldState, ownerID string
	if err := tx.QueryRow(r.Context(), `SELECT estado::text, usuario_id::text FROM public.puntos WHERE id=$1 FOR UPDATE`, id).Scan(&oldState, &ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			log.Printf("lock point for report: %v", err)
			http.Error(w, "No se pudo validar el punto", http.StatusInternalServerError)
		}
		return
	}
	if oldState != "APROBADO" {
		http.Error(w, "Solo se pueden denunciar puntos aprobados", http.StatusConflict)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO public.denuncias_punto (punto_id, usuario_id, motivo) VALUES ($1, $2::uuid, $3)`,
		id, user.Profile.ID, motive); err != nil {
		log.Printf("insert point report: %v", err)
		http.Error(w, "No se pudo guardar la denuncia", http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE public.puntos SET estado='DENUNCIADO', actualizado_en=now() WHERE id=$1`, id); err != nil {
		log.Printf("mark reported point: %v", err)
		http.Error(w, "No se pudo cambiar el estado del punto", http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO public.historial_estados_punto (punto_id, estado_anterior, estado_nuevo, usuario_id, motivo)
		VALUES ($1, 'APROBADO', 'DENUNCIADO', $2::uuid, $3)`, id, user.Profile.ID, motive); err != nil {
		log.Printf("insert point report history: %v", err)
		http.Error(w, "No se pudo registrar el historial de la denuncia", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit point report: %v", err)
		http.Error(w, "No se pudo confirmar la denuncia", http.StatusInternalServerError)
		return
	}
	location := "/puntos"
	if user.Profile.Rol == "ADM" || strings.EqualFold(ownerID, user.Profile.ID) {
		location = fmt.Sprintf("/puntos/%d", id)
	}
	redirect(w, r, location)
}

var pointStates = map[string]bool{
	"PENDIENTE": true, "APROBADO": true, "RECHAZADO": true, "DENUNCIADO": true,
}
