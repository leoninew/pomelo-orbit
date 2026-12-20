package routerepo

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	routesqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/route"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.RouteStore = Repository{}

type Repository struct {
	db        *sql.DB
	secretKey string
}

func NewRepository(db *sql.DB, secretKey string) Repository {
	return Repository{db: db, secretKey: secretKey}
}

func (r Repository) q(ctx context.Context) *routesqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *routesqlc.Queries {
		return routesqlc.New(dbtx)
	})
}

func (r Repository) ListRoutes(ctx context.Context, projectId string, page int, perPage int, search string, enabled *bool) (repository.Page[model.RouteView], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.SearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	enabledFilter := int64(-1)
	if enabled != nil {
		enabledFilter = dbmodel.BoolInt(*enabled)
	}
	projectId = strings.TrimSpace(projectId)
	q := r.q(ctx)
	total, err := q.CountRoutes(ctx, routesqlc.CountRoutesParams{
		ProjectId:     sql.NullString{String: projectId, Valid: true},
		EnabledFilter: enabledFilter,
		SearchPattern: searchPattern,
	})
	if err != nil {
		return repository.Page[model.RouteView]{}, fmt.Errorf("count routes: %w", err)
	}
	offset, ok := dbmodel.BoundedPageOffset(page, perPage, total)
	if !ok {
		return repository.Page[model.RouteView]{Items: []model.RouteView{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := q.ListRoutes(ctx, routesqlc.ListRoutesParams{
		ProjectId:     sql.NullString{String: projectId, Valid: true},
		EnabledFilter: enabledFilter,
		SearchPattern: searchPattern,
		Limit:         int32(perPage), Offset: offset,
	})
	if err != nil {
		return repository.Page[model.RouteView]{}, fmt.Errorf("list routes: %w", err)
	}
	items := make([]model.RouteView, 0, len(rows))
	for _, row := range rows {
		view, err := r.routeViewFromModel(row.Route, row.ServiceCode)
		if err != nil {
			return repository.Page[model.RouteView]{}, err
		}
		items = append(items, view)
	}
	return repository.Page[model.RouteView]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) ListAllRoutes(ctx context.Context, projectId string) ([]model.Route, error) {
	rows, err := r.q(ctx).ListAllRoutes(ctx, sql.NullString{String: strings.TrimSpace(projectId), Valid: true})
	if err != nil {
		return nil, fmt.Errorf("list all routes: %w", err)
	}
	items := make([]model.Route, 0, len(rows))
	for _, row := range rows {
		item, err := r.routeFromModel(row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r Repository) ListEnabledRoutesByProject(ctx context.Context, projectId string) ([]model.Route, error) {
	rows, err := r.q(ctx).ListEnabledRoutesByProjectId(ctx, routesqlc.ListEnabledRoutesByProjectIdParams{
		ProjectId: sql.NullString{String: projectId, Valid: true},
		Enabled:   1,
	})
	if err != nil {
		return nil, fmt.Errorf("list enabled routes for project %s: %w", projectId, err)
	}
	items := make([]model.Route, 0, len(rows))
	for _, row := range rows {
		item, err := r.routeFromModel(row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r Repository) Route(ctx context.Context, projectId, id string) (model.Route, error) {
	row, err := r.q(ctx).RouteById(ctx, routesqlc.RouteByIdParams{
		Id:        id,
		ProjectId: sql.NullString{String: strings.TrimSpace(projectId), Valid: true},
	})
	if err != nil {
		return model.Route{}, fmt.Errorf("load route %s: %w", id, sqlcommon.TranslateError(err))
	}
	return r.routeFromModel(row)
}

func (r Repository) RouteView(ctx context.Context, projectId, id string) (model.RouteView, error) {
	row, err := r.q(ctx).RouteViewById(ctx, routesqlc.RouteViewByIdParams{
		Id: id, ProjectId: sql.NullString{String: strings.TrimSpace(projectId), Valid: true},
	})
	if err != nil {
		return model.RouteView{}, fmt.Errorf("load route view %s: %w", id, sqlcommon.TranslateError(err))
	}
	return r.routeViewFromModel(row.Route, row.ServiceCode)
}

func (r Repository) RouteByProjectAndDomain(ctx context.Context, projectId string, domain string) (model.Route, error) {
	row, err := r.q(ctx).RouteByProjectIdAndDomain(ctx, routesqlc.RouteByProjectIdAndDomainParams{
		ProjectId: sql.NullString{String: strings.TrimSpace(projectId), Valid: true},
		Domain:    strings.TrimSpace(domain),
	})
	if err != nil {
		return model.Route{}, fmt.Errorf("load route by project %s and domain %s: %w", projectId, domain, sqlcommon.TranslateError(err))
	}
	return r.routeFromModel(row)
}

func (r Repository) CreateRoute(ctx context.Context, route model.Route) error {
	certKey, err := r.encryptCertKey(route.Id, route.CertKey)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	err = r.q(ctx).CreateRoute(ctx, routesqlc.CreateRouteParams{
		Id: route.Id, ProjectId: dbmodel.NullString(route.ProjectId), Name: route.Name, Protocol: route.Protocol, Domain: route.Domain,
		PathPrefix: route.PathPrefix, StripPrefix: route.StripPrefix, TargetUrl: route.TargetUrl, ListenPort: dbmodel.NullInt64FromIntPtr(route.ListenPort),
		ServiceId: dbmodel.NullString(route.ServiceId), ComponentName: dbmodel.NullString(route.ComponentName), EndpointProtocol: dbmodel.NullString(route.EndpointProtocol), EndpointContainerPort: dbmodel.NullInt64FromIntPtr(route.EndpointContainerPort), Enabled: dbmodel.BoolInt(route.Enabled),
		HttpsEnabled: dbmodel.BoolInt(route.HTTPSEnabled), CertPem: dbmodel.NullString(route.CertPEM),
		CertKey: dbmodel.NullString(certKey), CertType: route.CertType, AcmeChallenge: route.AcmeChallenge,
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("create route %s: %w", route.Name, err)
	}
	return nil
}

func (r Repository) UpdateRoute(ctx context.Context, projectId string, route model.Route) error {
	certKey, err := r.encryptCertKey(route.Id, route.CertKey)
	if err != nil {
		return err
	}
	err = r.q(ctx).UpdateRoute(ctx, routesqlc.UpdateRouteParams{
		Name: route.Name, Protocol: route.Protocol, Domain: route.Domain, PathPrefix: route.PathPrefix, StripPrefix: route.StripPrefix, TargetUrl: route.TargetUrl,
		ListenPort: dbmodel.NullInt64FromIntPtr(route.ListenPort), ServiceId: dbmodel.NullString(route.ServiceId), ComponentName: dbmodel.NullString(route.ComponentName), EndpointProtocol: dbmodel.NullString(route.EndpointProtocol), EndpointContainerPort: dbmodel.NullInt64FromIntPtr(route.EndpointContainerPort), Enabled: dbmodel.BoolInt(route.Enabled), HttpsEnabled: dbmodel.BoolInt(route.HTTPSEnabled),
		CertPem: dbmodel.NullString(route.CertPEM), CertKey: dbmodel.NullString(certKey),
		CertType: route.CertType, AcmeChallenge: route.AcmeChallenge, UpdatedAt: time.Now().UTC(), Id: route.Id,
		ProjectId: sql.NullString{String: strings.TrimSpace(projectId), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("update route %s: %w", route.Id, err)
	}
	return nil
}

func (r Repository) UpdateRouteIfUnchanged(ctx context.Context, projectId string, route model.Route, expectedDomain string, expectedRevision int64) (bool, error) {
	certKey, err := r.encryptCertKey(route.Id, route.CertKey)
	if err != nil {
		return false, err
	}
	rows, err := r.q(ctx).UpdateRouteIfUnchanged(ctx, routesqlc.UpdateRouteIfUnchangedParams{
		Name: route.Name, Protocol: route.Protocol, Domain: route.Domain, PathPrefix: route.PathPrefix, StripPrefix: route.StripPrefix, TargetUrl: route.TargetUrl,
		ListenPort: dbmodel.NullInt64FromIntPtr(route.ListenPort), ServiceId: dbmodel.NullString(route.ServiceId), ComponentName: dbmodel.NullString(route.ComponentName), EndpointProtocol: dbmodel.NullString(route.EndpointProtocol), EndpointContainerPort: dbmodel.NullInt64FromIntPtr(route.EndpointContainerPort), Enabled: dbmodel.BoolInt(route.Enabled), HttpsEnabled: dbmodel.BoolInt(route.HTTPSEnabled),
		CertPem: dbmodel.NullString(route.CertPEM), CertKey: dbmodel.NullString(certKey),
		CertType: route.CertType, AcmeChallenge: route.AcmeChallenge, UpdatedAt: time.Now().UTC(), Id: route.Id,
		ProjectId:        sql.NullString{String: strings.TrimSpace(projectId), Valid: true},
		ExpectedDomain:   expectedDomain,
		ExpectedRevision: expectedRevision,
	})
	if err != nil {
		return false, fmt.Errorf("update route %s: %w", route.Id, err)
	}
	return rows == 1, nil
}

func (r Repository) UpdateRouteSyncBaseline(ctx context.Context, projectId string, routeId string, expectedRevision int64, syncedConfigHash string, syncedAt time.Time) (bool, error) {
	rows, err := r.q(ctx).UpdateRouteSyncBaseline(ctx, routesqlc.UpdateRouteSyncBaselineParams{
		SyncedConfigHash: syncedConfigHash,
		SyncedAt:         sql.NullTime{Time: syncedAt.UTC(), Valid: true},
		Id:               routeId,
		ProjectId:        sql.NullString{String: strings.TrimSpace(projectId), Valid: true},
		ExpectedRevision: expectedRevision,
	})
	if err != nil {
		return false, fmt.Errorf("update route sync baseline %s: %w", routeId, err)
	}
	return rows == 1, nil
}

func (r Repository) DeleteRoute(ctx context.Context, projectId, id string) error {
	if err := r.q(ctx).DeleteRoute(ctx, routesqlc.DeleteRouteParams{Id: id, ProjectId: sql.NullString{String: strings.TrimSpace(projectId), Valid: true}}); err != nil {
		return fmt.Errorf("delete route %s: %w", id, sqlcommon.TranslateDeleteError(err))
	}
	return nil
}

func (r Repository) encryptCertKey(routeId string, value *string) (*string, error) {
	if value == nil || *value == "" {
		return value, nil
	}
	encrypted, err := security.EncryptString(r.secretKey, *value)
	if err != nil {
		return nil, fmt.Errorf("encrypt route cert_key %s: %w", routeId, err)
	}
	return &encrypted, nil
}

func (r Repository) decryptCertKey(routeId string, value sql.NullString) (*string, error) {
	if !value.Valid || value.String == "" {
		return dbmodel.StringPtr(value), nil
	}
	decrypted, err := security.DecryptString(r.secretKey, value.String)
	if err != nil {
		return nil, fmt.Errorf("decrypt route cert_key %s: %w", routeId, err)
	}
	return &decrypted, nil
}

func (r Repository) routeFromModel(row routesqlc.Route) (model.Route, error) {
	certKey, err := r.decryptCertKey(row.Id, row.CertKey)
	if err != nil {
		return model.Route{}, err
	}
	return model.Route{
		Id:                    row.Id,
		ProjectId:             dbmodel.StringPtr(row.ProjectId),
		Name:                  row.Name,
		Protocol:              row.Protocol,
		Domain:                row.Domain,
		PathPrefix:            row.PathPrefix,
		StripPrefix:           row.StripPrefix,
		TargetUrl:             row.TargetUrl,
		ListenPort:            dbmodel.IntPtrFromNullInt64(row.ListenPort),
		ServiceId:             dbmodel.StringPtr(row.ServiceId),
		ComponentName:         dbmodel.StringPtr(row.ComponentName),
		EndpointProtocol:      dbmodel.StringPtr(row.EndpointProtocol),
		EndpointContainerPort: dbmodel.IntPtrFromNullInt64(row.EndpointContainerPort),
		Enabled:               dbmodel.IntBool(row.Enabled),
		HTTPSEnabled:          dbmodel.IntBool(row.HttpsEnabled),
		CertPEM:               dbmodel.StringPtr(row.CertPem),
		CertKey:               certKey,
		CertType:              row.CertType,
		AcmeChallenge:         row.AcmeChallenge,
		SyncedConfigHash:      row.SyncedConfigHash,
		Revision:              row.Revision,
		SyncedAt:              dbmodel.TimePtr(row.SyncedAt),
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
	}, nil
}

func (r Repository) routeViewFromModel(row routesqlc.Route, serviceCode sql.NullString) (model.RouteView, error) {
	route, err := r.routeFromModel(row)
	if err != nil {
		return model.RouteView{}, err
	}
	return model.RouteView{
		Route:       route,
		ServiceCode: dbmodel.StringPtr(serviceCode),
	}, nil
}
