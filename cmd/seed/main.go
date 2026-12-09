package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"visor-ambiental/internal/config"
	"visor-ambiental/internal/db"

	"github.com/jackc/pgx/v5"
)

type featureCollection struct {
	Features []feature `json:"features"`
}

type feature struct {
	Geometry   json.RawMessage `json:"geometry"`
	Properties map[string]any  `json:"properties"`
}

type subcategorySeed struct {
	category string
	name     string
	color    string
}

var subcategories = []subcategorySeed{
	{"Biota", "Hongos", "#8E44AD"},
	{"Biota", "Invertebrados", "#E67E22"},
	{"Biota", "Plantas", "#27AE60"},
	{"Biota", "Protistas", "#16A085"},
	{"Biota", "Vertebrados", "#C0392B"},
	{"Clima y meteorología", "Estaciones meteorológicas", "#B7791F"},
	{"Geografía Física", "Degradación de tierras y desertificación", "#A93226"},
	{"Geografía Física", "Edafología", "#795548"},
	{"Geografía Física", "Geología", "#5D6D7E"},
	{"Geografía Física", "Geomorfología", "#D35400"},
	{"Geografía Física", "Glaciología", "#2980B9"},
	{"Geografía Física", "Vulcanismo y Sismicidad", "#7F1D1D"},
	{"Hidrografía", "Aguas Continentales", "#1F77B4"},
	{"Hidrografía", "Aguas Subterráneas", "#00A6A6"},
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	salta, err := readFeatures("data/salta.json")
	if err != nil {
		return err
	}
	ecoregions, err := readFeatures("data/ecoregions-min.json")
	if err != nil {
		return err
	}
	if len(salta) != 1 {
		return fmt.Errorf("data/salta.json: expected 1 feature, found %d", len(salta))
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin seed transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `ALTER TABLE public.ecorregiones ADD COLUMN IF NOT EXISTS source_id text`); err != nil {
		return fmt.Errorf("add source_id to ecorregiones: %w", err)
	}
	if _, err := tx.Exec(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS ecorregiones_source_id_key ON public.ecorregiones (source_id)`); err != nil {
		return fmt.Errorf("create unique source_id index: %w", err)
	}

	saltaName, ok := salta[0].Properties["nprov"].(string)
	if !ok || saltaName == "" {
		return fmt.Errorf("data/salta.json: property nprov must be a non-empty string")
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO limites_salta (nprov, geom)
		SELECT $1, ST_SetSRID(ST_GeomFromGeoJSON($2), 4326)
		WHERE NOT EXISTS (SELECT 1 FROM limites_salta WHERE nprov = $1)`,
		saltaName, string(salta[0].Geometry))
	if err != nil {
		return fmt.Errorf("insert Salta boundary: %w", err)
	}
	log.Printf("Salta boundary: %d inserted", tag.RowsAffected())

	integerIDs := map[string]int{
		"altos-andes":                 1,
		"puna":                        2,
		"yungas":                      3,
		"chaco-seco":                  4,
		"monte-de-sierras-y-bolsones": 5,
	}
	for i, item := range ecoregions {
		sourceID, ok := item.Properties["id"].(string)
		if !ok || sourceID == "" {
			return fmt.Errorf("ecoregion feature %d: property id must be a non-empty string", i)
		}
		id, ok := integerIDs[sourceID]
		if !ok {
			return fmt.Errorf("ecoregion %q has no stable integer ID mapping", sourceID)
		}
		name, ok := item.Properties["Ecorregion"].(string)
		if !ok || name == "" {
			return fmt.Errorf("ecoregion %q: property Ecorregion must be a non-empty string", sourceID)
		}
		hectares, ok := item.Properties["Hectareas"].(float64)
		if !ok {
			return fmt.Errorf("ecoregion %q: property Hectareas must be numeric", sourceID)
		}

		tag, err := tx.Exec(ctx, `
			INSERT INTO public.ecorregiones (id, source_id, nombre, hectareas, geom)
			VALUES ($1, $2, $3, $4, ST_SetSRID(ST_GeomFromGeoJSON($5), 4326))
			ON CONFLICT (id) DO NOTHING`,
			id, sourceID, name, hectares, string(item.Geometry))
		if err != nil {
			return fmt.Errorf("insert ecoregion %q: %w", sourceID, err)
		}
		log.Printf("Ecoregion %q: %d inserted", sourceID, tag.RowsAffected())
	}

	for _, category := range []string{"Biota", "Clima y meteorología", "Geografía Física", "Hidrografía"} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.categorias (nombre)
			VALUES ($1)
			ON CONFLICT (nombre) DO NOTHING`, category); err != nil {
			return fmt.Errorf("ensure category %q: %w", category, err)
		}
	}
	for _, subcategory := range subcategories {
		tag, err := tx.Exec(ctx, `
			INSERT INTO public.subcategorias (categoria_id, nombre, color_hex)
			SELECT id, $2, $3
			FROM public.categorias
			WHERE nombre = $1
			ON CONFLICT (categoria_id, nombre) DO NOTHING`,
			subcategory.category, subcategory.name, subcategory.color)
		if err != nil {
			return fmt.Errorf("insert subcategory %q: %w", subcategory.name, err)
		}
		log.Printf("Subcategory %q (%s): %d inserted", subcategory.name, subcategory.category, tag.RowsAffected())
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit seed transaction: %w", err)
	}
	return nil
}

func readFeatures(path string) ([]feature, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var collection featureCollection
	if err := json.Unmarshal(data, &collection); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for i, item := range collection.Features {
		if len(item.Geometry) == 0 || string(item.Geometry) == "null" {
			return nil, fmt.Errorf("%s: feature %d has no geometry", path, i)
		}
	}
	return collection.Features, nil
}
