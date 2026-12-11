package handlers

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"visor-ambiental/web/templates"
)

func TestPointEditPermissionMatrix(t *testing.T) {
	tests := []struct {
		name            string
		role            string
		owner           bool
		state           string
		canEdit         bool
		canEditMetadata bool
	}{
		{name: "author can edit pending", role: "USI", owner: true, state: "PENDIENTE", canEdit: true, canEditMetadata: true},
		{name: "other user cannot edit pending", role: "USI", state: "PENDIENTE"},
		{name: "admin can edit pending", role: "ADM", state: "PENDIENTE", canEdit: true, canEditMetadata: true},
		{name: "author can edit denounced", role: "USI", owner: true, state: "DENUNCIADO", canEdit: true, canEditMetadata: true},
		{name: "admin can edit denounced", role: "ADM", state: "DENUNCIADO", canEdit: true, canEditMetadata: true},
		{name: "approved author can add sightings only", role: "USI", owner: true, state: "APROBADO", canEdit: true},
		{name: "approved other user cannot edit", role: "USI", state: "APROBADO"},
		{name: "admin can edit approved", role: "ADM", state: "APROBADO", canEdit: true, canEditMetadata: true},
		{name: "author cannot edit rejected", role: "USI", owner: true, state: "RECHAZADO"},
		{name: "admin cannot edit rejected", role: "ADM", state: "RECHAZADO"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := canEditPoint(test.role, test.owner, test.state); got != test.canEdit {
				t.Errorf("canEditPoint() = %t, want %t", got, test.canEdit)
			}
			if got := canEditPointMetadata(test.role, test.owner, test.state); got != test.canEditMetadata {
				t.Errorf("canEditPointMetadata() = %t, want %t", got, test.canEditMetadata)
			}
		})
	}
}

