package main

import (
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/convert"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/nbp"
)

// nbpBaseURL is where the rates are asked for; tests point it at a server.
// Empty means NBP's own address.
var nbpBaseURL string

// nbpLookup is the rate lookup of the commands: the last table A of NBP up to
// the day.
func nbpLookup(currency, date string) (convert.Rate, error) {
	client := nbp.Client{BaseURL: nbpBaseURL, UserAgent: userAgent()}

	rate, err := client.Rate(currency, date)
	if err != nil {
		return convert.Rate{}, err
	}

	return convert.Rate{Mid: rate.Mid, Table: rate.Table, Date: rate.Date}, nil
}
