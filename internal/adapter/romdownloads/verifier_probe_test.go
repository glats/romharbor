package romdownloads

import (
	"context"
	"errors"
	"testing"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom/install"
)

type fakeLeaseLostError struct{}

func (fakeLeaseLostError) Error() string     { return "job lease lost" }
func (fakeLeaseLostError) IsLeaseLost() bool { return true }

type verifierQueue struct {
	adapter.RomJobWorker
	beats, complete, fail, retry, release int
	at                                    time.Time
	lost                                  bool
}

func (q *verifierQueue) Heartbeat(context.Context, install.JobLease, int64, int64, time.Duration) (install.JobLease, error) {
	q.beats++
	if q.lost {
		return install.JobLease{}, fakeLeaseLostError{}
	}
	return install.JobLease{}, nil
}

func (q *verifierQueue) Complete(context.Context, install.JobLease, install.InstallResult) error {
	q.complete++
	return nil
}

func (q *verifierQueue) Fail(context.Context, install.JobLease, error) error {
	q.fail++
	return nil
}

func (q *verifierQueue) Retry(_ context.Context, _ install.JobLease, _ error, at time.Time) error {
	q.retry++
	q.at = at
	return nil
}

func (q *verifierQueue) Release(context.Context, install.JobLease) error {
	q.release++
	return nil
}

func verifierClaim() install.JobClaim {
	return install.NewJobClaim(
		install.NewJob(install.WithJobID("1")),
		install.InstallRequest{},
		1,
		install.NewJobLease("1", time.Time{}),
	)
}

func TestVerifierRunnerLost(t *testing.T) {
	q := &verifierQueue{lost: true}
	cancelled := false
	l := &fakeLibrary{install: func(ctx context.Context, _ install.InstallRequest, _ func(int64, int64)) (install.InstallResult, error) {
		select {
		case <-ctx.Done():
			cancelled = true
			return install.InstallResult{}, ctx.Err()
		case <-time.After(time.Second):
			return install.InstallResult{}, errors.New("worker did not stop")
		}
	}}
	d := NewRunner(l, JobPorts{Worker: q}, DefaultPolicy())
	defer d.cancel()
	d.policy.ProgressEvery = time.Millisecond
	d.run(verifierClaim())
	if !cancelled || q.beats == 0 || q.complete+q.fail+q.retry+q.release != 0 {
		t.Fatalf("cancelled %v queue %+v", cancelled, q)
	}
}

func TestVerifierRetryPolicy(t *testing.T) {
	for _, permanent := range []bool{false, true} {
		q := &verifierQueue{}
		d := NewRunner(nil, JobPorts{Worker: q}, DefaultPolicy())
		now := time.Unix(100, 0)
		d.now = func() time.Time { return now }
		cause := errors.New("transient")
		if permanent {
			cause = errors.Join(cause, install.ErrNotRetryable)
		}
		d.finish(context.Background(), verifierClaim(), verifierClaim().Lease(), install.InstallResult{}, cause)
		d.cancel()
		if permanent {
			if q.fail != 1 || q.retry != 0 {
				t.Fatal(q)
			}
		} else if q.retry != 1 || !q.at.Equal(now.Add(30*time.Second)) {
			t.Fatal(q)
		}
	}
}