func TestPointDeletePermissionMatrix(t *testing.T) {
	tests := []struct {
		name  string
		role  string
		owner bool
		state string
		want  bool
	}{
		{name: "author deletes own pending", role: "USI", owner: true, state: "PENDIENTE", want: true},
		{name: "author cannot delete another pending", role: "USI", state: "PENDIENTE"},
		{name: "author cannot delete approved", role: "USI", owner: true, state: "APROBADO"},
		{name: "admin deletes denounced", role: "ADM", state: "DENUNCIADO", want: true},
		{name: "admin deletes rejected", role: "ADM", state: "RECHAZADO", want: true},
		{name: "admin cannot delete pending", role: "ADM", state: "PENDIENTE"},
		{name: "admin cannot delete approved", role: "ADM", state: "APROBADO"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := canDeletePoint(test.role, test.owner, test.state); got != test.want {
				t.Errorf("canDeletePoint() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestValidSightingsRequiresDateAndDescriptionAndAllowsOptionalTaxons(t *testing.T) {
	tests := []struct {
		name      string
		sightings []templates.PointSighting
		wantError bool
	}{
		{name: "no sightings", sightings: nil},
		{name: "valid sighting without taxon count", sightings: []templates.PointSighting{{Fecha: "2025-03-07", Descripcion: "Registro"}}},
		{name: "missing date", sightings: []templates.PointSighting{{Descripcion: "Registro"}}, wantError: true},
		{name: "missing description", sightings: []templates.PointSighting{{Fecha: "2025-03-07"}}, wantError: true},
		{name: "invalid date", sightings: []templates.PointSighting{{Fecha: "07/03/2025", Descripcion: "Registro"}}, wantError: true},
		{name: "negative taxon count", sightings: []templates.PointSighting{{Fecha: "2025-03-07", Descripcion: "Registro", NroTaxones: "-1"}}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := validSightings(test.sightings)
			if (len(got) > 0) != test.wantError {
				t.Fatalf("validSightings() errors = %#v, wantError %t", got, test.wantError)
			}
		})
	}
}

func TestValidatePointFormRequiresMonthAndYear(t *testing.T) {
	valid := templates.PointFormData{
		Titulo:         "Avistamiento",
		Descripcion:    "Descripción del relevamiento",
		TipoGeo:        "Punto",
		CategoriaID:    1,
		SubcategoriaID: 1,
		Lat:            "-24.79",
		Lng:            "-65.41",
		Mes:            "3",
		Ano:            "2025",
	}

	tests := []struct {
		name      string
		mes       string
		ano       string
		wantMes   string
		wantAno   string
	}{
		{name: "valid month and year", mes: "3", ano: "2025"},
		{name: "empty month", mes: "", ano: "2025", wantMes: "El mes de relevamiento es obligatorio."},
		{name: "empty year", mes: "3", ano: "", wantAno: "El año de relevamiento es obligatorio."},
		{name: "month below range", mes: "0", ano: "2025", wantMes: "El mes de relevamiento debe estar entre 1 y 12."},
		{name: "month above range", mes: "13", ano: "2025", wantMes: "El mes de relevamiento debe estar entre 1 y 12."},
		{name: "month is not numeric", mes: "marzo", ano: "2025", wantMes: "El mes de relevamiento debe estar entre 1 y 12."},
		{name: "year below range", mes: "3", ano: "1899", wantAno: "El año de relevamiento debe estar entre 1900 y 2200."},
		{name: "year above range", mes: "3", ano: "2201", wantAno: "El año de relevamiento debe estar entre 1900 y 2200."},
		{name: "year is not numeric", mes: "3", ano: "veinte", wantAno: "El año de relevamiento debe estar entre 1900 y 2200."},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := valid
			data.Mes = test.mes
			data.Ano = test.ano

			errorsByField := validatePointForm(data, nil)
			if got := errorsByField["mes"]; got != test.wantMes {
				t.Errorf("mes error = %q, want %q", got, test.wantMes)
			}
			if got := errorsByField["ano"]; got != test.wantAno {
				t.Errorf("ano error = %q, want %q", got, test.wantAno)
			}
		})
	}
}

type fakePointBoundary struct {
	inside bool
	query  string
	args   []any
}

type fakePointBoundaryRow struct {
	inside bool
}

func (row fakePointBoundaryRow) Scan(dest ...any) error {
	value, ok := dest[0].(*bool)
	if !ok {
		return pgx.ErrNoRows
	}
	*value = row.inside
	return nil
}

func (boundary *fakePointBoundary) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	boundary.query = query
	boundary.args = args
	return fakePointBoundaryRow{inside: boundary.inside}
}

func TestPointInsideSaltaUsesPostGISContainsWithLongitudeAndLatitude(t *testing.T) {
	tests := []struct {
		name   string
		lng    float64
		lat    float64
		inside bool
	}{
		{name: "inside Salta", lng: -65.41, lat: -24.79, inside: true},
		{name: "outside Salta", lng: -65.41, lat: -30.00, inside: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			boundary := &fakePointBoundary{inside: test.inside}
			got, err := pointInsideSalta(context.Background(), boundary, test.lng, test.lat)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.inside {
				t.Fatalf("pointInsideSalta() = %t, want %t", got, test.inside)
			}
			if !strings.Contains(boundary.query, "ST_Contains") || !strings.Contains(boundary.query, "ST_MakePoint($1, $2)") {
				t.Fatalf("boundary query does not use expected PostGIS predicate: %s", boundary.query)
			}
			if len(boundary.args) != 2 || boundary.args[0] != test.lng || boundary.args[1] != test.lat {
				t.Fatalf("boundary query args = %#v, want longitude then latitude", boundary.args)
			}
		})
	}
}

func TestValidCoordinateRange(t *testing.T) {
	for _, test := range []struct {
		lat, lng float64
		want     bool
	}{
		{lat: -24.79, lng: -65.41, want: true},
		{lat: 90, lng: 180, want: true},
		{lat: 90.01, lng: 0, want: false},
		{lat: 0, lng: -180.01, want: false},
	} {
		if got := validCoordinateRange(test.lat, test.lng); got != test.want {
			t.Errorf("validCoordinateRange(%f, %f) = %t, want %t", test.lat, test.lng, got, test.want)
		}
	}
}
