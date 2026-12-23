package dnssvc

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnsport "github.com/leoninew/pomelo-orbit/internal/application/dns/port"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	providerCloudflare = "cloudflare"
	maxAPITokenLen     = 4096
)

var resourceIdPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Service struct {
	project  dnsport.ProjectReader
	gateway  dnsport.GatewayReader
	configs  dnsport.ConfigStore
	zones    dnsport.ZoneStore
	provider dnsport.Provider
}

func New(project dnsport.ProjectReader, gateway dnsport.GatewayReader, configs dnsport.ConfigStore, zones dnsport.ZoneStore, provider dnsport.Provider) Service {
	return Service{project: project, gateway: gateway, configs: configs, zones: zones, provider: provider}
}

func (s Service) ensureReady() error {
	if s.project == nil || s.gateway == nil || s.configs == nil || s.zones == nil || s.provider == nil {
		return apperror.New(apperror.KindInternal, "DNS service dependencies are not configured")
	}
	return nil
}

func (s Service) tokenForUser(ctx context.Context, userId, projectId string) (string, error) {
	if err := s.ensureReady(); err != nil {
		return "", err
	}
	if err := projectaccess.EnsureMember(ctx, s.project, projectId, userId); err != nil {
		return "", err
	}
	cfg, err := s.configs.DNSConfigByProject(ctx, projectId)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load project DNS configuration", err)
	}
	token := strings.TrimSpace(cfg.ApiToken)
	if errors.Is(err, repository.ErrNotFound) || token == "" {
		return "", apperror.NewWithCode(apperror.KindValidation, "dns_not_configured", "Configure a Cloudflare DNS API token in Domain Management first")
	}
	return token, nil
}

func (s Service) gatewayUsesDNS01(ctx context.Context, projectId string) (bool, error) {
	cfg, err := s.gateway.GatewayConfigByProject(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return false, nil
		}
		return false, apperror.Wrap(apperror.KindInternal, "Failed to load gateway configuration", err)
	}
	return cfg.AcmeProfile == "dns" || cfg.AcmeProfile == "http-dns", nil
}

func (s Service) GetConfig(ctx context.Context, userId, projectId string) (dnsdto.ConfigStatus, error) {
	if err := s.ensureReady(); err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	projectId = strings.TrimSpace(projectId)
	if err := projectaccess.EnsureMember(ctx, s.project, projectId, userId); err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	cfg, err := s.configs.DNSConfigByProject(ctx, projectId)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return dnsdto.ConfigStatus{}, apperror.Wrap(apperror.KindInternal, "Failed to load project DNS configuration", err)
	}
	usesDNS01, err := s.gatewayUsesDNS01(ctx, projectId)
	if err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	provider := providerCloudflare
	configured := false
	apiToken := ""
	var updatedAt time.Time
	if err == nil {
		if cfg.Provider != "" {
			provider = cfg.Provider
		}
		apiToken = strings.TrimSpace(cfg.ApiToken)
		configured = apiToken != ""
		updatedAt = cfg.UpdatedAt
	}
	return dnsdto.ConfigStatus{
		Provider:         provider,
		Configured:       configured,
		GatewayUsesDNS01: usesDNS01,
		UpdatedAt:        updatedAt,
		ApiToken:         apiToken,
	}, nil
}

func (s Service) UpdateToken(ctx context.Context, userId, projectId, rawToken string) (dnsdto.ConfigStatus, error) {
	if err := s.ensureReady(); err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	projectId = strings.TrimSpace(projectId)
	if err := projectaccess.EnsureMember(ctx, s.project, projectId, userId); err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	token := strings.TrimSpace(rawToken)
	if token == "" {
		return dnsdto.ConfigStatus{}, apperror.New(apperror.KindValidation, "api_token is required")
	}
	if len(token) > maxAPITokenLen || strings.ContainsAny(token, "\r\n") {
		return dnsdto.ConfigStatus{}, apperror.New(apperror.KindValidation, "api_token is invalid")
	}
	if err := s.configs.UpsertDNSConfig(ctx, model.ProjectDNSConfig{
		ProjectId: projectId,
		Provider:  providerCloudflare,
		ApiToken:  token,
	}); err != nil {
		return dnsdto.ConfigStatus{}, apperror.Wrap(apperror.KindInternal, "Failed to save project DNS configuration", err)
	}
	return s.GetConfig(ctx, userId, projectId)
}

