package environmentsvc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	TerminalTicketLifetime = 30 * time.Second
	terminalIdleLimit      = 15 * time.Minute
	TerminalSessionLimit   = 2 * time.Hour
	TerminalConnectLimit   = 15 * time.Second
	terminalCheckInterval  = 2 * time.Second
	maxTerminalTickets     = 1024
	maxUserTerminalTickets = 8
	maxTerminalSessions    = 16
	maxUserTerminals       = 2
)

type terminalTicket struct {
	actorId            string
	projectId          string
	environmentId      string
	accessId           string
	targetType         string
	targetRevision     int64
	accessRevision     int64
	credentialId       string
	credentialRevision int64
	expiresAt          time.Time
}

type TerminalGrant struct {
	ActorId             string
	ProjectId           string
	Target              environmentport.Target
	RequireActiveOnNode bool
}

type TerminalService struct {
	environments Service
	mu           sync.Mutex
	tickets      map[[32]byte]terminalTicket
	active       map[string]int
	activeTotal  int
}

func NewTerminalService(environments Service) *TerminalService {
	return &TerminalService{
		environments: environments,
		tickets:      make(map[[32]byte]terminalTicket),
		active:       make(map[string]int),
	}
}

func (s *TerminalService) IssueTicket(ctx context.Context, actorId, projectId string) (string, error) {
	if err := s.environments.ensureProjectMembership(ctx, projectId, actorId); err != nil {
		return "", err
	}
	target, err := s.environments.resolveConnectionTarget(ctx, projectId, "")
	if err != nil {
		return "", err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to create terminal ticket", err)
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, ticket := range s.tickets {
		if !now.Before(ticket.expiresAt) {
			delete(s.tickets, key)
		}
	}
	for {
		userTickets := 0
		var oldestKey [32]byte
		var oldestExpires time.Time
		for key, ticket := range s.tickets {
			if ticket.actorId != actorId {
				continue
			}
			userTickets++
			if oldestExpires.IsZero() || ticket.expiresAt.Before(oldestExpires) {
				oldestKey = key
				oldestExpires = ticket.expiresAt
			}
		}
		if userTickets < maxUserTerminalTickets {
			break
		}
		delete(s.tickets, oldestKey)
	}
	if len(s.tickets) >= maxTerminalTickets {
		return "", apperror.New(apperror.KindUnavailable, "Terminal ticket capacity reached")
	}
	ticket := terminalTargetIdentity(target)
	ticket.actorId, ticket.projectId, ticket.expiresAt = actorId, projectId, now.Add(TerminalTicketLifetime)
	s.tickets[sha256.Sum256(secret[:])] = ticket
	return base64.RawURLEncoding.EncodeToString(secret[:]), nil
}

func (s *TerminalService) RedeemTicket(ctx context.Context, projectId, token string) (TerminalGrant, func(), error) {
	secret, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(secret) != 32 {
		return TerminalGrant{}, nil, apperror.New(apperror.KindUnauthorized, "Invalid terminal ticket")
	}
	key := sha256.Sum256(secret)
	s.mu.Lock()
	ticket, found := s.tickets[key]
	delete(s.tickets, key)
	s.mu.Unlock()
	if !found || !time.Now().Before(ticket.expiresAt) || ticket.projectId != projectId {
		return TerminalGrant{}, nil, apperror.New(apperror.KindUnauthorized, "Invalid terminal ticket")
	}
	if err := s.environments.ensureProjectMembership(ctx, projectId, ticket.actorId); err != nil {
		return TerminalGrant{}, nil, err
	}
	target, err := s.environments.resolveConnectionTarget(ctx, projectId, "")
	if err != nil {
		return TerminalGrant{}, nil, err
	}
	if !matchesTerminalTarget(ticket, target.Environment, target.Access) {
		return TerminalGrant{}, nil, apperror.New(apperror.KindConflict, "Environment changed after terminal ticket was issued")
	}
	return s.acquire(ticket.actorId, projectId, target, true)
}

func (s *TerminalService) Acquire(ctx context.Context, actorId, projectId string) (TerminalGrant, func(), error) {
	return s.AcquireByAccess(ctx, actorId, projectId, "")
}

func (s *TerminalService) AcquireByAccess(ctx context.Context, actorId, projectId, accessIdOrName string) (TerminalGrant, func(), error) {
	if err := s.environments.ensureProjectMembership(ctx, projectId, actorId); err != nil {
		return TerminalGrant{}, nil, err
	}
	target, err := s.environments.resolveConnectionTarget(ctx, projectId, accessIdOrName)
	if err != nil {
		return TerminalGrant{}, nil, err
	}
	return s.acquire(actorId, projectId, target, strings.TrimSpace(accessIdOrName) == "")
}

func (s *TerminalService) acquire(actorId, projectId string, target environmentport.Target, requireActiveOnNode bool) (TerminalGrant, func(), error) {
	s.mu.Lock()
	if s.activeTotal >= maxTerminalSessions || s.active[actorId] >= maxUserTerminals {
		s.mu.Unlock()
		return TerminalGrant{}, nil, apperror.New(apperror.KindUnavailable, "Terminal session capacity reached")
	}
	s.activeTotal++
	s.active[actorId]++
	s.mu.Unlock()
	var once sync.Once
	release := func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.activeTotal--
			s.active[actorId]--
			if s.active[actorId] == 0 {
				delete(s.active, actorId)
			}
		})
	}
	return TerminalGrant{ActorId: actorId, ProjectId: projectId, Target: target, RequireActiveOnNode: requireActiveOnNode}, release, nil
}

