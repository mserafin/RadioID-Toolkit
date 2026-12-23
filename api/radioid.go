package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type RadioIDResponse struct {
	Page    int       `json:"page"`
	Pages   int       `json:"pages"`
	Count   int       `json:"count"`
	Results []DMRUser `json:"results"`
}

type DMRUser struct {
	RadioID   int    `json:"radio_id"`
	Callsign  string `json:"callsign"`
	FirstName string `json:"fname"`
	LastName  string `json:"surname"`
	City      string `json:"city"`
	State     string `json:"state"`
	Country   string `json:"country"`
}

type config struct {
	apiToken   string
	serverURL  string
	userAgent  string
	country    string
	outputFile string
	apiType    string
}

func main() {
	serverURL := flag.String("server-url", "https://radioid.net/api/", "Base URL for RadioID user API")
	userAgent := flag.String("user-agent", "radioid-export/1.0 (contact@example.com)", "User-Agent sent to RadioID")
	country := flag.String("country", "Poland", "Country to query")
	outputFile := flag.String("output-file", "users.csv", "CSV output path")
	apiType := flag.String("api-type", "dmr", "RadioID user API type: dmr, nxdn, or cplus")
	flag.Parse()

	if flag.NArg() != 0 {
		log.Fatalf("unexpected arguments: %s", strings.Join(flag.Args(), " "))
	}
	if strings.TrimSpace(*userAgent) == "" || strings.TrimSpace(*outputFile) == "" {
		log.Fatal("user-agent and output-file must not be empty")
	}
	*apiType = strings.ToLower(strings.TrimSpace(*apiType))
	if *apiType != "dmr" && *apiType != "nxdn" && *apiType != "cplus" {
		log.Fatalf("invalid api-type %q; allowed values: dmr, nxdn, cplus", *apiType)
	}

	cfg := config{
		apiToken:   os.Getenv("RADIOID_API_TOKEN"),
		serverURL:  *serverURL,
		userAgent:  *userAgent,
		country:    strings.TrimSpace(*country),
		outputFile: *outputFile,
		apiType:    *apiType,
	}
	if err := run(cfg); err != nil {
		log.Fatal(err)
	}
}

func run(cfg config) error {
	client := &http.Client{Timeout: 10 * time.Second}
	users, count, err := fetchAllUsers(client, cfg.apiToken, cfg.serverURL, cfg.userAgent, cfg.country, cfg.apiType)
	if err != nil {
		return err
	}
	if len(users) == 0 {
		return fmt.Errorf("no records to write; leaving %s unchanged", cfg.outputFile)
	}

	if err := writeCSV(cfg.outputFile, users); err != nil {
		return err
	}

	fmt.Printf("Wrote %d of %d records to %s\n", len(users), count, cfg.outputFile)
	return nil
}

func fetchAllUsers(client *http.Client, token, serverURL, userAgent, country, apiType string) ([]DMRUser, int, error) {
	countries, err := parseCountryFilter(country)
	if err != nil {
		return nil, 0, err
	}

	var users []DMRUser
	page := 1
	count := 0

	for {
		data, err := fetchUserPage(client, token, serverURL, userAgent, countries, apiType, page)
		if err != nil {
			return nil, 0, err
		}
		if data.Page != page {
			return nil, 0, fmt.Errorf("RadioID returned page %d instead of requested page %d", data.Page, page)
		}
		if data.Count < 0 {
			return nil, 0, fmt.Errorf("RadioID returned an invalid count: %d", data.Count)
		}

		count = data.Count
		users = append(users, data.Results...)
		if len(users) >= count {
			return users, count, nil
		}
		if len(data.Results) == 0 {
			return nil, 0, fmt.Errorf("RadioID returned an empty page %d before all records were fetched (%d of %d)",
				page, len(users), count)
		}
		page = data.Page + 1
	}
}

func parseCountryFilter(countryFilter string) ([]string, error) {
	var countries []string
	for _, country := range strings.Split(countryFilter, ",") {
		country = strings.TrimSpace(country)
		if country == "" {
			continue
		}
		if len([]rune(country)) < 3 {
			return nil, fmt.Errorf("country name %q must be at least 3 characters", country)
		}
		countries = append(countries, country)
	}
	return countries, nil
}

