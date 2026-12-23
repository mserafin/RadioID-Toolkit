package main

import (
	"reflect"
	"testing"
)

func TestCountryMatchesAt85Percent(t *testing.T) {
	tests := []struct {
		value   string
		country string
		want    bool
	}{
		{value: "Poland", country: "polend", want: true},
		{value: " Poland ", country: "poland", want: true},
		{value: "Poland", country: "Germany", want: false},
	}

	for _, test := range tests {
		if got := countryMatches(test.value, test.country, countryMatchThreshold); got != test.want {
			t.Errorf("countryMatches(%q, %q) = %t, want %t",
				test.value, test.country, got, test.want)
		}
	}
}

func TestCountryMatchThresholdCanBeConfigured(t *testing.T) {
	if countryMatches("Poland", "polend", 95) {
		t.Fatal("country match should fail when threshold exceeds the similarity score")
	}
}

func TestParseCountries(t *testing.T) {
	countries, err := parseCountries(" Poland, ,Germany,, ")
	if err != nil {
		t.Fatalf("parseCountries returned error: %v", err)
	}
	if want := []string{"Poland", "Germany"}; !reflect.DeepEqual(countries, want) {
		t.Errorf("parseCountries returned %q, want %q", countries, want)
	}
}

func TestParseCountriesIgnoresEmptyValues(t *testing.T) {
	countries, err := parseCountries(" , , ")
	if err != nil {
		t.Fatalf("parseCountries returned error: %v", err)
	}
	if len(countries) != 0 {
		t.Errorf("parseCountries returned %q, want no countries", countries)
	}
}

func TestParseCountriesRejectsNamesShorterThanThreeCharacters(t *testing.T) {
	if _, err := parseCountries("Poland,UK"); err == nil {
		t.Fatal("parseCountries accepted a country name shorter than 3 characters")
	}
}

func TestCountryMatchesAny(t *testing.T) {
	countries := []string{"Poland", "Germany"}
	if !countryMatchesAny("Germany", countries, countryMatchThreshold) {
		t.Fatal("country should match when it matches one of the filter values")
	}
	if countryMatchesAny("France", countries, countryMatchThreshold) {
		t.Fatal("country should not match when it matches none of the filter values")
	}
}
