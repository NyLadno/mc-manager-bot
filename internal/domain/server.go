package domain

import (
	"context"
	"time"
)

type Player struct {
	Name string
	JoinedAt time.Time
}

type ServerStatus struct {
	Players []Player
	PlayersAvailable bool
	StartedAt time.Time
	ID        string
	Name      string
	Status    string
	IsRunning bool
}

type ContainerManager interface {
	Create(ctx context.Context, loader, version, name string, java int) (int, error)
	GetStatus(ctx context.Context, containerName string) (ServerStatus, error)
	WatchServer(ctx context.Context, containerName string, changes chan<- struct{}) error
	Start(ctx context.Context, containerName string) error
	Stop(ctx context.Context, containerName string) error
	List(ctx context.Context) ([]ServerStatus, error)
}

