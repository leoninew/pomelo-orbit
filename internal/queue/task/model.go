package tasksvc

import "time"

type Task struct {
	Id             string
	TaskType       string
	PayloadJSON    string
	Status         string
	Attempts       int
	MaxAttempts    int
	TargetNodeId   string
	LockedBy       *string
	LockedAt       *time.Time
	HeartbeatAt    *time.Time
	LeaseExpiresAt *time.Time
	AvailableAt    *time.Time
	EntityType     string
	EntityId       string
	StartedAt      *time.Time
	FinishedAt     *time.Time
	ErrorMessage   *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
