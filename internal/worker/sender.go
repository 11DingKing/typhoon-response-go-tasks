package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

type LogSender struct{ Logger *slog.Logger }

func (s LogSender) Send(ctx context.Context, topic, payload string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(topic) == "" {
		return errors.New("topic is required")
	}
	var body any
	if err := json.Unmarshal([]byte(payload), &body); err != nil {
		return fmt.Errorf("decode notification payload: %w", err)
	}
	logger := s.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.InfoContext(ctx, "notification delivered", "topic", topic, "payload", body)
	return nil
}
