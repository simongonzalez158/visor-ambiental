package templates

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func renderHTML(t *testing.T, component templ.Component) string {
	t.Helper()
	var rendered bytes.Buffer
	if err := component.Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	return rendered.String()
}

func TestLoginErrorAndFormShareHTMXReplacementTarget(t *testing.T) {
	html := renderHTML(t, LoginForm(LoginFormData{Email: "person@example.org", Message: "Credenciales incorrectas"}))
	if !strings.Contains(html, `id="login-form-container"`) ||
		!strings.Contains(html, `hx-target="#login-form-container"`) ||
		!strings.Contains(html, `hx-swap="outerHTML"`) {
		t.Fatalf("login response does not replace the message and form together: %s", html)
	}
	if count := strings.Count(html, `role="alert"`); count != 1 {
		t.Fatalf("rendered login form contains %d error messages, want one", count)
	}
}

func TestPointListSubcategoryFilterIsDependentOnCategory(t *testing.T) {
	tests := []struct {
		name         string
		categoryID   int
		wantDisabled bool
	}{
		{name: "category not selected", wantDisabled: true},
		{name: "category selected", categoryID: 4},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			html := renderHTML(t, PointsListPage(PointsListData{
				CategoriaID: test.categoryID,
				Page:        1,
				Pages:       1,
			}))
			start := strings.Index(html, `<select id="point-list-subcategories"`)
			if start < 0 {
				t.Fatal("subcategory select is missing")
			}
			end := strings.Index(html[start:], ">")
			if end < 0 {
				t.Fatal("subcategory select tag is not closed")
			}
			disabled := strings.Contains(html[start:start+end], "disabled")
			if disabled != test.wantDisabled {
				t.Fatalf("subcategory disabled=%t, want %t", disabled, test.wantDisabled)
			}
			if !strings.Contains(html, `hx-get="/puntos/subcategorias"`) {
				t.Fatal("category selector does not load subcategories through HTMX")
			}
		})
	}
}

func TestPointFormRequiresMonthAndYear(t *testing.T) {
	html := renderHTML(t, PointFormPage(PointFormData{}))
	if !strings.Contains(html, `name="mes" required`) {
		t.Error("month field does not have the required attribute")
	}
	if !strings.Contains(html, `name="ano" min="1900" max="2200" required`) {
		t.Error("year field does not have the required attribute")
	}
}

func TestPointFormMapLoadsSaltaAndEcoregionOverlays(t *testing.T) {
	html := renderHTML(t, PointFormPage(PointFormData{}))
	for _, expected := range []string{
		`data: '/api/capas/salta'`,
		`data: '/api/capas/ecorregiones'`,
		`id: 'point-salta-outline'`,
		`'fill-opacity': 0.25`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("point form map is missing %q", expected)
		}
	}
}

func TestPointFormUsesDraggableMapLibreMarkerAndSyncsCoordinates(t *testing.T) {
	html := renderHTML(t, PointFormPage(PointFormData{}))
	for _, expected := range []string{
		`new maplibregl.Marker({color: '#047857', draggable: true})`,
		`marker.setLngLat(e.lngLat).addTo(map)`,
		`marker.on('dragend', updateInputsFromMarker)`,
		`marker.getLngLat()`,
		`latInput.value = coordinates.lat.toFixed(7)`,
		`lngInput.value = coordinates.lng.toFixed(7)`,
		`latInput.addEventListener('input', updateFromInputs)`,
		`lngInput.addEventListener('input', updateFromInputs)`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("point form marker synchronization is missing %q", expected)
		}
	}
}

func TestPointDetailLabelsDescriptionAndRendersFormattedSightingDate(t *testing.T) {
	html := renderHTML(t, PointDetailPage(PointDetailData{
		PointListItem: PointListItem{ID: 1},
		Descripcion:   "Descripción del punto",
		Avistamientos: []PointSighting{{Fecha: "10/12/2026", Descripcion: "Registro"}},
	}))
	if !strings.Contains(html, `<dt class="text-xs text-slate-500">Descripción</dt>`) ||
		!strings.Contains(html, "10/12/2026") {
		t.Fatalf("point detail does not render the description label and localized sighting date: %s", html)
	}
}

func TestMapPointPopupUsesLabeledOptionalMetadata(t *testing.T) {
	html := renderHTML(t, MapPage(MapPageData{}))
	for _, expected := range []string{
		`<strong>Ecorregión:</strong>`,
		`<strong>Descripción:</strong>`,
		`<strong>Altura:</strong>`,
		`<strong>Fuente:</strong>`,
		`<strong>Web:</strong>`,
		`properties.ecorregion_nombre || properties.ecorregion || properties.ecoregion || 'Sin especificar'`,
		`altitudeValue > 0`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("map popup is missing %q", expected)
		}
	}
}
