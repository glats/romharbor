package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"app.ddd/internal/domain/rom/install"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLeaseGuardedWritesRejectAnUnparsableJobID(t *testing.T) {
	store, _, _ := newJobStore(t)
	ctx := context.Background()
	lease := install.NewJobLease("abc", time.Now())

	_, err := store.Heartbeat(ctx, lease, 1, 1, time.Minute)
	assert.ErrorIs(t, err, install.ErrJobNotFound)
	assert.ErrorIs(t, store.Complete(ctx, lease, install.NewInstallResult("/x", 1, false, false)), install.ErrJobNotFound)
	assert.ErrorIs(t, store.Retry(ctx, lease, errors.New("late"), time.Now()), install.ErrJobNotFound)
	assert.ErrorIs(t, store.Fail(ctx, lease, errors.New("late")), install.ErrJobNotFound)
	assert.ErrorIs(t, store.Release(ctx, lease), install.ErrJobNotFound)
}

func TestTheHolderOfAJobClaimedByAnotherWorkerLosesItsWrites(t *testing.T) {
	store, clk, _ := newJobStore(t)
	ctx := context.Background()
	mustEnqueue(t, store, "a")
	first, ok, err := store.Claim(ctx, time.Minute)
	require.NoError(t, err)
	require.True(t, ok)

	clk.Advance(2 * time.Minute)
	recovered, err := store.Recover(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, recovered)

	second, ok, err := store.Claim(ctx, time.Minute)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, first.Job().ID(), second.Job().ID())

	_, err = store.Heartbeat(ctx, first.Lease(), 10, 100, time.Minute)
	assert.ErrorIs(t, err, ErrLeaseLost)
	assert.ErrorIs(t, store.Complete(ctx, first.Lease(), install.NewInstallResult("/lib/a.nes", 10, false, false)), ErrLeaseLost)
	assert.ErrorIs(t, store.Retry(ctx, first.Lease(), errors.New("late"), clk.Now()), ErrLeaseLost)
	assert.ErrorIs(t, store.Fail(ctx, first.Lease(), errors.New("late")), ErrLeaseLost)
	assert.ErrorIs(t, store.Release(ctx, first.Lease()), ErrLeaseLost)

	got, _, err := store.Get(ctx, first.Job().ID())
	require.NoError(t, err)
	assert.Equal(t, install.JobRunning, got.Status(), "the worker that claimed the job keeps it")

	require.NoError(t, store.Complete(ctx, second.Lease(), install.NewInstallResult("/lib/a.nes", 10, false, false)))
	got, _, err = store.Get(ctx, second.Job().ID())
	require.NoError(t, err)
	assert.Equal(t, install.JobDone, got.Status())
}

func TestAHolderWhoseLeaseExpiredCannotFinishTheJob(t *testing.T) {
	store, clk, _ := newJobStore(t)
	ctx := context.Background()
	mustEnqueue(t, store, "a")
	claim, ok, err := store.Claim(ctx, time.Minute)
	require.NoError(t, err)
	require.True(t, ok)

	clk.Advance(2 * time.Minute)

	_, err = store.Heartbeat(ctx, claim.Lease(), 10, 100, time.Minute)
	assert.ErrorIs(t, err, ErrLeaseLost)
	assert.ErrorIs(t, store.Complete(ctx, claim.Lease(), install.NewInstallResult("/lib/a.nes", 10, false, false)), ErrLeaseLost)
	assert.ErrorIs(t, store.Retry(ctx, claim.Lease(), errors.New("late"), clk.Now()), ErrLeaseLost)
	assert.ErrorIs(t, store.Fail(ctx, claim.Lease(), errors.New("late")), ErrLeaseLost)
	assert.ErrorIs(t, store.Release(ctx, claim.Lease()), ErrLeaseLost)

	got, _, err := store.Get(ctx, claim.Job().ID())
	require.NoError(t, err)
	assert.Equal(t, install.JobRunning, got.Status(), "the job keeps the state of its holder")
}

func TestTheHolderOfARecoveredJobLosesItsWrites(t *testing.T) {
	store, clk, _ := newJobStore(t)
	ctx := context.Background()
	mustEnqueue(t, store, "a")
	claim, ok, err := store.Claim(ctx, time.Minute)
	require.NoError(t, err)
	require.True(t, ok)

	clk.Advance(2 * time.Minute)
	recovered, err := store.Recover(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, recovered)

	_, err = store.Heartbeat(ctx, claim.Lease(), 10, 100, time.Minute)
	assert.ErrorIs(t, err, ErrLeaseLost)
	assert.ErrorIs(t, store.Complete(ctx, claim.Lease(), install.NewInstallResult("/lib/a.nes", 10, false, false)), ErrLeaseLost)
	assert.ErrorIs(t, store.Retry(ctx, claim.Lease(), errors.New("late"), clk.Now()), ErrLeaseLost)
	assert.ErrorIs(t, store.Release(ctx, claim.Lease()), ErrLeaseLost)

	got, _, err := store.Get(ctx, claim.Job().ID())
	require.NoError(t, err)
	assert.Equal(t, install.JobQueued, got.Status())
	assert.Empty(t, got.ErrorMessage())
}

func TestTheHolderRenewsItsLeaseWithEveryHeartbeat(t *testing.T) {
	store, clk, _ := newJobStore(t)
	ctx := context.Background()
	mustEnqueue(t, store, "a")
	claim, ok, err := store.Claim(ctx, time.Minute)
	require.NoError(t, err)
	require.True(t, ok)

	clk.Advance(time.Second)
	renewed, err := store.Heartbeat(ctx, claim.Lease(), 10, 100, time.Minute)
	require.NoError(t, err)
	assert.NotEqual(t, claim.Lease().Until(), renewed.Until(), "the renewal replaces the lease")
	assert.Equal(t, claim.Job().ID(), renewed.JobID())

	_, err = store.Heartbeat(ctx, claim.Lease(), 20, 100, time.Minute)
	assert.ErrorIs(t, err, ErrLeaseLost, "the replaced lease does not write any more")

	require.NoError(t, store.Complete(ctx, renewed, install.NewInstallResult("/lib/a.nes", 10, false, false)))
	got, _, err := store.Get(ctx, claim.Job().ID())
	require.NoError(t, err)
	assert.Equal(t, install.JobDone, got.Status())
}