func fetchUserPage(client *http.Client, token, serverURL, userAgent string, countries []string, apiType string, page int) (RadioIDResponse, error) {
	params := url.Values{}
	for _, country := range countries {
		params.Add("country", country)
	}
	params.Set("page", strconv.Itoa(page))

	endpoints := map[string]string{
		"dmr":   "dmr/user/",
		"nxdn":  "nxdn/user/",
		"cplus": "users/cplus",
	}
	endpoint, ok := endpoints[apiType]
	if !ok {
		return RadioIDResponse{}, fmt.Errorf("unsupported api-type %q", apiType)
	}
	fullURL, err := buildRequestURL(serverURL, endpoint, params)
	if err != nil {
		return RadioIDResponse{}, err
	}
	req, err := http.NewRequest(http.MethodGet, fullURL, nil)
	if err != nil {
		return RadioIDResponse{}, fmt.Errorf("creating RadioID request: %w", err)
	}

	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("X-API-Token", token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return RadioIDResponse{}, fmt.Errorf("request to RadioID (page %d): %w", page, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return RadioIDResponse{}, fmt.Errorf("reading RadioID response (page %d): %w", page, err)
	}
	if resp.StatusCode != http.StatusOK {
		return RadioIDResponse{}, fmt.Errorf("RadioID returned status %s for page %d: %s",
			resp.Status, page, responseExcerpt(body))
	}

	var data RadioIDResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return RadioIDResponse{}, fmt.Errorf("could not decode RadioID response as JSON (Content-Type: %q, page %d): %w; body: %s",
			resp.Header.Get("Content-Type"), page, err, responseExcerpt(body))
	}
	return data, nil
}

func buildRequestURL(serverURL, endpoint string, params url.Values) (string, error) {
	baseURL, err := url.Parse(serverURL)
	if err != nil || baseURL.Host == "" || (baseURL.Scheme != "https" && baseURL.Scheme != "http") ||
		baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return "", fmt.Errorf("invalid server-url %q: expected an http(s) URL without query or fragment", serverURL)
	}
	baseURL.Path = strings.TrimRight(baseURL.Path, "/") + "/" + strings.TrimLeft(endpoint, "/")
	baseURL.RawPath = ""
	baseURL.RawQuery = params.Encode()
	return baseURL.String(), nil
}

func writeCSV(filename string, users []DMRUser) (err error) {
	if len(users) == 0 {
		return fmt.Errorf("no records to write; leaving %s unchanged", filename)
	}
	file, err := os.CreateTemp(filepath.Dir(filename), "."+filepath.Base(filename)+".tmp-*")
	if err != nil {
		return fmt.Errorf("creating temporary file next to %s: %w", filename, err)
	}
	tempPath := file.Name()
	closed := false
	committed := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
		if !committed {
			if removeErr := os.Remove(tempPath); removeErr != nil && !os.IsNotExist(removeErr) {
				log.Printf("could not remove temporary file %s: %v", tempPath, removeErr)
			}
		}
	}()

	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"RADIO_ID", "CALLSIGN", "FIRST_NAME", "LAST_NAME", "CITY", "STATE", "COUNTRY"}); err != nil {
		return fmt.Errorf("writing CSV header: %w", err)
	}
	for _, user := range users {
		record := []string{
			fmt.Sprintf("%d", user.RadioID),
			user.Callsign,
			user.FirstName,
			user.LastName,
			user.City,
			user.State,
			user.Country,
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("writing CSV data: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("writing temporary file: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("syncing temporary file: %w", err)
	}
	if err := file.Close(); err != nil {
		closed = true
		return fmt.Errorf("closing temporary file: %w", err)
	}
	closed = true
	if err := os.Rename(tempPath, filename); err != nil {
		return fmt.Errorf("replacing %s: %w", filename, err)
	}
	committed = true
	return nil
}

func responseExcerpt(body []byte) string {
	excerpt := strings.TrimSpace(string(body))
	if len(excerpt) > 200 {
		excerpt = excerpt[:200] + "..."
	}
	return fmt.Sprintf("%q", excerpt)
}
