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