func (s Service) ClearToken(ctx context.Context, userId, projectId string) (dnsdto.ConfigStatus, error) {
	if err := s.ensureReady(); err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	projectId = strings.TrimSpace(projectId)
	if err := projectaccess.EnsureMember(ctx, s.project, projectId, userId); err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	usesDNS01, err := s.gatewayUsesDNS01(ctx, projectId)
	if err != nil {
		return dnsdto.ConfigStatus{}, err
	}
	if usesDNS01 {
		return dnsdto.ConfigStatus{}, apperror.NewWithCode(apperror.KindConflict, "dns_token_in_use_by_gateway", "Gateway ACME profile currently uses DNS-01; switch the Gateway ACME profile before clearing the Cloudflare DNS API token")
	}
	if err := s.configs.DeleteDNSConfig(ctx, projectId); err != nil {
		return dnsdto.ConfigStatus{}, apperror.Wrap(apperror.KindInternal, "Failed to clear project DNS configuration", err)
	}
	return dnsdto.ConfigStatus{
		Provider:         providerCloudflare,
		Configured:       false,
		GatewayUsesDNS01: false,
	}, nil
}

func (s Service) ensureEnabledZone(ctx context.Context, projectId, zoneId string) error {
	enabled, err := s.zones.HasEnabledZone(ctx, projectId, zoneId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check enabled DNS zones", err)
	}
	if !enabled {
		return apperror.NewWithCode(apperror.KindValidation, "dns_zone_not_enabled", "This DNS zone is not enabled for the current project; enable it in Domain Management first")
	}
	return nil
}

func (s Service) ListZones(ctx context.Context, userId, projectId string) ([]dnsdto.Zone, error) {
	projectId = strings.TrimSpace(projectId)
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return nil, err
	}
	stored, err := s.zones.ListEnabledZones(ctx, projectId)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load enabled DNS zones", err)
	}
	if len(stored) == 0 {
		return []dnsdto.Zone{}, nil
	}
	enabledSet := make(map[string]struct{}, len(stored))
	for _, item := range stored {
		enabledSet[item.ZoneId] = struct{}{}
	}
	available, err := s.provider.ListZones(ctx, token)
	if err != nil {
		return nil, err
	}
	zones := make([]dnsdto.Zone, 0, len(stored))
	for _, zone := range available {
		if _, ok := enabledSet[zone.Id]; ok {
			zones = append(zones, zone)
		}
	}
	return zones, nil
}

func (s Service) ListManagedDomains(ctx context.Context, userId, projectId string) ([]dnsdto.ManagedDomain, error) {
	projectId = strings.TrimSpace(projectId)
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return nil, err
	}
	available, err := s.provider.ListZones(ctx, token)
	if err != nil {
		return nil, err
	}
	stored, err := s.zones.ListEnabledZones(ctx, projectId)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load enabled DNS zones", err)
	}
	enabledSet := make(map[string]struct{}, len(stored))
	for _, item := range stored {
		enabledSet[item.ZoneId] = struct{}{}
	}
	seenAvailable := make(map[string]struct{}, len(available))
	domains := make([]dnsdto.ManagedDomain, 0, len(available)+len(stored))
	for _, zone := range available {
		seenAvailable[zone.Id] = struct{}{}
		_, enabled := enabledSet[zone.Id]
		domains = append(domains, dnsdto.ManagedDomain{
			Id:        zone.Id,
			Name:      zone.Name,
			Status:    zone.Status,
			AccountId: zone.AccountId,
			UpdatedAt: zone.UpdatedAt,
			Enabled:   enabled,
			Available: true,
		})
	}
	for _, item := range stored {
		if _, ok := seenAvailable[item.ZoneId]; ok {
			continue
		}
		domains = append(domains, dnsdto.ManagedDomain{
			Id:        item.ZoneId,
			Name:      item.ZoneName,
			Enabled:   true,
			Available: false,
		})
	}
	slices.SortFunc(domains, func(a, b dnsdto.ManagedDomain) int {
		if a.Available != b.Available {
			if a.Available {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.Id, b.Id)
	})
	return domains, nil
}

