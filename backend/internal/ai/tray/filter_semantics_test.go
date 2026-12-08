package tray

import (
	"reflect"
	"testing"

	"mote/backend/internal/ai/spi"
)

func TestParseTabFilterMigratesLegacyHealthValues(t *testing.T) {
	f := parseTabFilter(`{"healthFilters":["Reauth","abnormal","healthy"],"health":"reauth"}`)
	if want := []string{"abnormal", "healthy"}; !reflect.DeepEqual(f.HealthFilters, want) {
		t.Fatalf("healthFilters = %v, want %v", f.HealthFilters, want)
	}
	if f.Health != "abnormal" {
		t.Fatalf("health = %q, want abnormal", f.Health)
	}
}

func TestFilterTagsAndHealthUseAnyOfSemantics(t *testing.T) {
	accs := []spi.AccountProjection{
		{ID: "a", Health: "healthy", Tags: []string{"vip"}},
		{ID: "b", Health: "abnormal", Tags: []string{"trial"}},
		{ID: "c", Health: "healthy", Tags: []string{"other"}},
	}
	got := filterAndSortProjections(accs, parseTabFilter(`{"tagFilters":["vip","trial"]}`), "", false)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("tag any-of filter returned %+v", got)
	}
	got = filterAndSortProjections(accs, parseTabFilter(`{"healthFilters":["abnormal"]}`), "", false)
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("health filter returned %+v", got)
	}
}
