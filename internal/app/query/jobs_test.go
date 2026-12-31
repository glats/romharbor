package query

import (
	"context"

	"app.ddd/internal/domain/rom/install"
)

type fakeJobs struct {
	jobs []install.Job
}

func (f fakeJobs) Get(_ context.Context, id string) (install.Job, bool, error) {
	for _, job := range f.jobs {
		if job.ID() == id {
			return job, true, nil
		}
	}
	return install.Job{}, false, nil
}

func (f fakeJobs) List(context.Context) ([]install.Job, error) {
	return f.jobs, nil
}
