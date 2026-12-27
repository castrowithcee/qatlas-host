package roothelper

import (
	"context"
	"encoding/json"
	"errors"
)

func (h *Helper) persistence(ctx context.Context, raw json.RawMessage) (any, error) {
	if len(raw) > 0 && decodeStrict(raw, &struct{}{}) != nil {
		return nil, errInvalid
	}
	if h.Persistence == nil {
		return nil, errors.New("no way to look for units and cron jobs")
	}
	return h.Persistence(ctx)
}
