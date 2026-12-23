package model

import "time"

// ProjectDNSZone records a Cloudflare Zone enabled for DNS management in a project.
type ProjectDNSZone struct {
	ProjectId string
	ZoneId    string
	ZoneName  string
	CreatedAt time.Time
}
