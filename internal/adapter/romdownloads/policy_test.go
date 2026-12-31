package romdownloads

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"app.ddd/internal/domain/rom/install"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultPolicyKeepsTheValuesTheRunnerUsedBefore(t *testing.T) {
	policy := DefaultPolicy()

	assert.Equal(t, 1, policy.Workers)
	assert.Equal(t, 30*time.Second, policy.Lease)
	assert.Equal(t, time.Second, policy.ProgressEvery)
	assert.Equal(t, 5*time.Second, policy.Poll)
	assert.Equal(t, 3, policy.MaxAttempts)
	assert.Equal(t, 30*24*time.Hour, policy.Retention)
	assert.Equal(t, 6*time.Hour, policy.Timeout)
	assert.Equal(t, 30*time.Second, policy.Backoff(1))
	assert.Equal(t, 2*time.Minute, policy.Backoff(2))
}

func TestThePolicyDecidesHowManyAttemptsAJobGets(t *testing.T) {
	store, _ := openStore(t)
	enqueuer := NewEnqueuer(store)
	library := &fakeLibrary{install: func(context.Context, install.InstallRequest, func(int64, int64)) (install.InstallResult, error) {
		return install.InstallResult{}, errors.New("connection reset")
	}}
	policy := DefaultPolicy()
	policy.MaxAttempts = 1
	policy.Poll = 10 * time.Millisecond
	runner := NewRunner(library, storePorts(store), policy)
	t.Cleanup(func() { _ = runner.Shutdown(context.Background()) })
	require.NoError(t, runner.Resume(context.Background()))

	job, err := enqueuer.Start(context.Background(), gameRequest("a"))
	require.NoError(t, err)

	failed := waitForJob(t, store, job.ID(), status(install.JobFailed))
	assert.Equal(t, "connection reset", failed.ErrorMessage())
	assert.Len(t, library.installed(), 1, "the job gets a single attempt")
}

func TestThePolicyDecidesWhenTheFinishedJobsArePruned(t *testing.T) {
	store, _ := openStore(t)
	ctx := context.Background()
	old, err := store.Enqueue(ctx, gameRequest("old"))
	require.NoError(t, err)
	claim, _, err := store.Claim(ctx, time.Hour)
	require.NoError(t, err)
	require.NoError(t, store.Complete(ctx, claim.Lease(), install.NewInstallResult("/x", 1, false, false)))

	policy := DefaultPolicy()
	policy.Retention = 0
	runner := NewRunner(&fakeLibrary{install: succeeds}, storePorts(store), policy)
	t.Cleanup(func() { _ = runner.Shutdown(context.Background()) })
	require.NoError(t, runner.Resume(ctx))

	_, found, err := store.Get(ctx, old.ID())
	require.NoError(t, err)
	assert.False(t, found, "a retention of zero prunes the finished jobs")
}

func TestDefaultBackoffScalesAfterFirstAttempt(t *testing.T) {
	backoff := DefaultBackoff(time.Minute)
	assert.Equal(t, time.Minute, backoff(1))
	assert.Equal(t, 4*time.Minute, backoff(2))
	assert.Equal(t, 4*time.Minute, backoff(3))

	fallback := DefaultBackoff(0)
	assert.Equal(t, 30*time.Second, fallback(1))
	assert.Equal(t, 2*time.Minute, fallback(2))
}

func TestTheDownloadRunnerHasNoExportedFields(t *testing.T) {
	runner := reflect.TypeFor[Runner]()
	for i := range runner.NumField() {
		field := runner.Field(i)
		if !field.IsExported() {
			continue
		}
		assert.Fail(t, "the download runner keeps an exported field", field.Name)
	}
}