func (s *TerminalService) ValidateSession(ctx context.Context, grant TerminalGrant) error {
	return s.environments.validateConnection(ctx, grant)
}

func (s Service) validateConnection(ctx context.Context, grant TerminalGrant) error {
	if err := s.ensureProjectMembership(ctx, grant.ProjectId, grant.ActorId); err != nil {
		return err
	}
	currentEnv, err := s.environmentForProject(ctx, grant.ProjectId)
	if err != nil {
		return err
	}
	if grant.RequireActiveOnNode {
		nodeId := s.currentNodeId()
		if nodeId == "" {
			return apperror.New(apperror.KindConflict, "Project environment access changed during connection")
		}
		binding, err := s.environments.EnvironmentNodeAccess(ctx, currentEnv.Id, nodeId)
		if errors.Is(err, repository.ErrNotFound) || (err == nil && binding.AccessId != grant.Target.Access.Id) {
			return apperror.New(apperror.KindConflict, "Project environment access changed during connection")
		}
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to verify active environment access", err)
		}
	}
	currentAccess, err := s.accessForEnvironment(ctx, currentEnv.Id, grant.Target.Access.Id)
	if err != nil {
		return apperror.New(apperror.KindConflict, "Project environment access changed during connection")
	}
	if !matchesTerminalTarget(terminalTargetIdentity(grant.Target), currentEnv, currentAccess) {
		return apperror.New(apperror.KindConflict, "Project environment changed during connection")
	}
	if currentAccess.IsLocal() {
		nodeId := s.currentNodeId()
		if nodeId == "" || currentAccess.LocalNodeId == nil || *currentAccess.LocalNodeId != nodeId {
			return apperror.New(apperror.KindConflict, "Project local access node binding changed during connection")
		}
		return nil
	}
	if grant.Target.Access.SSH == nil || currentAccess.SSH == nil {
		return apperror.New(apperror.KindConflict, "Project environment access changed during connection")
	}
	if expected := grant.Target.Access.SSH.HostKeyFingerprint; expected != "" && currentAccess.SSH.HostKeyFingerprint != expected {
		return apperror.New(apperror.KindConflict, "Project SSH host key changed during connection")
	}
	credential, err := s.accessCredential(ctx, currentAccess.Id)
	if err != nil || !matchesAccessCredential(currentAccess, credential) {
		return apperror.New(apperror.KindConflict, "Project SSH credential changed during connection")
	}
	return nil
}

