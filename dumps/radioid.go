package main

import (
	"encoding/csv"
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

const countryMatchThreshold = 85.0

var csvHeader = []string{
	"RADIO_ID",
	"CALLSIGN",
	"FIRST_NAME",
	"LAST_NAME",
	"CITY",
	"STATE",
	"COUNTRY",
}

type config struct {
	apiToken              string
	userAgent             string
	country               string
	outputFile            string
	apiType               string
	countryMatchThreshold float64
	serverURL             string
}

func main() {
	serverURL := flag.String("server-url", "https://radioid.net/static/", "Base URL for RadioID CSV dumps")
	userAgent := flag.String("user-agent", "radioid-export/1.0 (contact@example.com)", "User-Agent sent to RadioID")
	apiType := flag.String("api-type", "dmr", "RadioID dump type: dmr, nxdn, or cplus")
	country := flag.String("country", "Poland", "Optional country filter")
	matchThreshold := flag.Float64("country-match-threshold", countryMatchThreshold, "Minimum country match percentage (0-100)")
	outputFile := flag.String("output-file", "./user.csv", "CSV output path")
	flag.Parse()

	if flag.NArg() != 0 {
		log.Fatalf("unexpected arguments: %s", strings.Join(flag.Args(), " "))
	}
	if strings.TrimSpace(*userAgent) == "" {
		log.Fatal("-user-agent must not be empty")
	}
	if strings.TrimSpace(*outputFile) == "" {
		log.Fatal("-output-file is required")
	}
	if !(*matchThreshold >= 0 && *matchThreshold <= 100) {
		log.Fatal("-country-match-threshold must be between 0 and 100")
	}

	normalizedAPIType := strings.ToLower(strings.TrimSpace(*apiType))
	if normalizedAPIType != "dmr" && normalizedAPIType != "nxdn" && normalizedAPIType != "cplus" {
		log.Fatalf("invalid api-type %q; allowed values: dmr, nxdn, cplus", *apiType)
	}

	cfg := config{
		apiToken:              os.Getenv("RADIOID_API_TOKEN"),
		userAgent:             *userAgent,
		country:               strings.TrimSpace(*country),
		outputFile:            *outputFile,
		apiType:               normalizedAPIType,
		countryMatchThreshold: *matchThreshold,
		serverURL:             *serverURL,
	}
	if err := run(cfg); err != nil {
		log.Fatal(err)
	}
}

func run(cfg config) error {
	countries, err := parseCountries(cfg.country)
	if err != nil {
		return err
	}

	dumpName := map[string]string{
		"dmr":   "user.csv",
		"nxdn":  "nxdn.csv",
		"cplus": "cplus.csv",
	}[cfg.apiType]
	if dumpName == "" {
		return fmt.Errorf("unsupported api-type %q", cfg.apiType)
	}

	baseURL, err := url.Parse(cfg.serverURL)
	if err != nil || baseURL.Host == "" || (baseURL.Scheme != "https" && baseURL.Scheme != "http") ||
		baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return fmt.Errorf("invalid server-url %q: expected an http(s) URL without query or fragment", cfg.serverURL)
	}
	requestURL := strings.TrimRight(cfg.serverURL, "/") + "/" + dumpName
	request, err := http.NewRequest(http.MethodGet, requestURL, nil)
	if err != nil {
		return fmt.Errorf("creating RadioID request: %w", err)
	}
	request.Header.Set("User-Agent", cfg.userAgent)
	request.Header.Set("Accept", "text/csv")
	if cfg.apiToken != "" {
		request.Header.Set("X-API-Token", cfg.apiToken)
	}

	client := &http.Client{Timeout: 5 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("downloading %s from RadioID: %w", dumpName, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("RadioID returned status %s while downloading %s", response.Status, dumpName)
	}

	written, err := filterAndSaveCSV(response.Body, cfg.outputFile, countries, cfg.countryMatchThreshold)
	if err != nil {
		return err
	}
	log.Printf("Wrote %d records to %s", written, cfg.outputFile)
	return nil
}

func filterAndSaveCSV(source io.Reader, outputFile string, countries []string, matchThreshold float64) (int, error) {
	reader := csv.NewReader(source)
	header, err := reader.Read()
	if err != nil {
		if err == io.EOF {
			return 0, fmt.Errorf("downloaded CSV file is empty")
		}
		return 0, fmt.Errorf("cannot read CSV header: %w", err)
	}
	if len(header) != len(csvHeader) {
		return 0, fmt.Errorf("invalid CSV header: expected 7 columns, got %d", len(header))
	}
	for i, column := range csvHeader {
		if header[i] != column {
			return 0, fmt.Errorf("invalid CSV header at column %d: expected %q, got %q",
				i+1, column, header[i])
		}
	}
	reader.FieldsPerRecord = len(csvHeader)

	outputDir := filepath.Dir(outputFile)
	tempFile, err := os.CreateTemp(outputDir, "."+filepath.Base(outputFile)+".tmp-*")
	if err != nil {
		return 0, fmt.Errorf("creating temporary file next to %s: %w", outputFile, err)
	}
	tempPath := tempFile.Name()
	closed := false
	committed := false
	defer func() {
		if !closed {
			_ = tempFile.Close()
		}
		if !committed {
			if err := os.Remove(tempPath); err != nil && !os.IsNotExist(err) {
				log.Printf("could not remove temporary file %s: %v", tempPath, err)
			}
		}
	}()

	writer := csv.NewWriter(tempFile)
	if err := writer.Write(csvHeader); err != nil {
		return 0, fmt.Errorf("writing CSV header: %w", err)
	}

	written := 0
	recordNumber := 1
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		recordNumber++
		if err != nil {
			return 0, fmt.Errorf("invalid CSV record %d: %w", recordNumber, err)
		}
		if _, err := strconv.ParseInt(strings.TrimSpace(record[0]), 10, 64); err != nil {
			return 0, fmt.Errorf("invalid RADIO_ID in CSV record %d: %q", recordNumber, record[0])
		}
		if len(countries) > 0 && !countryMatchesAny(record[6], countries, matchThreshold) {
			continue
		}
		if err := writer.Write(record); err != nil {
			return 0, fmt.Errorf("writing CSV record %d: %w", recordNumber, err)
		}
		written++
	}

	if written == 0 {
		return 0, fmt.Errorf("no records to write%s",
			countryFilterDescription(countries))
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return 0, fmt.Errorf("writing temporary file: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		return 0, fmt.Errorf("syncing temporary file: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		closed = true
		return 0, fmt.Errorf("closing temporary file: %w", err)
	}
	closed = true

	if err := os.Rename(tempPath, outputFile); err != nil {
		return 0, fmt.Errorf("replacing %s: %w", outputFile, err)
	}
	committed = true
	return written, nil
}

func parseCountries(countryFilter string) ([]string, error) {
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

func countryFilterDescription(countries []string) string {
	if len(countries) == 0 {
		return ""
	}
	return fmt.Sprintf(" for countries %q", strings.Join(countries, ","))
}

func countryMatches(value, country string, matchThreshold float64) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	country = strings.ToLower(strings.TrimSpace(country))
	return jaroWinklerPercent(value, country) >= matchThreshold
}

func countryMatchesAny(value string, countries []string, matchThreshold float64) bool {
	for _, country := range countries {
		if countryMatches(value, country, matchThreshold) {
			return true
		}
	}
	return false
}

func jaroWinklerPercent(first, second string) float64 {
	firstRunes := []rune(first)
	secondRunes := []rune(second)
	if len(firstRunes) == 0 || len(secondRunes) == 0 {
		return 0
	}

	matchWindow := max(max(len(firstRunes), len(secondRunes))/2-1, 0)
	firstMatched := make([]bool, len(firstRunes))
	secondMatched := make([]bool, len(secondRunes))
	matches := 0
	for i, char := range firstRunes {
		start := max(0, i-matchWindow)
		end := min(len(secondRunes), i+matchWindow+1)
		for j := start; j < end; j++ {
			if !secondMatched[j] && char == secondRunes[j] {
				firstMatched[i] = true
				secondMatched[j] = true
				matches++
				break
			}
		}
	}
	if matches == 0 {
		return 0
	}

	transpositions := 0
	secondIndex := 0
	for i, matched := range firstMatched {
		if !matched {
			continue
		}
		for !secondMatched[secondIndex] {
			secondIndex++
		}
		if firstRunes[i] != secondRunes[secondIndex] {
			transpositions++
		}
		secondIndex++
	}
	transpositions /= 2

	matchCount := float64(matches)
	similarity := (matchCount/float64(len(firstRunes)) +
		matchCount/float64(len(secondRunes)) +
		(matchCount-float64(transpositions))/matchCount) / 3

	prefixLength := 0
	for i := 0; i < min(4, min(len(firstRunes), len(secondRunes))); i++ {
		if firstRunes[i] != secondRunes[i] {
			break
		}
		prefixLength++
	}
	if similarity > 0.7 {
		similarity += float64(prefixLength) * 0.1 * (1 - similarity)
	}
	return similarity * 100
}
