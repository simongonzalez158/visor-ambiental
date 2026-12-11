package templates

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestMapPageSessionActions(t *testing.T) {
	tests := []struct {
		name        string
		user        *MapUser
		wantActions bool
	}{
		{name: "visitor", wantActions: false},
		{name: "authenticated", user: &MapUser{ID: "user-id"}, wantActions: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := MapPage(MapPageData{User: test.user}).Render(context.Background(), &rendered); err != nil {
				t.Fatal(err)
			}

			html := rendered.String()
			hasNewPoint := strings.Contains(html, `href="/puntos/nuevo"`)
			hasMyPoints := strings.Contains(html, `id="my-points-toggle"`)
			if hasNewPoint != test.wantActions || hasMyPoints != test.wantActions {
				t.Fatalf("session actions: new point=%t, my points=%t; want %t", hasNewPoint, hasMyPoints, test.wantActions)
			}
		})
	}
}

func TestLayoutShowsPointManagementOnlyForSignedInUsers(t *testing.T) {
	tests := []struct {
		name        string
		nav         NavData
		wantVisible bool
	}{
		{name: "visitor", wantVisible: false},
		{name: "signed in user", nav: NavData{SignedIn: true, Name: "Ana"}, wantVisible: true},
		{name: "administrator", nav: NavData{SignedIn: true, Administrator: true, Name: "Admin"}, wantVisible: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := Layout(test.nav, "Test", DatabaseStatus(true)).Render(context.Background(), &rendered); err != nil {
				t.Fatal(err)
			}
			visible := strings.Contains(rendered.String(), `href="/puntos">Gestión de Puntos</a>`)
			if visible != test.wantVisible {
				t.Fatalf("point management navigation visible=%t, want %t", visible, test.wantVisible)
			}
		})
	}
}