func matchesTerminalTarget(ticket terminalTicket, env model.Environment, access model.EnvironmentAccess) bool {
	if env.Id != ticket.environmentId || env.TargetRevision != ticket.targetRevision {
		return false
	}
	if access.Id != ticket.accessId || access.TargetType != ticket.targetType || access.Revision != ticket.accessRevision {
		return false
	}
	return access.IsLocal() || (access.IsSSH() && access.SSH != nil && access.SSH.CredentialId == ticket.credentialId &&
		access.SSH.CredentialRevision == ticket.credentialRevision)
}

func terminalTargetIdentity(target environmentport.Target) terminalTicket {
	ticket := terminalTicket{
		environmentId:  target.Environment.Id,
		accessId:       target.Access.Id,
		targetType:     target.Access.TargetType,
		targetRevision: target.Environment.TargetRevision,
		accessRevision: target.Access.Revision,
	}
	if target.IsSSH() && target.Access.SSH != nil {
		ticket.credentialId, ticket.credentialRevision = target.Access.SSH.CredentialId, target.Access.SSH.CredentialRevision
	}
	return ticket
}

func (s Service) resolveConnectionTarget(ctx context.Context, projectId string, accessIdOrName string) (environmentport.Target, error) {
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentport.Target{}, err
	}
	if err := validateEnvironment(environment, false); err != nil {
		return environmentport.Target{}, err
	}
	var access model.EnvironmentAccess
	if strings.TrimSpace(accessIdOrName) == "" {
		access, err = s.activeAccessForEnvironment(ctx, environment.Id)
	} else {
		access, err = s.findAccessByIdOrName(ctx, environment.Id, accessIdOrName)
	}
	if err != nil {
		return environmentport.Target{}, err
	}
	if err := validateEnvironmentAccess(access); err != nil {
		return environmentport.Target{}, err
	}
	target := environmentport.Target{Environment: environment, Access: access}
	if access.IsLocal() {
		nodeId := s.currentNodeId()
		if nodeId == "" || access.LocalNodeId == nil || *access.LocalNodeId != nodeId {
			return environmentport.Target{}, apperror.New(apperror.KindValidation, "Local environment access is not bound to the current Orbit node")
		}
		return target, nil
	}
	credential, err := s.accessCredential(ctx, access.Id)
	if err != nil || !matchesAccessCredential(access, credential) {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Environment SSH credential binding is invalid")
	}
	privateKey, err := decryptEnvironmentPrivateKey(s.secretKey, credential)
	if err != nil {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Environment SSH credential binding is invalid")
	}
	target.PrivateKey = &privateKey
	return target, nil
}

// ConfirmConnection pins the key observed on the authenticated terminal connection
// before the handler exposes output or accepts browser input.
func (s *TerminalService) ConfirmConnection(ctx context.Context, grant TerminalGrant, fingerprint string) (TerminalGrant, error) {
	return s.environments.confirmConnection(ctx, grant, fingerprint)
}

func (s Service) confirmConnection(ctx context.Context, grant TerminalGrant, fingerprint string) (TerminalGrant, error) {
	if err := s.validateConnection(ctx, grant); err != nil {
		return TerminalGrant{}, err
	}
	if grant.Target.IsLocal() {
		return grant, nil
	}
	if grant.Target.Access.SSH == nil {
		return TerminalGrant{}, apperror.New(apperror.KindConflict, "Project environment access changed during connection")
	}
	if err := s.recordAccessHostKey(ctx, grant.Target.Access, fingerprint); err != nil {
		return TerminalGrant{}, err
	}
	ssh := *grant.Target.Access.SSH
	ssh.HostKeyFingerprint = fingerprint
	grant.Target.Access.SSH = &ssh
	if err := s.validateConnection(ctx, grant); err != nil {
		return TerminalGrant{}, err
	}
	return grant, nil
}

func (s *TerminalService) RuntimeUsername(grant TerminalGrant) string {
	if grant.Target.IsLocal() {
		return s.environments.localDisplay.Username
	}
	if grant.Target.Access.SSH == nil {
		return ""
	}
	return grant.Target.Access.SSH.Username
}
