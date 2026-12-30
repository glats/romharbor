package logger

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

const levelTrace = slog.LevelDebug - 4

func Configure(levelName string, pretty bool, output io.Writer) error {
	level, disabled, err := parseLevel(levelName)
	if err != nil {
		return err
	}
	if disabled {
		slog.SetDefault(slog.New(slog.DiscardHandler))
		return nil
	}

	options := &slog.HandlerOptions{Level: level}
	if pretty {
		slog.SetDefault(slog.New(slog.NewTextHandler(output, options)))
		return nil
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(output, options)))
	return nil
}

func parseLevel(levelName string) (slog.Level, bool, error) {
	switch strings.ToLower(strings.TrimSpace(levelName)) {
	case "trace":
		return levelTrace, false, nil
	case "debug":
		return slog.LevelDebug, false, nil
	case "info":
		return slog.LevelInfo, false, nil
	case "warn", "warning":
		return slog.LevelWarn, false, nil
	case "error":
		return slog.LevelError, false, nil
	case "disabled":
		return 0, true, nil
	default:
		return 0, false, fmt.Errorf("parse LOG_LEVEL: unknown level %q", levelName)
	}
}
