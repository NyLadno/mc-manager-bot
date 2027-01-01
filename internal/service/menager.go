package service

import (
	"context"
	"fmt"

	"github.com/NyLadno/mc-manager-bot/internal/domain"
)

type ServerService struct {
	docker domain.ContainerManager
}

type ServerFilter int

const (
	FilterAll = iota
	FilterRunning
	FilterStopped
)

func New(docker domain.ContainerManager) *ServerService {
	return &ServerService{docker: docker}
}

func (s *ServerService) CreateServer(ctx context.Context, loader, version, name string, java int) (int, error) {
	return s.docker.Create(ctx, loader, version, name, java)
}

func (s *ServerService) GetStatus(ctx context.Context, containerName string) (domain.ServerStatus, error) {
	info, err := s.docker.GetStatus(ctx, containerName)
	if err != nil {
		return domain.ServerStatus{}, fmt.Errorf("Ошибка при получении статуса контейнера %w", err)
	}

	return info, nil
}

func (s *ServerService) StartServer(ctx context.Context, containerName string) error {
	status, err := s.docker.GetStatus(ctx, containerName)
	if err != nil {
		return fmt.Errorf("Статус %v", err)
	}

	if status.IsRunning == true {
		return fmt.Errorf("Контейер %v уже запущен", containerName)
	}

	err = s.docker.Start(ctx, containerName)
	if err != nil {
		return fmt.Errorf("Ошибка при запуске контейнера %v", err)
	}

	return nil
}

func (s *ServerService) StopServer(ctx context.Context, containerName string) error {
	status, err := s.docker.GetStatus(ctx, containerName)
	if err != nil {
		return fmt.Errorf("Статус %v", err)
	}

	if status.IsRunning == false {
		return fmt.Errorf("Контейер %v уже остановлен", containerName)
	}

	err = s.docker.Stop(ctx, containerName)
	if err != nil {
		return fmt.Errorf("Ошибка при запуске контейнера %v", err)
	}

	return nil
}

func (s *ServerService) ListServers(ctx context.Context, filter ServerFilter) ([]domain.ServerStatus, error) {
	list, err := s.docker.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("ошибка при получении списка: %w", err)
	}

	if filter == FilterAll {
		return list, nil
	}

	filtred := []domain.ServerStatus{}
	for _, srv := range list {
		if filter == FilterRunning && srv.IsRunning {
			filtred = append(filtred, srv)
		} else if filter == FilterStopped && !srv.IsRunning {
			filtred = append(filtred, srv)
		}
	}

	return filtred, nil
}


func (s *ServerService) WatchServer(ctx context.Context, containerName string, changes chan<- struct{}) error {
	return s.docker.WatchServer(ctx, containerName, changes)
}
