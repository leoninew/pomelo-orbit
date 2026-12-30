package environmentsvc

import (
	"context"
	"errors"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) viewWithTargetWarnings(ctx context.Context, item model.Environment) (environmentdto.View, error) {
	accesses, err := s.environments.ListEnvironmentAccesses(ctx, item.Id)
	if err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to list environment accesses", err)
	}
	nodeId := s.currentNodeId()
	var activeAccessId *string
	if nodeId != "" {
		binding, err := s.environments.EnvironmentNodeAccess(ctx, item.Id, nodeId)
		if err == nil {
			id := binding.AccessId
			activeAccessId = &id
		} else if !errors.Is(err, repository.ErrNotFound) {
			return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to load active environment access", err)
		}
	}

	localNodeIds := make([]string, 0, 1)
	sshTargets := make([]repository.EnvironmentSSHTargetKey, 0, len(accesses))
	for _, access := range accesses {
		if access.IsLocal() && access.LocalNodeId != nil && *access.LocalNodeId != "" {
			localNodeIds = append(localNodeIds, *access.LocalNodeId)
		} else if access.IsSSH() {
			sshTargets = append(sshTargets, repository.EnvironmentSSHTargetKey{
				Host: access.SSH.Host,
				Port: access.SSH.Port,
			})
		}
	}
	var sharedTargets repository.SharedEnvironmentTargets
	if len(localNodeIds) > 0 || len(sshTargets) > 0 {
		sharedTargets, err = s.environments.SharedEnvironmentAccessTargets(ctx, item.ProjectId, localNodeIds, sshTargets)
		if err != nil {
			return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to check environment access target", err)
		}
	}

	accessViews := make([]environmentdto.AccessView, 0, len(accesses))
	for _, access := range accesses {
		shared := false
		if access.IsLocal() && access.LocalNodeId != nil && *access.LocalNodeId != "" {
			_, shared = sharedTargets.LocalNodeIds[*access.LocalNodeId]
		} else if access.IsSSH() {
			_, shared = sharedTargets.SSHTargets[repository.EnvironmentSSHTargetKey{
				Host: access.SSH.Host,
				Port: access.SSH.Port,
			}]
		}
		accessViews = append(accessViews, s.toAccessView(item.Platform, access, activeAccessId, shared))
	}

	return environmentdto.View{
		Id:                   item.Id,
		ProjectId:            item.ProjectId,
		Code:                 item.Code,
		Platform:             item.Platform,
		WorkspaceRoot:        item.WorkspaceRoot,
		TargetRevision:       item.TargetRevision,
		GatewayApplicationId: item.GatewayApplicationId,
		CurrentNodeId:        nodeId,
		LocalDisplay:         s.localDisplay,
		ActiveAccessId:       activeAccessId,
		Accesses:             accessViews,
		CreatedAt:            item.CreatedAt,
		UpdatedAt:            item.UpdatedAt,
	}, nil
}

func (s Service) toAccessView(environmentPlatform string, access model.EnvironmentAccess, activeAccessId *string, targetMayBeShared bool) environmentdto.AccessView {
	nodeId := s.currentNodeId()
	isActive := activeAccessId != nil && *activeAccessId == access.Id
	needsLocalClaim := access.IsLocal() && access.LocalNodeId == nil
	canActivate := false
	if nodeId != "" {
		if access.IsSSH() {
			canActivate = true
		} else if access.IsLocal() {
			platformMatches := s.localDisplay.Platform == "" || environmentPlatform == "" || environmentPlatform == s.localDisplay.Platform
			canActivate = (access.LocalNodeId == nil && platformMatches) || (access.LocalNodeId != nil && *access.LocalNodeId == nodeId)
		}
	}
	view := environmentdto.AccessView{
		Id:                  access.Id,
		EnvironmentId:       access.EnvironmentId,
		Name:                access.Name,
		TargetType:          access.TargetType,
		LocalNodeId:         access.LocalNodeId,
		TargetMayBeShared:   targetMayBeShared,
		IsActiveOnNode:      isActive,
		CanActivateOnNode:   canActivate,
		NeedsLocalClaim:     needsLocalClaim,
		Revision:            access.Revision,
		LastProbeRevision:   access.LastProbeRevision,
		LastProbeStatus:     access.LastProbeStatus,
		LastProbeAt:         access.LastProbeAt,
		LastProbeDiagnostic: access.LastProbeDiagnostic,
		CreatedAt:           access.CreatedAt,
		UpdatedAt:           access.UpdatedAt,
	}
	if access.SSH != nil {
		view.SSH = &environmentdto.SSHAccessView{
			Host:               access.SSH.Host,
			Port:               access.SSH.Port,
			Username:           access.SSH.Username,
			HasCredential:      access.HasSSHCredentialBinding(),
			HostKeyFingerprint: access.SSH.HostKeyFingerprint,
			HostIdentityPolicy: access.SSH.HostIdentityPolicy,
		}
	}
	return view
}
