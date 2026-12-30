package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoggingFormatAndLevel(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	for _, pretty := range []bool{false, true} {
		for _, level := range []string{"debug", "info", "error", "disabled"} {
			t.Run(level+map[bool]string{false: "/json", true: "/pretty"}[pretty], func(t *testing.T) {
				var output bytes.Buffer
				require.NoError(t, Configure(level, pretty, &output))
				slog.Debug("slog-debug")
				slog.Info("slog-info")
				slog.Error("slog-error")

				assert.Equal(t, level == "debug", bytes.Contains(output.Bytes(), []byte("slog-debug")))
				assert.Equal(t, level == "debug" || level == "info", bytes.Contains(output.Bytes(), []byte("slog-info")))
				assert.Equal(t, level != "disabled", bytes.Contains(output.Bytes(), []byte("slog-error")))
				for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
					if len(line) != 0 {
						assert.Equal(t, !pretty, json.Valid(line), string(line))
					}
				}
			})
		}
	}
}

func TestLoggingRejectsInvalidLevelWithoutChangingLoggers(t *testing.T) {
	previous := slog.Default()
	var output bytes.Buffer
	assert.Error(t, Configure("unknown", false, &output))
	assert.Same(t, previous, slog.Default())
}
