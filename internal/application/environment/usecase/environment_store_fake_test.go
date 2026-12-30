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

	created                         bool
	updated                         bool
	accessUpdated                   bool
	recorded                        bool
	probeRevision                   int64
	status                          string
	diagnostic                      string
	envByProjectCalls               int
	nodeAccessCalls                 int
	accessCalls                     int
	activeSSHByNodeAndProjectsCalls int
	accessByTargetCalls             int
	sharedTargetsCalls              int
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
	s.accessCalls++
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

func (s *memoryEnvironmentStore) ListActiveSSHEnvironmentAccessesByNodeAndProjects(_ context.Context, nodeId string, projectIds []string) ([]repository.ActiveSSHEnvironmentAccess, error) {
	s.activeSSHByNodeAndProjectsCalls++
	if s.envErr != nil {
		return nil, s.envErr
	}
	if nodeId == "" || len(projectIds) == 0 {
		return []repository.ActiveSSHEnvironmentAccess{}, nil
	}
	seen := make(map[string]struct{}, len(projectIds))
	result := make([]repository.ActiveSSHEnvironmentAccess, 0, len(projectIds))
	for _, projectId := range projectIds {
		if projectId == "" {
			continue
		}
		if _, dup := seen[projectId]; dup {
			continue
		}
		seen[projectId] = struct{}{}
		env, ok := s.environments[projectId]
		if !ok {
			if s.hasPrimaryEnvironment() && (s.environment.ProjectId == "" || s.environment.ProjectId == projectId) {
				env = s.environment
				ok = true
			}
		}
		if !ok || s.noActive {
			continue
		}
		var accessId string
		if s.nodeAccess != nil {
			binding, exists := s.nodeAccess[env.Id+":"+nodeId]
			if !exists {
				continue
			}
			accessId = binding.AccessId
		} else if s.access.Id != "" && (s.access.EnvironmentId == "" || s.access.EnvironmentId == env.Id) {
			accessId = s.access.Id
		} else {
			continue
		}
		var matched *model.EnvironmentAccess
		for _, item := range s.allAccesses() {
			if item.Id == accessId {
				hydrated := s.hydrateAccess(item)
				matched = &hydrated
				break
			}
		}
		if matched == nil || !matched.IsSSH() {
			continue
		}
		result = append(result, repository.ActiveSSHEnvironmentAccess{
			ProjectId:     projectId,
			EnvironmentId: env.Id,
			Platform:      env.Platform,
			AccessId:      matched.Id,
			AccessName:    matched.Name,
			TargetType:    matched.TargetType,
			Host:          matched.SSH.Host,
			Port:          matched.SSH.Port,
			Username:      matched.SSH.Username,
		})
	}
	return result, nil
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

func (s *memoryEnvironmentStore) SharedEnvironmentAccessTargets(_ context.Context, projectId string, localNodeIds []string, sshTargets []repository.EnvironmentSSHTargetKey) (repository.SharedEnvironmentTargets, error) {
	s.sharedTargetsCalls++
	if s.targetMatchErr != nil {
		return repository.SharedEnvironmentTargets{}, s.targetMatchErr
	}
	result := repository.SharedEnvironmentTargets{
		LocalNodeIds: map[string]struct{}{},
		SSHTargets:   map[repository.EnvironmentSSHTargetKey]struct{}{},
	}
	wantedLocal := make(map[string]struct{}, len(localNodeIds))
	for _, id := range localNodeIds {
		if id != "" {
			wantedLocal[id] = struct{}{}
		}
	}
	wantedSSH := make(map[repository.EnvironmentSSHTargetKey]struct{}, len(sshTargets))
	for _, target := range sshTargets {
		if target.Host != "" && target.Port > 0 {
			wantedSSH[target] = struct{}{}
		}
	}
	if s.sharedTarget != nil {
		for id := range wantedLocal {
			result.LocalNodeIds[id] = struct{}{}
		}
		for target := range wantedSSH {
			result.SSHTargets[target] = struct{}{}
		}
		return result, nil
	}
	for otherProjectId, env := range s.environments {
		if otherProjectId == projectId {
			continue
		}
		for _, item := range s.allAccesses() {
			if item.EnvironmentId != env.Id {
				continue
			}
			if item.IsLocal() && item.LocalNodeId != nil {
				if _, ok := wantedLocal[*item.LocalNodeId]; ok {
					result.LocalNodeIds[*item.LocalNodeId] = struct{}{}
				}
			}
			if item.IsSSH() {
				key := repository.EnvironmentSSHTargetKey{Host: item.SSH.Host, Port: item.SSH.Port}
				if _, ok := wantedSSH[key]; ok {
					result.SSHTargets[key] = struct{}{}
				}
			}
		}
	}
	return result, nil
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
