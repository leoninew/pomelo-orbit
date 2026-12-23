package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnsport "github.com/leoninew/pomelo-orbit/internal/application/dns/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var _ dnsport.Provider = (*Client)(nil)

const (
	maxResponseBytes = 4 << 20
	maxZonePages     = 100
	maxRecordPages   = 100
	multiTypePerPage = 100
)

type Client struct {
	baseUrl string
	http    *http.Client
}

func New() *Client {
	return &Client{baseUrl: "https://api.cloudflare.com/client/v4", http: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type envelope[T any] struct {
	Success    bool `json:"success"`
	Result     T    `json:"result"`
	ResultInfo struct {
		TotalCount int `json:"total_count"`
		TotalPages int `json:"total_pages"`
	} `json:"result_info"`
}

type zone struct {
	Id         string `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	ModifiedOn string `json:"modified_on"`
	Account    struct {
		Id string `json:"id"`
	} `json:"account"`
}

func parseCloudflareTime(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}

func (z zone) view() dnsdto.Zone {
	return dnsdto.Zone{
		Id:        z.Id,
		Name:      z.Name,
		Status:    z.Status,
		AccountId: z.Account.Id,
		UpdatedAt: parseCloudflareTime(z.ModifiedOn),
	}
}

type record struct {
	Id        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Content   string `json:"content"`
	TTL       int    `json:"ttl"`
	Proxied   bool   `json:"proxied"`
	Proxiable bool   `json:"proxiable"`
}

type recordMutationBody struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Content string `json:"content"`
	TTL     int    `json:"ttl"`
	Proxied bool   `json:"proxied"`
}

func (r record) view() dnsdto.Record {
	return dnsdto.Record{Id: r.Id, Name: r.Name, Type: r.Type, Content: r.Content, TTL: r.TTL, Proxied: r.Proxied, Proxiable: r.Proxiable}
}

func zoneRecordsPath(zoneId string) string {
	return "/zones/" + url.PathEscape(zoneId) + "/dns_records"
}

func zoneRecordPath(zoneId, recordId string) string {
	return zoneRecordsPath(zoneId) + "/" + url.PathEscape(recordId)
}

func (c *Client) request(ctx context.Context, token, method, path string, body any, output any) error {
	if c == nil || c.http == nil {
		return apperror.New(apperror.KindInternal, "Cloudflare client is not configured")
	}
	var reqBody io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return apperror.New(apperror.KindInternal, "Failed to encode Cloudflare request")
		}
		reqBody = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseUrl+path, reqBody)
	if err != nil {
		return apperror.New(apperror.KindInternal, "Failed to create Cloudflare request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return apperror.New(apperror.KindUnavailable, "Cloudflare request failed or timed out; refresh records to check the current state before retrying")
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close()
	}()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return apperror.NewWithCode(apperror.KindValidation, "dns_permission_denied", "Cloudflare token is invalid or lacks Zone Read / DNS Edit permissions for the selected Zone")
	case http.StatusNotFound:
		return apperror.New(apperror.KindNotFound, "Cloudflare Zone or DNS record was not found")
	case http.StatusTooManyRequests:
		return apperror.New(apperror.KindRateLimited, "Cloudflare rate limit reached; try again later")
	}
	if resp.StatusCode >= 500 {
		return apperror.New(apperror.KindUnavailable, "Cloudflare is temporarily unavailable")
	}
	if resp.StatusCode < 200 || (resp.StatusCode >= 300 && resp.StatusCode < 400) {
		return apperror.New(apperror.KindUnavailable, "Cloudflare returned an unexpected response; refresh records before retrying")
	}
	if resp.StatusCode >= 400 {
		var failure struct {
			Errors []struct {
				Code int `json:"code"`
			} `json:"errors"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&failure) == nil && len(failure.Errors) > 0 {
			if failure.Errors[0].Code == 81053 {
				return apperror.New(apperror.KindValidation, "Cloudflare rejected the record: a record with this name already exists (81053)")
			}
			if failure.Errors[0].Code > 0 {
				return apperror.New(apperror.KindValidation, fmt.Sprintf("Cloudflare rejected the request (error %d); check the record values and Zone permissions", failure.Errors[0].Code))
			}
		}
		return apperror.New(apperror.KindValidation, "Cloudflare rejected the request; check the record values and Zone permissions")
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(output); err != nil {
		return apperror.New(apperror.KindUnavailable, "Cloudflare returned an invalid response; refresh records before retrying")
	}
	return nil
}

func (c *Client) ListZones(ctx context.Context, token string) ([]dnsdto.Zone, error) {
	items := make([]dnsdto.Zone, 0)
	for page := 1; page <= maxZonePages; page++ {
		var response envelope[[]zone]
		if err := c.request(ctx, token, http.MethodGet, "/zones?per_page=50&page="+strconv.Itoa(page), nil, &response); err != nil {
			return nil, err
		}
		if !response.Success {
			return nil, unsuccessfulResponse()
		}
		for _, item := range response.Result {
			items = append(items, item.view())
		}
		if page >= response.ResultInfo.TotalPages || len(response.Result) == 0 {
			return items, nil
		}
	}
	return nil, apperror.New(apperror.KindUnavailable, "Cloudflare zone list exceeded maximum supported pages")
}

func (c *Client) Zone(ctx context.Context, token, zoneId string) (dnsdto.Zone, error) {
	var response envelope[zone]
	if err := c.request(ctx, token, http.MethodGet, "/zones/"+url.PathEscape(zoneId), nil, &response); err != nil {
		return dnsdto.Zone{}, err
	}
	if !response.Success {
		return dnsdto.Zone{}, unsuccessfulResponse()
	}
	return response.Result.view(), nil
}

func (c *Client) ListRecords(ctx context.Context, token, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	if len(recordTypes) > 1 {
		return c.listRecordsByTypes(ctx, token, zoneId, recordTypes, search, page, perPage)
	}
	recordType := ""
	if len(recordTypes) == 1 {
		recordType = recordTypes[0]
	}
	query := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(perPage)}}
	if recordType != "" {
		query.Set("type", recordType)
	}
	if search != "" {
		query.Set("name.contains", search)
	}
	var response envelope[[]record]
	if err := c.request(ctx, token, http.MethodGet, zoneRecordsPath(zoneId)+"?"+query.Encode(), nil, &response); err != nil {
		return repository.Page[dnsdto.Record]{}, err
	}
	if !response.Success {
		return repository.Page[dnsdto.Record]{}, unsuccessfulResponse()
	}
	items := make([]dnsdto.Record, 0, len(response.Result))
	for _, item := range response.Result {
		if recordType != "" && item.Type != recordType {
			return repository.Page[dnsdto.Record]{}, apperror.New(apperror.KindUnavailable, "Cloudflare returned an unexpected record type")
		}
		items = append(items, item.view())
	}
	return repository.Page[dnsdto.Record]{Items: items, Total: response.ResultInfo.TotalCount, Page: page, PerPage: perPage}, nil
}