func (s Service) SetDomainEnabled(ctx context.Context, userId, projectId, zoneId string, enabled bool) (dnsdto.ManagedDomain, error) {
	if err := s.ensureReady(); err != nil {
		return dnsdto.ManagedDomain{}, err
	}
	projectId = strings.TrimSpace(projectId)
	zoneId = strings.TrimSpace(zoneId)
	if !enabled {
		if err := projectaccess.EnsureMember(ctx, s.project, projectId, userId); err != nil {
			return dnsdto.ManagedDomain{}, err
		}
		if !resourceIdPattern.MatchString(zoneId) {
			return dnsdto.ManagedDomain{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone Id")
		}
		if err := s.zones.DisableZone(ctx, projectId, zoneId); err != nil {
			return dnsdto.ManagedDomain{}, apperror.Wrap(apperror.KindInternal, "Failed to disable DNS zone", err)
		}
		return dnsdto.ManagedDomain{
			Id:        zoneId,
			Enabled:   false,
			Available: false,
		}, nil
	}
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return dnsdto.ManagedDomain{}, err
	}
	if !resourceIdPattern.MatchString(zoneId) {
		return dnsdto.ManagedDomain{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone Id")
	}
	zone, err := s.provider.Zone(ctx, token, zoneId)
	if err != nil {
		return dnsdto.ManagedDomain{}, err
	}
	if err := s.zones.EnableZone(ctx, projectId, zone.Id, zone.Name); err != nil {
		return dnsdto.ManagedDomain{}, apperror.Wrap(apperror.KindInternal, "Failed to enable DNS zone", err)
	}
	return dnsdto.ManagedDomain{
		Id:        zone.Id,
		Name:      zone.Name,
		Status:    zone.Status,
		AccountId: zone.AccountId,
		UpdatedAt: zone.UpdatedAt,
		Enabled:   true,
		Available: true,
	}, nil
}

func (s Service) ListRecords(ctx context.Context, userId, projectId, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	projectId = strings.TrimSpace(projectId)
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return repository.Page[dnsdto.Record]{}, err
	}
	zoneId = strings.TrimSpace(zoneId)
	if !resourceIdPattern.MatchString(zoneId) {
		return repository.Page[dnsdto.Record]{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone Id")
	}
	if err := s.ensureEnabledZone(ctx, projectId, zoneId); err != nil {
		return repository.Page[dnsdto.Record]{}, err
	}
	normalizedTypes, err := normalizeRecordTypes(recordTypes)
	if err != nil {
		return repository.Page[dnsdto.Record]{}, err
	}
	if page < 1 || perPage < 1 || perPage > 100 {
		return repository.Page[dnsdto.Record]{}, apperror.New(apperror.KindValidation, "page must be positive and per_page must be between 1 and 100")
	}
	return s.provider.ListRecords(ctx, token, zoneId, normalizedTypes, strings.TrimSpace(search), page, perPage)
}

func (s Service) UpdateRecord(ctx context.Context, userId, projectId, zoneId, recordId string, input dnsdto.UpdateRecordInput) (dnsdto.Record, error) {
	projectId = strings.TrimSpace(projectId)
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return dnsdto.Record{}, err
	}
	zoneId = strings.TrimSpace(zoneId)
	recordId = strings.TrimSpace(recordId)
	if !resourceIdPattern.MatchString(zoneId) || !resourceIdPattern.MatchString(recordId) {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone or record Id")
	}
	if err := s.ensureEnabledZone(ctx, projectId, zoneId); err != nil {
		return dnsdto.Record{}, err
	}
	input, err = validateRecordInput(input)
	if err != nil {
		return dnsdto.Record{}, err
	}
	record, err := s.provider.Record(ctx, token, zoneId, recordId)
	if err != nil {
		return dnsdto.Record{}, err
	}
	if !supportedType(record.Type) {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "Only A and CNAME records can be modified")
	}
	if input.Proxied && !record.Proxiable {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "This record does not support Cloudflare proxying")
	}
	if input.Proxied {
		input.TTL = 1
	}
	return s.provider.UpdateRecord(ctx, token, zoneId, recordId, record.Name, record.Type, input)
}

