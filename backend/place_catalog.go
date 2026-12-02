package main

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed data/countries.json data/ve-places.json
var placeFiles embed.FS

var countrySet map[string]struct{}
var vePlaces map[string]map[string]map[string][]string

func init() {
	raw, err := placeFiles.ReadFile("data/countries.json")
	if err != nil {
		panic(err)
	}
	var names []string
	if err = json.Unmarshal(raw, &names); err != nil {
		panic(err)
	}
	countrySet = make(map[string]struct{}, len(names))
	for _, name := range names {
		countrySet[name] = struct{}{}
	}
	raw, err = placeFiles.ReadFile("data/ve-places.json")
	if err != nil {
		panic(err)
	}
	if err = json.Unmarshal(raw, &vePlaces); err != nil {
		panic(err)
	}
}

type accountPlace struct {
	Nationality  string
	Country      string
	State        string
	City         string
	Municipality string
	Parish       string
}

func cleanPlace(in accountPlace) (accountPlace, bool) {
	out := accountPlace{
		Nationality:  strings.TrimSpace(in.Nationality),
		Country:      strings.TrimSpace(in.Country),
		State:        strings.TrimSpace(in.State),
		City:         strings.TrimSpace(in.City),
		Municipality: strings.TrimSpace(in.Municipality),
		Parish:       strings.TrimSpace(in.Parish),
	}
	for _, value := range []string{out.Nationality, out.Country, out.State, out.City, out.Municipality, out.Parish} {
		if len(value) > 80 {
			return accountPlace{}, false
		}
	}
	if out.Nationality != "" {
		if _, ok := countrySet[out.Nationality]; !ok {
			return accountPlace{}, false
		}
	}
	if out.Country != "" {
		if _, ok := countrySet[out.Country]; !ok {
			return accountPlace{}, false
		}
	}
	if out.Country != "Venezuela" {
		out.State, out.City, out.Municipality, out.Parish = "", "", "", ""
		return out, true
	}
	if out.State == "" {
		if out.City != "" || out.Municipality != "" || out.Parish != "" {
			return accountPlace{}, false
		}
		return out, true
	}
	cities, ok := vePlaces[out.State]
	if !ok {
		return accountPlace{}, false
	}
	if out.City == "" {
		if out.Municipality != "" || out.Parish != "" {
			return accountPlace{}, false
		}
		return out, true
	}
	muns, ok := cities[out.City]
	if !ok {
		return accountPlace{}, false
	}
	if out.Municipality == "" {
		if out.Parish != "" {
			return accountPlace{}, false
		}
		return out, true
	}
	parishes, ok := muns[out.Municipality]
	if !ok {
		return accountPlace{}, false
	}
	if out.Parish == "" {
		return out, true
	}
	for _, parish := range parishes {
		if parish == out.Parish {
			return out, true
		}
	}
	return accountPlace{}, false
}

func placeBSON(place accountPlace) map[string]string {
	return map[string]string{
		"nationality":  place.Nationality,
		"country":      place.Country,
		"state":        place.State,
		"city":         place.City,
		"municipality": place.Municipality,
		"parish":       place.Parish,
	}
}
