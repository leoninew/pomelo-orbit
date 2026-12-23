package dnsdto

import "time"

type ConfigStatus struct {
	Provider         string
	Configured       bool
	GatewayUsesDNS01 bool
	UpdatedAt        time.Time
	ApiToken         string
}

type Zone struct {
	Id        string
	Name      string
	Status    string
	AccountId string
	UpdatedAt time.Time
}

type ManagedDomain struct {
	Id        string
	Name      string
	Status    string
	AccountId string
	UpdatedAt time.Time
	Enabled   bool
	Available bool
}

type Record struct {
	Id        string
	Name      string
	Type      string
	Content   string
	TTL       int
	Proxied   bool
	Proxiable bool
}

type CreateRecordInput struct {
	Name string
	Type string
	UpdateRecordInput
}

type UpdateRecordInput struct {
	Content string
	TTL     int
	Proxied bool
}
