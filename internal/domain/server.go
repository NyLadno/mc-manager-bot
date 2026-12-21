package domain

import "context"

type ServerStatus struct {
	ID        string
	Name      string
	Status    string
	IsRunning bool
}

type ContainerManager interface {
	GetStatus(ctx context.Context, containerName string) (ServerStatus, error)
	Start(ctx context.Context, containerName string) error
	Stop(ctx context.Context, containerName string) error
	List(ctx context.Context) ([]ServerStatus, error)
}

