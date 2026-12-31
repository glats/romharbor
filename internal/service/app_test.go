package service

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"

	"app.ddd/internal/domain/rom/catalog"

	"github.com/stretchr/testify/assert"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romdownloads"
	"app.ddd/internal/adapter/romlistings"
	"app.ddd/internal/app"
	"app.ddd/internal/app/query"
	"app.ddd/internal/domain/rom/compatibility"
	"app.ddd/internal/domain/rom/install"
)

func TestNewAppIsTheOnlyApplicationConstructor(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "app.go", nil, 0)
	if !assert.NoError(t, err) {
		return
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && strings.HasPrefix(function.Name.Name, "NewApp") {
			assert.Equal(t, "NewApp", function.Name.Name)
		}
	}
}

func TestNewAppOnlyReturnsApplication(t *testing.T) {
	constructor := reflect.TypeOf(NewApp)
	assert.Equal(t, 1, constructor.NumOut())
	assert.Equal(t, reflect.TypeFor[*app.Application](), constructor.Out(0))
	assert.Equal(t, reflect.TypeFor[func(adapter.RomListings, adapter.RomDownloads, adapter.RomJobStore, ...Option) *app.Application](), constructor)
}

func TestNewAppWiresEveryHandler(t *testing.T) {
	downloads := romdownloads.NewEnqueuer(nil)
	application := NewApp(romlistings.NewListings(nil, nil, 0), downloads, nil)
	t.Cleanup(func() { assert.NoError(t, downloads.Shutdown(context.Background())) })

	assert.NotNil(t, application.Command.StartDownload)
	assert.NotNil(t, application.Query.ListPlatforms)
	assert.NotNil(t, application.Query.BrowsePlatformGames)
	assert.NotNil(t, application.Query.SearchGames)
	assert.NotNil(t, application.Query.SearchAllGames)
	assert.NotNil(t, application.Query.ObtainGame)
	assert.NotNil(t, application.Query.ListJobs)
	assert.NotNil(t, application.Query.ObtainJob)
}

func TestApplicationHasNoParallelCatalogService(t *testing.T) {
	_, found := reflect.TypeOf(app.Application{}).FieldByName("Catalog")
	assert.False(t, found, "catalog use cases must be reached through Command and Query")
	for _, name := range []string{"StartDownload"} {
		_, ok := reflect.TypeOf(app.Command{}).FieldByName(name)
		assert.True(t, ok, "Command."+name)
	}
	for _, name := range []string{"ListPlatforms", "BrowsePlatformGames", "SearchGames", "ObtainGame", "ListJobs", "ObtainJob"} {
		_, ok := reflect.TypeOf(app.Query{}).FieldByName(name)
		assert.True(t, ok, "Query."+name)
	}
}

type stubJobStore struct {
	jobs []install.Job
}

func (s stubJobStore) Get(_ context.Context, id string) (install.Job, bool, error) {
	for _, j := range s.jobs {
		if j.ID() == id {
			return j, true, nil
		}
	}
	return install.Job{}, false, nil
}

func (s stubJobStore) List(_ context.Context) ([]install.Job, error) {
	return s.jobs, nil
}

func TestNewAppHandlersUseTheGivenCollaborators(t *testing.T) {
	ctx := context.Background()
	job := install.NewJob(install.WithJobID("1"), install.WithJobGameID("g1"), install.WithJobTitle("Game"), install.WithJobStatus(install.JobQueued))
	downloads := romdownloads.NewEnqueuer(nil)
	application := NewApp(romlistings.NewListings(nil, nil, 0), downloads, stubJobStore{jobs: []install.Job{job}})
	t.Cleanup(func() { assert.NoError(t, downloads.Shutdown(ctx)) })

	got, err := application.Query.ObtainJob.Handle(ctx, query.ObtainJob{ID: "1"})
	assert.NoError(t, err)
	assert.Equal(t, job, got)

	jobs, err := application.Query.ListJobs.Handle(ctx, query.ListJobs{})
	assert.NoError(t, err)
	assert.Equal(t, []install.Job{job}, jobs)
}

func TestDefaultCoverAndInspectorHandlersAreWired(t *testing.T) {
	ctx := context.Background()
	job := install.NewJob(install.WithJobID("1"), install.WithJobGameID("g1"), install.WithJobTitle("Game"), install.WithJobStatus(install.JobDone))
	application := NewApp(nil, nil, stubJobStore{jobs: []install.Job{job}})

	assert.NotNil(t, application.Query.ObtainCover)
	assert.NotNil(t, application.Query.ObtainGameReadiness)
	assert.NotNil(t, application.Query.ObtainGameBundle)

	_, err := application.Query.ObtainCover.Handle(ctx, query.ObtainCover{Platform: "snes", Title: "Game"})
	assert.ErrorIs(t, err, catalog.ErrCoverNotFound)

	readiness, err := application.Query.ObtainGameReadiness.Handle(ctx, query.ObtainGameReadiness{ID: "1"})
	assert.NoError(t, err)
	assert.Equal(t, compatibility.ReadinessUnknown, readiness.Status())

	_, err = application.Query.ObtainGameBundle.Handle(ctx, query.ObtainGameBundle{ID: "1"})
	assert.ErrorIs(t, err, install.ErrBundleUnavailable)
}
