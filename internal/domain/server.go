package domain

import "context"

type ServerStatus struct {
	Name      string
	Status    string
	IsRunning bool
}

type ContainerManager interface {
	GetStatus(ctx context.Context, containerName string) (ServerStatus, error)
}
