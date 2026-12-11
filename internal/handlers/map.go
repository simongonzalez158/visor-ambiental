package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"visor-ambiental/internal/middleware"
)

var officialMapSubcategories = []string{
	"Hongos",
	"Invertebrados",
	"Plantas",
	"Protistas",
	"Vertebrados",
	"Estaciones meteorológicas",
	"Degradación de tierras y desertificación",
	"Edafología",
	"Geología",
	"Geomorfología",
	"Glaciología",
	"Vulcanismo y Sismicidad",
	"Aguas Continentales",
	"Aguas Subterráneas",
}

type geoJSONFeature struct {
	Type       string          `json:"type"`
	Geometry   json.RawMessage `json:"geometry"`
	Properties map[string]any  `json:"properties"`
}

type geoJSONFeatureCollection struct {
	Type     string           `json:"type"`
	Features []geoJSONFeature `json:"features"`
}

func (h *Handler) saltaLayer(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, nprov, ST_AsGeoJSON(geom)
		FROM public.limites_salta
		ORDER BY id`)
	if err != nil {
		mapQueryError(w, "load Salta boundary", err)
		return
	}
	defer rows.Close()

	collection := geoJSONFeatureCollection{Type: "FeatureCollection", Features: make([]geoJSONFeature, 0)}
	for rows.Next() {
		var id int
		var province string
		var geometry []byte
		if err := rows.Scan(&id, &province, &geometry); err != nil {
			mapQueryError(w, "read Salta boundary", err)
			return
		}
		collection.Features = append(collection.Features, geoJSONFeature{
			Type: "Feature", Geometry: json.RawMessage(geometry),
			Properties: map[string]any{"id": id, "nprov": province},
		})
	}
	if err := rows.Err(); err != nil {
		mapQueryError(w, "iterate Salta boundary", err)
		return
	}
	writeGeoJSON(w, collection)
}

func (h *Handler) ecoregionsLayer(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, source_id, nombre, hectareas::float8, ST_AsGeoJSON(geom)
		FROM public.ecorregiones
		ORDER BY nombre ASC`)
	if err != nil {
		mapQueryError(w, "load ecoregions", err)
		return
	}
	defer rows.Close()

	collection := geoJSONFeatureCollection{Type: "FeatureCollection", Features: make([]geoJSONFeature, 0)}
	for rows.Next() {
		var id int
		var sourceID, name pgtype.Text
		var hectares pgtype.Float8
		var geometry []byte
		if err := rows.Scan(&id, &sourceID, &name, &hectares, &geometry); err != nil {
			mapQueryError(w, "read ecoregion", err)
			return
		}
		properties := map[string]any{"id": id, "source_id": sourceID.String, "nombre": name.String}
		if hectares.Valid {
			properties["hectareas"] = hectares.Float64
		} else {
			properties["hectareas"] = nil
		}
		collection.Features = append(collection.Features, geoJSONFeature{
			Type: "Feature", Geometry: json.RawMessage(geometry), Properties: properties,
		})
	}
	if err := rows.Err(); err != nil {
		mapQueryError(w, "iterate ecoregions", err)
		return
	}
	writeGeoJSON(w, collection)
}

