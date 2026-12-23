package model

import "time"

// ProjectDNSConfig stores project-scoped DNS provider credentials (e.g. Cloudflare API token).
type ProjectDNSConfig struct {
	ProjectId string    `db:"project_id"`
	Provider  string    `db:"provider"`
	ApiToken  string    `db:"api_token" json:"-"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

// ProjectDNSZone records a Cloudflare Zone enabled for DNS management in a project.
type ProjectDNSZone struct {
	ProjectId string
	ZoneId    string
	ZoneName  string
	CreatedAt time.Time
}
