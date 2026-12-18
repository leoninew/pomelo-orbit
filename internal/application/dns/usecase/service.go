package dnssvc

import (
	"context"
	"errors"
	"regexp"
	"strings"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnsport "github.com/leoninew/pomelo-orbit/internal/application/dns/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var resourceIdPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Service struct {
	project  dnsport.ProjectReader
	gateway  dnsport.GatewayReader
	provider dnsport.Provider
}

func New(project dnsport.ProjectReader, gateway dnsport.GatewayReader, provider dnsport.Provider) Service {
	return Service{project: project, gateway: gateway, provider: provider}
}

func (s Service) tokenForUser(ctx context.Context, userId, projectId string) (string, error) {
	if s.project == nil || s.gateway == nil || s.provider == nil {
		return "", apperror.New(apperror.KindInternal, "DNS service dependencies are not configured")
	}
	projectId = strings.TrimSpace(projectId)
	if projectId == "" {
		return "", apperror.New(apperror.KindValidation, "project_id is required")
	}
	if _, err := s.project.Project(ctx, projectId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", apperror.New(apperror.KindNotFound, "Project not found")
		}
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	member, err := s.project.IsProjectMember(ctx, projectId, userId)
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return "", apperror.New(apperror.KindForbidden, "Permission denied")
	}
	cfg, err := s.gateway.GatewayConfigByProject(ctx, projectId)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load gateway DNS configuration", err)
	}
	token := strings.TrimSpace(cfg.DNSApiToken)
	if errors.Is(err, repository.ErrNotFound) || token == "" {
		return "", apperror.NewWithCode(apperror.KindValidation, "dns_not_configured", "Configure a Cloudflare DNS API token in this environment's Gateway certificate settings")
	}
	return token, nil
}

func (s Service) ListZones(ctx context.Context, userId, projectId string) ([]dnsdto.Zone, error) {
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return nil, err
	}
	return s.provider.ListZones(ctx, token)
}

func (s Service) ListRecords(ctx context.Context, userId, projectId, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return repository.Page[dnsdto.Record]{}, err
	}
	zoneId = strings.TrimSpace(zoneId)
	if !resourceIdPattern.MatchString(zoneId) {
		return repository.Page[dnsdto.Record]{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone Id")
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
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return dnsdto.Record{}, err
	}
	zoneId = strings.TrimSpace(zoneId)
	recordId = strings.TrimSpace(recordId)
	if !resourceIdPattern.MatchString(zoneId) || !resourceIdPattern.MatchString(recordId) {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone or record Id")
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
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return dnsdto.Record{}, err
	}
	zoneId = strings.TrimSpace(zoneId)
	input.Type = strings.TrimSpace(input.Type)
	if !resourceIdPattern.MatchString(zoneId) {
		return dnsdto.Record{}, apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone Id")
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
	token, err := s.tokenForUser(ctx, userId, projectId)
	if err != nil {
		return err
	}
	zoneId = strings.TrimSpace(zoneId)
	recordId = strings.TrimSpace(recordId)
	if !resourceIdPattern.MatchString(zoneId) || !resourceIdPattern.MatchString(recordId) {
		return apperror.New(apperror.KindValidation, "Invalid Cloudflare Zone or record Id")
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