func (h *Handler) pointsLayer(w http.ResponseWriter, r *http.Request) {
	subcategoryIDs, err := parseIDFilters(r.URL.Query()["subcategoria_id"])
	if err != nil {
		http.Error(w, "El filtro subcategoria_id debe contener IDs enteros positivos", http.StatusBadRequest)
		return
	}
	ecoregionIDs, err := parseIDFilters(r.URL.Query()["ecorregion_id"])
	if err != nil {
		http.Error(w, "El filtro ecorregion_id debe contener IDs enteros positivos", http.StatusBadRequest)
		return
	}

	args := make([]any, 0, 4)
	addArgument := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}

	where := "(p.estado = 'APROBADO'"
	if r.URL.Query().Get("mis_puntos") == "1" {
		if user, ok := middleware.CurrentUser(r.Context()); ok {
			where += " OR p.usuario_id = " + addArgument(user.Profile.ID) + "::uuid"
		}
	}
	where += ")"
	if len(subcategoryIDs) > 0 {
		where += " AND p.subcategoria_id = ANY(" + addArgument(subcategoryIDs) + "::int[])"
	}
	if len(ecoregionIDs) > 0 {
		var totalEcoregions, selectedEcoregions int
		err := h.pool.QueryRow(r.Context(), `
			SELECT COUNT(*),
			       COUNT(*) FILTER (WHERE id = ANY($1::int[]))
			FROM public.ecorregiones`, ecoregionIDs).Scan(&totalEcoregions, &selectedEcoregions)
		if err != nil {
			mapQueryError(w, "count selected ecoregions", err)
			return
		}
		if selectedEcoregions != totalEcoregions {
			where += " AND p.ecorregion_id = ANY(" + addArgument(ecoregionIDs) + "::int[])"
		}
	}
	if query := strings.TrimSpace(r.URL.Query().Get("q")); query != "" {
		placeholder := addArgument("%" + query + "%")
		where += " AND (p.titulo ILIKE " + placeholder + " OR p.descripcion ILIKE " + placeholder + ")"
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT p.id, p.titulo, p.descripcion, p.altura::float8, p.fuente, p.web,
		       NULLIF(CONCAT_WS('-', NULLIF(p.ano, ''), NULLIF(p.mes, '')), ''),
		       p.estado::text, c.nombre, s.id, s.nombre,
		       CASE WHEN s.color_hex ~ '^#[[:xdigit:]]{6}$' THEN s.color_hex ELSE '#10B981' END,
		       p.ecorregion_id, COALESCE(NULLIF(BTRIM(e.nombre), ''), 'Ecorregión no disponible'),
		       ST_AsGeoJSON(p.geom)
		FROM public.puntos p
		JOIN public.subcategorias s ON s.id = p.subcategoria_id
		JOIN public.categorias c ON c.id = p.categoria_id
		LEFT JOIN public.ecorregiones e ON p.ecorregion_id = e.id
		WHERE `+where+`
		ORDER BY p.id`, args...)
	if err != nil {
		mapQueryError(w, "load environmental points", err)
		return
	}
	defer rows.Close()

	collection := geoJSONFeatureCollection{Type: "FeatureCollection", Features: make([]geoJSONFeature, 0)}
	for rows.Next() {
		var id, subcategoryID, ecoregionID int
		var title, description, source, web, status, categoryName, subcategoryName, color, ecoregionName string
		var altitude pgtype.Float8
		var dateText pgtype.Text
		var geometry []byte
		if err := rows.Scan(
			&id, &title, &description, &altitude, &source, &web,
			&dateText, &status, &categoryName, &subcategoryID, &subcategoryName,
			&color, &ecoregionID, &ecoregionName, &geometry,
		); err != nil {
			mapQueryError(w, "read environmental point", err)
			return
		}
		properties := map[string]any{
			"id": id, "titulo": title, "descripcion": description, "fuente": source, "web": web,
			"fecha_relevamiento": dateText.String, "estado": status, "categoria_nombre": categoryName,
			"subcategoria_id": subcategoryID, "subcategoria_nombre": subcategoryName, "color_hex": color,
			"ecorregion_id": ecoregionID, "ecorregion_nombre": ecoregionName,
		}
		if altitude.Valid {
			properties["altura"] = altitude.Float64
		} else {
			properties["altura"] = nil
		}
		collection.Features = append(collection.Features, geoJSONFeature{
			Type: "Feature", Geometry: json.RawMessage(geometry), Properties: properties,
		})
	}
	if err := rows.Err(); err != nil {
		mapQueryError(w, "iterate environmental points", err)
		return
	}
	writeGeoJSON(w, collection)
}

func parseIDFilters(values []string) ([]int, error) {
	ids := make([]int, 0)
	seen := make(map[int]struct{})
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := strconv.Atoi(part)
			if err != nil || id < 1 {
				return nil, errors.New("invalid ID filter")
			}
			if _, exists := seen[id]; !exists {
				ids = append(ids, id)
				seen[id] = struct{}{}
			}
		}
	}
	return ids, nil
}

func writeGeoJSON(w http.ResponseWriter, collection geoJSONFeatureCollection) {
	w.Header().Set("Content-Type", "application/geo+json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(collection); err != nil {
		log.Printf("encode GeoJSON response: %v", err)
	}
}

func mapQueryError(w http.ResponseWriter, operation string, err error) {
	log.Printf("%s: %v", operation, err)
	http.Error(w, "No se pudieron cargar los datos geográficos", http.StatusInternalServerError)
}
