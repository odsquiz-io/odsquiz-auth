package models

import "time"

// MetricsFilter narrows the account metrics; From and To are midnights in America/Sao_Paulo, To inclusive.
type MetricsFilter struct {
	From     *time.Time `json:"from"`
	To       *time.Time `json:"to"`
	State    string     `json:"state"`
	City     string     `json:"city"`
	Interval string     `json:"interval"`
}

type MetricsOverview struct {
	Total     int64 `json:"total"`
	Active    int64 `json:"active"`
	Suspended int64 `json:"suspended"`
	Admins    int64 `json:"admins"`
	New       int64 `json:"new"`
}

type MetricsPoint struct {
	Date  string `json:"date"`
	Value int64  `json:"value"`
}

type MetricsPlace struct {
	State string `json:"state"`
	City  string `json:"city"`
	Count int64  `json:"count"`
}
