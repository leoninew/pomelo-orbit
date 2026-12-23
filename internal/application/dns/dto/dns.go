package dnsdto

type Zone struct {
	Id        string
	Name      string
	Status    string
	AccountId string
}

type ManagedDomain struct {
	Id        string
	Name      string
	Status    string
	AccountId string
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
