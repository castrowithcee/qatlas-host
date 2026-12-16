package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
)

// maxInspectBytes bounds the answer of the engine to one inspect request.
const maxInspectBytes = 8 << 20

var engineContainerID = regexp.MustCompile(`^[0-9a-f]{12,64}$`)

// Pid returns the main process of a running container. The kit's inspect has no process, so this asks the engine
// socket itself; the container ID is checked first, because it becomes part of the path.
func (c engineClient) Pid(ctx context.Context, id string) (int, error) {
	if !engineContainerID.MatchString(id) {
		return 0, errors.New("the container has no usable id")
	}
	hc := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", c.socket)
		},
		DisableKeepAlives: true,
	}}
	defer hc.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://engine/containers/"+id+"/json", nil)
	if err != nil {
		return 0, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("the engine answered %d", resp.StatusCode)
	}
	var v struct{ State struct{ Pid int } }
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxInspectBytes)).Decode(&v); err != nil {
		return 0, err
	}
	return v.State.Pid, nil
}