func (s Service) CreateRecord(ctx context.Context, userId, projectId, zoneId string, input dnsdto.CreateRecordInput) (dnsdto.Record, error) {
	projectId = strings.TrimSpace(projectId)
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return dnsdto.Record{}, err
	}
	zoneId = strings.TrimSpace(zoneId)
	input.Type = strings.TrimSpace(input.Type)
	if !resourceIdPattern.MatchString(zoneId) {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone Id")
	}
	if err := s.ensureEnabledZone(ctx, projectId, zoneId); err != nil {
		return dnsdto.Record{}, err
	}
	if !supportedType(input.Type) {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "type must be A or CNAME")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "name is required")
	}
	input.UpdateRecordInput, err = validateRecordInput(input.UpdateRecordInput)
	if err != nil {
		return dnsdto.Record{}, err
	}
	if input.Proxied {
		input.TTL = 1
	}
	return s.provider.CreateRecord(ctx, token, zoneId, input)
}

func validateRecordInput(input dnsdto.UpdateRecordInput) (dnsdto.UpdateRecordInput, error) {
	input.Content = strings.TrimSpace(input.Content)
	if input.Content == "" {
		return input, apperror.New(apperror.KindValidation, "content is required")
	}
	return input, nil
}

func normalizeRecordTypes(recordTypes []string) ([]string, error) {
	if len(recordTypes) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(recordTypes))
	normalized := make([]string, 0, len(recordTypes))
	for _, raw := range recordTypes {
		item := strings.TrimSpace(raw)
		if !filterableType(item) {
			return nil, apperror.New(apperror.KindValidation, "unsupported DNS record type")
		}
		if _, exists := seen[item]; exists {
			continue
		}
		seen[item] = struct{}{}
		normalized = append(normalized, item)
	}
	return normalized, nil
}

func filterableType(recordType string) bool {
	switch recordType {
	case "A", "CNAME", "AAAA", "TXT", "MX", "NS", "SRV", "CAA", "HTTPS", "SVCB", "PTR",
		"CERT", "DNSKEY", "DS", "LOC", "NAPTR", "OPENPGPKEY", "SMIMEA", "SSHFP", "TLSA", "URI":
		return true
	default:
		return false
	}
}

func supportedType(recordType string) bool {
	return recordType == "A" || recordType == "CNAME"
}

func (s Service) DeleteRecord(ctx context.Context, userId, projectId, zoneId, recordId string) error {
	projectId = strings.TrimSpace(projectId)
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return err
	}
	zoneId = strings.TrimSpace(zoneId)
	recordId = strings.TrimSpace(recordId)
	if !resourceIdPattern.MatchString(zoneId) || !resourceIdPattern.MatchString(recordId) {
		return apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone or record Id")
	}
	if err := s.ensureEnabledZone(ctx, projectId, zoneId); err != nil {
		return err
	}
	record, err := s.provider.Record(ctx, token, zoneId, recordId)
	if err != nil {
		return err
	}
	if !supportedType(record.Type) {
		return apperror.New(apperror.KindValidation, "Only A and CNAME records can be deleted")
	}
	return s.provider.DeleteRecord(ctx, token, zoneId, recordId)
}
