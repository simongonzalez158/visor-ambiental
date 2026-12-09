package handlers

import (
	"reflect"
	"testing"
)

func TestParseIDFiltersAcceptsRepeatedAndCommaSeparatedValues(t *testing.T) {
	got, err := parseIDFilters([]string{"1,2", "2", " 3 "})
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("parseIDFilters() = %v, want %v", got, want)
	}
}

func TestParseIDFiltersRejectsNonPositiveOrInvalidValues(t *testing.T) {
	for _, value := range []string{"abc", "0", "-2"} {
		if _, err := parseIDFilters([]string{value}); err == nil {
			t.Errorf("parseIDFilters(%q) succeeded, want an error", value)
		}
	}
}