func (c *Client) listRecordsByTypes(ctx context.Context, token, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	allowed := make(map[string]struct{}, len(recordTypes))
	for _, recordType := range recordTypes {
		allowed[recordType] = struct{}{}
	}
	matched := make([]dnsdto.Record, 0)
	for cfPage := 1; cfPage <= maxRecordPages; cfPage++ {
		query := url.Values{"page": {strconv.Itoa(cfPage)}, "per_page": {strconv.Itoa(multiTypePerPage)}}
		if search != "" {
			query.Set("name.contains", search)
		}
		var response envelope[[]record]
		if err := c.request(ctx, token, http.MethodGet, zoneRecordsPath(zoneId)+"?"+query.Encode(), nil, &response); err != nil {
			return repository.Page[dnsdto.Record]{}, err
		}
		if !response.Success {
			return repository.Page[dnsdto.Record]{}, unsuccessfulResponse()
		}
		for _, item := range response.Result {
			if _, ok := allowed[item.Type]; ok {
				matched = append(matched, item.view())
			}
		}
		if cfPage >= response.ResultInfo.TotalPages || len(response.Result) == 0 {
			total := len(matched)
			start := (page - 1) * perPage
			items := make([]dnsdto.Record, 0)
			if start < total {
				end := min(start+perPage, total)
				items = matched[start:end]
			}
			return repository.Page[dnsdto.Record]{Items: items, Total: total, Page: page, PerPage: perPage}, nil
		}
	}
	return repository.Page[dnsdto.Record]{}, apperror.New(apperror.KindUnavailable, "Cloudflare DNS record list exceeded maximum supported pages")
}

func (c *Client) CreateRecord(ctx context.Context, token, zoneId string, input dnsdto.CreateRecordInput) (dnsdto.Record, error) {
	body := recordMutationBody{
		Name:    input.Name,
		Type:    input.Type,
		Content: input.Content,
		TTL:     input.TTL,
		Proxied: input.Proxied,
	}
	var response envelope[record]
	if err := c.request(ctx, token, http.MethodPost, zoneRecordsPath(zoneId), body, &response); err != nil {
		return dnsdto.Record{}, err
	}
	if !response.Success {
		return dnsdto.Record{}, unsuccessfulResponse()
	}
	return response.Result.view(), nil
}

func (c *Client) DeleteRecord(ctx context.Context, token, zoneId, recordId string) error {
	var response envelope[struct {
		Id string `json:"id"`
	}]
	if err := c.request(ctx, token, http.MethodDelete, zoneRecordPath(zoneId, recordId), nil, &response); err != nil {
		return err
	}
	if !response.Success {
		return unsuccessfulResponse()
	}
	return nil
}

func (c *Client) Record(ctx context.Context, token, zoneId, recordId string) (dnsdto.Record, error) {
	var response envelope[record]
	if err := c.request(ctx, token, http.MethodGet, zoneRecordPath(zoneId, recordId), nil, &response); err != nil {
		return dnsdto.Record{}, err
	}
	if !response.Success {
		return dnsdto.Record{}, unsuccessfulResponse()
	}
	return response.Result.view(), nil
}

func (c *Client) UpdateRecord(ctx context.Context, token, zoneId, recordId, name, recordType string, input dnsdto.UpdateRecordInput) (dnsdto.Record, error) {
	body := recordMutationBody{
		Name:    name,
		Type:    recordType,
		Content: input.Content,
		TTL:     input.TTL,
		Proxied: input.Proxied,
	}
	var response envelope[record]
	if err := c.request(ctx, token, http.MethodPatch, zoneRecordPath(zoneId, recordId), body, &response); err != nil {
		return dnsdto.Record{}, err
	}
	if !response.Success {
		return dnsdto.Record{}, unsuccessfulResponse()
	}
	return response.Result.view(), nil
}

func unsuccessfulResponse() error {
	return apperror.New(apperror.KindUnavailable, "Cloudflare did not complete the request; refresh records before retrying")
}
