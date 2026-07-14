package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// This file pulls REAL business data from OpenStreetMap via the Overpass API.
// Free, no API key. Data completeness varies by city — big cities (Dubai,
// Doha, Riyadh) return plenty; smaller towns less so. A business with no
// website tagged in OSM is treated as a "no website" lead (verify before
// pitching — OSM simply may not have recorded a site that exists).

// Overpass has several public mirrors; the main one is often overloaded (504).
// We try them in order until one answers.
var overpassEndpoints = []string{
	"https://overpass.kumi.systems/api/interpreter",
	"https://maps.mail.ru/osm/tools/overpass/api/interpreter",
	"https://overpass-api.de/api/interpreter",
	"https://overpass.private.coffee/api/interpreter",
}

type overpassResp struct {
	Elements []struct {
		Type string            `json:"type"`
		Tags map[string]string `json:"tags"`
	} `json:"elements"`
}

// overpassQuery POSTs the query to each mirror in turn, returning the first
// successful JSON body. Returns the last error if all mirrors fail.
func overpassQuery(q string) ([]byte, error) {
	client := &http.Client{Timeout: 50 * time.Second}
	var lastErr error
	for _, endpoint := range overpassEndpoints {
		req, err := http.NewRequest(http.MethodPost, endpoint,
			strings.NewReader(url.Values{"data": {q}}.Encode()))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		// Overpass requires a descriptive User-Agent; anonymous requests get 406.
		req.Header.Set("User-Agent", "gulf-leads/1.0 (local lead-research tool)")

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return body, nil
		}
		lastErr = fmt.Errorf("mirror %s returned %d", endpoint, resp.StatusCode)
	}
	return nil, fmt.Errorf("all OpenStreetMap mirrors busy — try again in a moment (%v)", lastErr)
}

func osmFilterForCategory(cat string) string {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "hotel":
		return `["tourism"="hotel"]`
	case "cafe":
		return `["amenity"="cafe"]`
	case "restaurant":
		return `["amenity"="restaurant"]`
	default: // "Other" → cast a wider net over food/hospitality
		return `["amenity"~"restaurant|cafe|fast_food"]`
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// importFromOSM queries Overpass for businesses of the given category in the
// given city and returns them as Leads (Country is filled in by the caller).
func importFromOSM(city, category string, limit int) ([]Lead, error) {
	if strings.TrimSpace(city) == "" {
		return nil, fmt.Errorf("city is required")
	}
	filter := osmFilterForCategory(category)

	// Match the city as an OSM area by either its default name or English name.
	q := fmt.Sprintf(`[out:json][timeout:25];
(area["name:en"="%s"]; area["name"="%s"];)->.a;
(
  node%s(area.a);
  way%s(area.a);
);
out center %d;`, city, city, filter, filter, limit)

	body, err := overpassQuery(q)
	if err != nil {
		return nil, err
	}

	var or overpassResp
	if err := json.Unmarshal(body, &or); err != nil {
		return nil, fmt.Errorf("bad response from OpenStreetMap: %w", err)
	}

	var leads []Lead
	seen := map[string]bool{}
	for _, e := range or.Elements {
		t := e.Tags
		name := firstNonEmpty(t["name:en"], t["name"])
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true

		phone := firstNonEmpty(t["phone"], t["contact:phone"], t["contact:mobile"])
		website := firstNonEmpty(t["website"], t["contact:website"], t["url"])
		insta := t["contact:instagram"]
		if insta != "" && !strings.HasPrefix(insta, "@") && !strings.Contains(insta, "http") {
			insta = "@" + insta
		}

		lead := Lead{
			Name:       name,
			Category:   category,
			City:       city,
			Phone:      phone,
			Instagram:  insta,
			HasWebsite: website != "",
		}
		if website == "" {
			lead.SiteNote = "no website in OSM"
		}
		leads = append(leads, lead)
	}
	return leads, nil
}
