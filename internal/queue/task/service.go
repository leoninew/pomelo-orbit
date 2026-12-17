package tasksvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const maxTaskIdLength = 26

type Repository interface {
	Enqueue(ctx context.Context, id string, taskType string, payloadJSON string, maxAttempts int, targetNodeId string) error
	FindById(ctx context.Context, id string) (*Task, error)
}

type Service struct {
	repo               Repository
	defaultMaxAttempts int
	nodeId             string
}

type CreateInput struct {
	Id           string
	TaskType     string
	Payload      json.RawMessage
	PayloadJSON  string
	TargetNodeId string
}

func New(repo Repository, defaultMaxAttempts int, nodeId string) Service {
	return Service{
		repo:               repo,
		defaultMaxAttempts: defaultMaxAttempts,
		nodeId:             strings.ToLower(strings.TrimSpace(nodeId)),
	}
}

func (s Service) Create(ctx context.Context, input CreateInput) (*Task, error) {
	taskType := strings.TrimSpace(input.TaskType)
	if taskType == "" {
		return nil, ErrTaskTypeRequired
	}
	payloadJSON := strings.TrimSpace(input.PayloadJSON)
	if payloadJSON == "" && len(input.Payload) > 0 {
		payloadJSON = string(input.Payload)
	}
	if payloadJSON == "" {
		payloadJSON = "{}"
	}
	if !json.Valid([]byte(payloadJSON)) {
		return nil, ErrInvalidPayload
	}
	if s.defaultMaxAttempts < 1 {
		return nil, ErrInvalidMaxAttempts
	}

	id := strings.TrimSpace(input.Id)
	if id == "" {
		id = idutil.NewId()
	} else if len(id) > maxTaskIdLength {
		return nil, ErrInvalidTaskId
	}
	targetNodeId := strings.ToLower(strings.TrimSpace(input.TargetNodeId))
	if targetNodeId == "" {
		targetNodeId = s.nodeId
	}
	now := time.Now().UTC()
	if err := s.repo.Enqueue(ctx, id, taskType, payloadJSON, s.defaultMaxAttempts, targetNodeId); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrTaskAlreadyExists
		}
		return nil, fmt.Errorf("enqueue task: %w", err)
	}
	return &Task{
		Id:           id,
		TaskType:     taskType,
		PayloadJSON:  payloadJSON,
		Status:       status.TaskPending,
		Attempts:     0,
		MaxAttempts:  s.defaultMaxAttempts,
		TargetNodeId: targetNodeId,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

func (s Service) EnqueueTyped(ctx context.Context, taskType string, payload any) (*Task, error) {
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal task payload: %w", err)
	}
	return s.Create(ctx, CreateInput{TaskType: taskType, PayloadJSON: string(payloadJSON)})
}

func (s Service) FindById(ctx context.Context, id string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrTaskIdRequired
	}
	item, err := s.repo.FindById(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("find task: %w", err)
	}
	return item, nil
}

var (
	ErrTaskTypeRequired   = apperror.New(apperror.KindValidation, "task_type is required")
	ErrInvalidPayload     = apperror.New(apperror.KindValidation, "payload must be valid JSON")
	ErrInvalidMaxAttempts = apperror.New(apperror.KindValidation, "default max_attempts must be at least 1")
	ErrTaskIdRequired     = apperror.New(apperror.KindValidation, "task id is required")
	ErrInvalidTaskId      = apperror.New(apperror.KindValidation, "task id must not exceed 26 characters")
	ErrTaskAlreadyExists  = apperror.New(apperror.KindConflict, "task already exists")
	ErrTaskNotFound       = apperror.New(apperror.KindNotFound, "task not found")
)
