package environmentsvc

import (
	"context"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var _ repository.EnvironmentStore = (*memoryEnvironmentStore)(nil)

type memoryEnvironmentStore struct {
	environment  model.Environment
	environments map[string]model.Environment
	access       model.EnvironmentAccess
	accesses     []model.EnvironmentAccess
	nodeAccess   map[string]model.EnvironmentNodeAccess
	credentials  *memoryEnvironmentCredentials

	found          bool
	noActive       bool
	stale          bool
	activeWork     bool
	envErr         error
	targetMatchErr error
	sharedTarget   *model.EnvironmentAccess

	created             bool
	updated             bool
	accessUpdated       bool
	recorded            bool
	probeRevision       int64
	status              string
	diagnostic          string
	envByProjectCalls   int
	nodeAccessCalls     int
	accessByTargetCalls int
}

func (s *memoryEnvironmentStore) Environment(_ context.Context, id string) (model.Environment, error) {
	if s.envErr != nil {
		return model.Environment{}, s.envErr
	}
	if s.hasPrimaryEnvironment() && s.environment.Id == id {
		return s.environment, nil
	}
	for _, env := range s.environments {
		if env.Id == id {
			return env, nil
		}
	}
	return model.Environment{}, repository.ErrNotFound
}

func (s *memoryEnvironmentStore) EnvironmentByProject(_ context.Context, projectId string) (model.Environment, error) {
	s.envByProjectCalls++
	if s.envErr != nil {
		return model.Environment{}, s.envErr
	}
	if env, ok := s.environments[projectId]; ok {
		return env, nil
	}
	if s.hasPrimaryEnvironment() && (s.environment.ProjectId == "" || s.environment.ProjectId == projectId) {
		return s.environment, nil
	}
	return model.Environment{}, repository.ErrNotFound
}

func (s *memoryEnvironmentStore) CreateEnvironment(_ context.Context, environment model.Environment) error {
	s.created = true
	s.found = true
	s.environment = environment
	if s.environments != nil {
		s.environments[environment.ProjectId] = environment
	}
	return nil
}

func (s *memoryEnvironmentStore) UpdateEnvironment(_ context.Context, environment model.Environment) error {
	s.updated = true
	s.found = true
	s.environment = environment
	if s.environments != nil {
		s.environments[environment.ProjectId] = environment
	}
	return nil
}

func (s *memoryEnvironmentStore) BindGatewayApplication(_ context.Context, environmentId string, gatewayApplicationId string) (bool, error) {
	if s.hasPrimaryEnvironment() && s.environment.Id == environmentId && s.environment.GatewayApplicationId == nil {
		s.environment.GatewayApplicationId = &gatewayApplicationId
		return true, nil
	}
	return false, nil
}

func (s *memoryEnvironmentStore) UnbindGatewayApplication(_ context.Context, environmentId string, gatewayApplicationId string) (bool, error) {
	if s.hasPrimaryEnvironment() && s.environment.Id == environmentId && s.environment.GatewayApplicationId != nil && *s.environment.GatewayApplicationId == gatewayApplicationId {
		s.environment.GatewayApplicationId = nil
		return true, nil
	}
	return false, nil
}

func (s *memoryEnvironmentStore) EnvironmentAccess(_ context.Context, accessId string) (model.EnvironmentAccess, error) {
	if s.access.Id == accessId && accessId != "" {
		return s.hydrateAccess(s.access), nil
	}
	for _, item := range s.accesses {
		if item.Id == accessId {
			return s.hydrateAccess(item), nil
		}
	}
	return model.EnvironmentAccess{}, repository.ErrNotFound
}

func (s *memoryEnvironmentStore) ListEnvironmentAccesses(_ context.Context, environmentId string) ([]model.EnvironmentAccess, error) {
	if len(s.accesses) > 0 {
		out := make([]model.EnvironmentAccess, 0, len(s.accesses))
		for _, item := range s.accesses {
			if environmentId == "" || item.EnvironmentId == "" || item.EnvironmentId == environmentId {
				out = append(out, s.hydrateAccess(item))
			}
		}
		return out, nil
	}
	if s.access.Id != "" && (environmentId == "" || s.access.EnvironmentId == "" || s.access.EnvironmentId == environmentId) {
		return []model.EnvironmentAccess{s.hydrateAccess(s.access)}, nil
	}
	return nil, nil
}

func (s *memoryEnvironmentStore) EnvironmentAccessByTarget(_ context.Context, projectId, targetType, localNodeId, host string, port int) (model.EnvironmentAccess, error) {
	s.accessByTargetCalls++
	if s.targetMatchErr != nil {
		return model.EnvironmentAccess{}, s.targetMatchErr
	}
	if s.sharedTarget != nil {
		return *s.sharedTarget, nil
	}
	for otherProjectId, env := range s.environments {
		if otherProjectId == projectId {
			continue
		}
		for _, item := range s.allAccesses() {
			if item.EnvironmentId != env.Id || item.TargetType != targetType {
				continue
			}
			if targetType == model.EnvironmentTargetTypeLocal && item.LocalNodeId != nil && *item.LocalNodeId == localNodeId {
				return s.hydrateAccess(item), nil
			}
			if targetType == model.EnvironmentTargetTypeSSH && item.SSH != nil && item.SSH.Host == host && item.SSH.Port == port {
				return s.hydrateAccess(item), nil
			}
		}
	}
	return model.EnvironmentAccess{}, repository.ErrNotFound
}

func (s *memoryEnvironmentStore) CreateEnvironmentAccess(_ context.Context, access model.EnvironmentAccess) error {
	s.accesses = append(s.accesses, access)
	return nil
}

func (s *memoryEnvironmentStore) UpdateEnvironmentAccess(_ context.Context, access model.EnvironmentAccess) error {
	s.accessUpdated = true
	if s.access.Id == access.Id && access.Id != "" {
		s.access = access
	}
	for index := range s.accesses {
		if s.accesses[index].Id == access.Id {
			s.accesses[index] = access
			return nil
		}
	}
	if s.access.Id == access.Id && access.Id != "" {
		return nil
	}
	return repository.ErrNotFound
}

func (s *memoryEnvironmentStore) DeleteEnvironmentAccess(_ context.Context, _ string, accessId string) error {
	if s.access.Id == accessId {
		s.access = model.EnvironmentAccess{}
	}
	for index := range s.accesses {
		if s.accesses[index].Id == accessId {
			s.accesses = append(s.accesses[:index], s.accesses[index+1:]...)
			return nil
		}
	}
	return nil
}

func (s *memoryEnvironmentStore) RecordAccessHostKey(_ context.Context, access model.EnvironmentAccess, fingerprint string) (bool, error) {
	target := s.findMutableAccess(access.Id)
	if s.stale || target == nil || target.Revision != access.Revision || !target.IsSSH() ||
		(target.SSH.HostKeyFingerprint != "" && target.SSH.HostKeyFingerprint != fingerprint) {
		return false, nil
	}
	s.updated = true
	ssh := *target.SSH
	ssh.HostKeyFingerprint = fingerprint
	target.SSH = &ssh
	return true, nil
}

func (s *memoryEnvironmentStore) RecordAccessProbe(_ context.Context, accessId string, revision int64, status string, probedAt time.Time, diagnostic string) (bool, error) {
	s.recorded = true
	s.probeRevision = revision
	s.status = status
	s.diagnostic = diagnostic
	if s.stale {
		return false, nil
	}
	if target := s.findMutableAccess(accessId); target != nil {
		target.LastProbeRevision = &revision
		target.LastProbeStatus = &status
		target.LastProbeAt = &probedAt
		target.LastProbeDiagnostic = &diagnostic
	}
	return true, nil
}

func (s *memoryEnvironmentStore) HasActiveWorkForAccess(context.Context, string) (bool, error) {
	return s.activeWork, nil
}

func (s *memoryEnvironmentStore) EnvironmentNodeAccess(_ context.Context, environmentId string, nodeId string) (model.EnvironmentNodeAccess, error) {
	s.nodeAccessCalls++
	if s.noActive {
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	if s.nodeAccess != nil {
		if binding, ok := s.nodeAccess[environmentId+":"+nodeId]; ok {
			return binding, nil
		}
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	if s.access.Id != "" && (s.access.EnvironmentId == "" || s.access.EnvironmentId == environmentId) {
		return model.EnvironmentNodeAccess{EnvironmentId: environmentId, NodeId: nodeId, AccessId: s.access.Id}, nil
	}
	return model.EnvironmentNodeAccess{}, repository.ErrNotFound
}

func (s *memoryEnvironmentStore) SetEnvironmentNodeAccess(_ context.Context, binding model.EnvironmentNodeAccess) error {
	if s.nodeAccess == nil {
		s.nodeAccess = make(map[string]model.EnvironmentNodeAccess)
	}
	s.nodeAccess[binding.EnvironmentId+":"+binding.NodeId] = binding
	return nil
}

func (s *memoryEnvironmentStore) DeleteEnvironmentNodeAccessByAccess(_ context.Context, accessId string) error {
	for key, binding := range s.nodeAccess {
		if binding.AccessId == accessId {
			delete(s.nodeAccess, key)
		}
	}
	return nil
}

func (s *memoryEnvironmentStore) hasPrimaryEnvironment() bool {
	return s.found || s.environment.Id != "" || s.environment.ProjectId != ""
}

func (s *memoryEnvironmentStore) allAccesses() []model.EnvironmentAccess {
	if len(s.accesses) > 0 {
		return s.accesses
	}
	if s.access.Id != "" {
		return []model.EnvironmentAccess{s.access}
	}
	return nil
}

func (s *memoryEnvironmentStore) findMutableAccess(accessId string) *model.EnvironmentAccess {
	if s.access.Id == accessId && accessId != "" {
		return &s.access
	}
	for index := range s.accesses {
		if s.accesses[index].Id == accessId {
			return &s.accesses[index]
		}
	}
	return nil
}

func (s *memoryEnvironmentStore) hydrateAccess(access model.EnvironmentAccess) model.EnvironmentAccess {
	if access.SSH != nil && s.credentials != nil {
		ssh := *access.SSH
		access.SSH = &ssh
		access.SSH.CredentialId, access.SSH.CredentialRevision = "", 0
		for _, credential := range s.credentials.items {
			if credential.AccessId == access.Id {
				access.SSH.CredentialId, access.SSH.CredentialRevision = credential.Id, credential.Revision
			}
		}
	}
	return access
}
