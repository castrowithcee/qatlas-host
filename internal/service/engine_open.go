package service

import (
	"fmt"

	"github.com/castrowithcee/qatlas-kit/docker"
)

// engineOf returns the engine client of the configuration, or opens one for its socket; closeDock releases it.
func engineOf(cfg Config) (dock Docker, closeDock func(), err error) {
	if cfg.Docker != nil {
		return cfg.Docker, func() {}, nil
	}
	socket := cfg.DockerSocket
	if socket == "" {
		socket = DefaultDockerSocket
	}
	client, err := docker.New(docker.Options{Socket: socket})
	if err != nil {
		return nil, nil, fmt.Errorf("prepare the container engine client: %w", err)
	}
	return engineClient{client, socket}, client.Close, nil
}
