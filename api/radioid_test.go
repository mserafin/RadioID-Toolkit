package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWriteCSVLeavesExistingFileUnchangedWhenNoUsers(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "users.csv")
	const original = "existing output\n"
	if err := os.WriteFile(filename, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	if err := writeCSV(filename, nil); err == nil {
		t.Fatal("expected an error for an empty result")
	}

	got, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("output changed: got %q, want %q", got, original)
	}
}

func TestParseCountryFilter(t *testing.T) {
	countries, err := parseCountryFilter(" Canada, , United States, ")
	if err != nil {
		t.Fatalf("parseCountryFilter returned error: %v", err)
	}
	if want := []string{"Canada", "United States"}; !reflect.DeepEqual(countries, want) {
		t.Errorf("parseCountryFilter returned %q, want %q", countries, want)
	}
}

func TestParseCountryFilterIgnoresEmptyValues(t *testing.T) {
	countries, err := parseCountryFilter(" , ")
	if err != nil {
		t.Fatalf("parseCountryFilter returned error: %v", err)
	}
	if len(countries) != 0 {
		t.Errorf("parseCountryFilter returned %q, want no countries", countries)
	}
}

func TestParseCountryFilterRejectsNamesShorterThanThreeCharacters(t *testing.T) {
	if _, err := parseCountryFilter("Canada,UK"); err == nil {
		t.Fatal("parseCountryFilter accepted a country name shorter than 3 characters")
	}
}

func TestFetchUserPageSendsRepeatedCountryParameters(t *testing.T) {
	type query struct {
		countries []string
		page      string
	}
	queries := make(chan query, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		queries <- query{countries: values["country"], page: values.Get("page")}
		_, _ = w.Write([]byte(`{"page":1,"count":0,"results":[]}`))
	}))
	defer server.Close()

	countries, err := parseCountryFilter("Canada, United States")
	if err != nil {
		t.Fatal(err)
	}
	_, err = fetchUserPage(server.Client(), "", server.URL, "test", countries, "dmr", 1)
	if err != nil {
		t.Fatalf("fetchUserPage returned error: %v", err)
	}

	got := <-queries
	if want := []string{"Canada", "United States"}; !reflect.DeepEqual(got.countries, want) {
		t.Errorf("country query values = %q, want %q", got.countries, want)
	}
	if got.page != "1" {
		t.Errorf("page query value = %q, want %q", got.page, "1")
	}
}

func TestFetchUserPageOmitsEmptyCountryFilter(t *testing.T) {
	queries := make(chan []string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query()["country"]
		_, _ = w.Write([]byte(`{"page":1,"count":0,"results":[]}`))
	}))
	defer server.Close()

	_, err := fetchUserPage(server.Client(), "", server.URL, "test", nil, "dmr", 1)
	if err != nil {
		t.Fatalf("fetchUserPage returned error: %v", err)
	}
	if got := <-queries; len(got) != 0 {
		t.Errorf("country query values = %q, want none", got)
	}
}
