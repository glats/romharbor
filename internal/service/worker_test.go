package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/romdownloads"
)

func TestWorkerPolicyComesFromJobSettings(t *testing.T) {
	policy := WorkerPolicy(config.JobsConfig{
		MaxAttempts: 5,
		RetryDelay:  time.Minute,
		Retention:   48 * time.Hour,
		Timeout:     2 * time.Hour,
	})

	assert.Equal(t, 5, policy.MaxAttempts)
	assert.Equal(t, 48*time.Hour, policy.Retention)
	assert.Equal(t, 2*time.Hour, policy.Timeout)
	assert.Equal(t, time.Minute, policy.Backoff(1))
	assert.Equal(t, 4*time.Minute, policy.Backoff(2))
	assert.Equal(t, 4*time.Minute, policy.Backoff(3))
}

func TestDefaultJobSettingsBuildDefaultWorkerPolicy(t *testing.T) {
	fixed := romdownloads.DefaultPolicy()
	policy := WorkerPolicy(config.JobsConfig{
		MaxAttempts: 3,
		RetryDelay:  30 * time.Second,
		Retention:   30 * 24 * time.Hour,
		Timeout:     6 * time.Hour,
	})

	assert.Equal(t, fixed.Workers, policy.Workers)
	assert.Equal(t, fixed.Lease, policy.Lease)
	assert.Equal(t, fixed.Poll, policy.Poll)
	assert.Equal(t, fixed.MaxAttempts, policy.MaxAttempts)
	assert.Equal(t, fixed.Retention, policy.Retention)
	assert.Equal(t, fixed.Timeout, policy.Timeout)
	for attempt := 1; attempt <= 3; attempt++ {
		assert.Equal(t, fixed.Backoff(attempt), policy.Backoff(attempt))
	}
}
