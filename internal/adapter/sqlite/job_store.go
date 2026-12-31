package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/stephenafamo/bob"
	bobsqlite "github.com/stephenafamo/bob/dialect/sqlite"
	"github.com/stephenafamo/bob/dialect/sqlite/sm"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/sqlite/models"
	"app.ddd/internal/domain/rom"
)

const (
	enqueueAttempts = 3
	maxListRows     = 500
)

type leaseLostError struct{}

func (leaseLostError) Error() string     { return "job lease lost" }
func (leaseLostError) IsLeaseLost() bool { return true }

var ErrLeaseLost error = leaseLostError{}

type JobStore struct {
	db  bob.Executor
	now func() time.Time
}

type JobStoreOption func(*JobStore)

func WithClock(now func() time.Time) JobStoreOption {
	return func(s *JobStore) { s.now = now }
}

var (
	_ adapter.RomJobStore       = (*JobStore)(nil)
	_ adapter.RomJobProducer    = (*JobStore)(nil)
	_ adapter.RomJobWorker      = (*JobStore)(nil)
	_ adapter.RomJobMaintenance = (*JobStore)(nil)
)

func NewJobStore(db bob.Executor, options ...JobStoreOption) *JobStore {
	s := &JobStore{db: db, now: time.Now}
	for _, option := range options {
		option(s)
	}
	return s
}

type storedFile struct {
	Name    string
	Size    int64
	MD5     string
	SHA1    string
	SHA256  string
	URL     string
	Archive bool
}

type storedGame struct {
	ID          string
	Source      string
	Platform    string
	Title       string
	Region      string
	Size        int64
	Cover       string
	Screenshots []string
	PageURL     string
	Files       []storedFile
}

type storedRequest struct {
	Game storedGame
	File storedFile
}

func toStoredFile(f rom.File) storedFile {
	return storedFile{
		Name:    f.Name(),
		Size:    f.Size(),
		MD5:     f.MD5(),
		SHA1:    f.SHA1(),
		SHA256:  f.SHA256(),
		URL:     f.URL(),
		Archive: f.Archive(),
	}
}

func fromStoredFile(f storedFile) rom.File {
	return rom.NewFile(
		rom.WithFileName(f.Name),
		rom.WithFileSize(f.Size),
		rom.WithFileMD5(f.MD5),
		rom.WithFileSHA1(f.SHA1),
		rom.WithFileSHA256(f.SHA256),
		rom.WithFileURL(f.URL),
		rom.WithFileArchive(f.Archive),
	)
}

func toStoredGame(g rom.Game) storedGame {
	var files []storedFile
	if g.Files() != nil {
		files = make([]storedFile, 0, len(g.Files()))
		for _, f := range g.Files() {
			files = append(files, toStoredFile(f))
		}
	}
	return storedGame{
		ID:          g.ID(),
		Source:      g.Source(),
		Platform:    g.Platform(),
		Title:       g.Title(),
		Region:      g.Region(),
		Size:        g.Size(),
		Cover:       g.Cover(),
		Screenshots: g.Screenshots(),
		PageURL:     g.PageURL(),
		Files:       files,
	}
}

func fromStoredGame(g storedGame) rom.Game {
	var files []rom.File
	if g.Files != nil {
		files = make([]rom.File, 0, len(g.Files))
		for _, f := range g.Files {
			files = append(files, fromStoredFile(f))
		}
	}
	return rom.NewGame(
		rom.WithGameID(g.ID),
		rom.WithGameSource(g.Source),
		rom.WithGamePlatform(g.Platform),
		rom.WithGameTitle(g.Title),
		rom.WithGameRegion(g.Region),
		rom.WithGameSize(g.Size),
		rom.WithGameCover(g.Cover),
		rom.WithGameScreenshots(g.Screenshots),
		rom.WithGamePageURL(g.PageURL),
		rom.WithGameFiles(files),
	)
}

func (s *JobStore) Enqueue(ctx context.Context, req rom.InstallRequest) (rom.Job, error) {
	game := req.Game()
	file := req.File()
	payload, err := json.Marshal(storedRequest{Game: toStoredGame(game), File: toStoredFile(file)})
	if err != nil {
		return rom.Job{}, fmt.Errorf("encode job request: %w", err)
	}
	at := s.now()
	now := at.UnixMilli()

	for range enqueueAttempts {
		var id int64
		err := s.scanOne(ctx, []any{&id},
			`INSERT INTO jobs (game_id, title, status, total, request, run_at, started)
			 VALUES (?, ?, 'queued', ?, ?, ?, ?)
			 ON CONFLICT DO NOTHING
			 RETURNING id`,
			game.ID(), game.Title(), max(file.Size(), 0), string(payload), now, at.UnixNano(),
		)
		if err == nil {
			return rom.NewJob(
				rom.WithJobID(strconv.FormatInt(id, 10)),
				rom.WithJobGameID(game.ID()),
				rom.WithJobTitle(game.Title()),
				rom.WithJobStatus(rom.JobQueued),
				rom.WithJobTotal(max(file.Size(), 0)),
				rom.WithJobStarted(time.Unix(0, at.UnixNano())),
			), nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return rom.Job{}, fmt.Errorf("enqueue job: %w", err)
		}

		var active int64
		err = s.scanOne(ctx, []any{&active},
			`SELECT id FROM jobs WHERE game_id = ? AND status IN ('queued', 'running')`, game.ID(),
		)
		if err == nil {
			return s.mustGet(ctx, active)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return rom.Job{}, fmt.Errorf("find active job: %w", err)
		}
	}
	return rom.Job{}, errors.New("enqueue job: the active job kept changing")
}

func (s *JobStore) Claim(ctx context.Context, lease time.Duration) (rom.JobClaim, bool, error) {
	for {
		now := s.now()
		until := now.Add(lease).UnixMilli()
		var (
			id       int64
			request  string
			attempts int
			granted  int64
		)
		err := s.scanOne(ctx, []any{&id, &request, &attempts, &granted},
			`UPDATE jobs
			 SET status = 'running', attempts = attempts + 1, lease_until = MAX(?, COALESCE(lease_until, 0) + 1), error = ''
			 WHERE id = (
			     SELECT id FROM jobs WHERE status = 'queued' AND run_at <= ? ORDER BY run_at, id LIMIT 1
			 )
			 RETURNING id, request, attempts, lease_until`,
			until, now.UnixMilli(),
		)
		if errors.Is(err, sql.ErrNoRows) {
			return rom.JobClaim{}, false, nil
		}
		if err != nil {
			return rom.JobClaim{}, false, fmt.Errorf("claim job: %w", err)
		}

		job, err := s.mustGet(ctx, id)
		if err != nil {
			return rom.JobClaim{}, false, err
		}
		hold := rom.NewJobLease(job.ID(), time.UnixMilli(granted))
		install, err := decodeRequest(request)
		if err != nil {
			if failErr := s.Fail(ctx, hold, err); failErr != nil {
				return rom.JobClaim{}, false, failErr
			}
			continue
		}
		return rom.NewJobClaim(job, install, attempts, hold), true, nil
	}
}

func (s *JobStore) scanOne(ctx context.Context, dest []any, query string, args ...any) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	if err := rows.Scan(dest...); err != nil {
		return err
	}
	return rows.Close()
}

func decodeRequest(payload string) (rom.InstallRequest, error) {
	var stored storedRequest
	if err := json.Unmarshal([]byte(payload), &stored); err != nil {
		return rom.InstallRequest{}, fmt.Errorf("decode stored job request: %w", err)
	}
	game := fromStoredGame(stored.Game)
	platform, ok := rom.PlatformBySlug(game.Platform())
	if !ok {
		return rom.InstallRequest{}, rom.ErrUnknownPlatform
	}
	return rom.NewInstallRequest(game, fromStoredFile(stored.File), platform), nil
}

func (s *JobStore) Heartbeat(ctx context.Context, lease rom.JobLease, downloaded, total int64, duration time.Duration) (rom.JobLease, error) {
	number, err := jobNumber(lease.JobID())
	if err != nil {
		return rom.JobLease{}, err
	}
	now := s.now()
	until := now.Add(duration).UnixMilli()
	var granted int64
	err = s.scanOne(ctx, []any{&granted},
		`UPDATE jobs SET downloaded = ?, total = CASE WHEN ? > 0 THEN ? ELSE total END,
		 lease_until = MAX(?, COALESCE(lease_until, 0) + 1)
		 WHERE id = ? AND status = 'running' AND lease_until = ? AND lease_until >= ?
		 RETURNING lease_until`,
		downloaded, total, total, until, number, lease.Until().UnixMilli(), now.UnixMilli())
	if errors.Is(err, sql.ErrNoRows) {
		return rom.JobLease{}, fmt.Errorf("update job %s: %w", lease.JobID(), ErrLeaseLost)
	}
	if err != nil {
		return rom.JobLease{}, fmt.Errorf("update job %s: %w", lease.JobID(), err)
	}
	return rom.NewJobLease(lease.JobID(), time.UnixMilli(granted)), nil
}

func (s *JobStore) Complete(ctx context.Context, lease rom.JobLease, result rom.InstallResult) error {
	return s.updateLeased(ctx, lease,
		`UPDATE jobs SET status = 'done', path = ?, total = ?, error = '', lease_until = 0, finished = ?
		 WHERE id = ? AND status = 'running' AND lease_until = ? AND lease_until >= ?`,
		result.Path(), result.Size(), s.now().UnixNano())
}

func (s *JobStore) Retry(ctx context.Context, lease rom.JobLease, cause error, runAt time.Time) error {
	return s.updateLeased(ctx, lease,
		`UPDATE jobs SET status = 'queued', error = ?, run_at = ?
		 WHERE id = ? AND status = 'running' AND lease_until = ? AND lease_until >= ?`,
		cause.Error(), runAt.UnixMilli())
}

func (s *JobStore) Fail(ctx context.Context, lease rom.JobLease, cause error) error {
	return s.updateLeased(ctx, lease,
		`UPDATE jobs SET status = 'failed', error = ?, lease_until = 0, finished = ?
		 WHERE id = ? AND status = 'running' AND lease_until = ? AND lease_until >= ?`,
		cause.Error(), s.now().UnixNano())
}

func (s *JobStore) Release(ctx context.Context, lease rom.JobLease) error {
	return s.updateLeased(ctx, lease,
		`UPDATE jobs SET status = 'queued', attempts = MAX(attempts - 1, 0), run_at = ?
		 WHERE id = ? AND status = 'running' AND lease_until = ? AND lease_until >= ?`,
		s.now().UnixMilli())
}

func (s *JobStore) Recover(ctx context.Context) (int, error) {
	now := s.now().UnixMilli()
	res, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET status = 'queued', run_at = ?
		 WHERE status = 'running' AND lease_until < ?`, now, now)
	return affected(res, err, "recover jobs")
}

func (s *JobStore) Prune(ctx context.Context, finishedBefore time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM jobs WHERE status IN ('done', 'failed') AND finished < ?`, finishedBefore.UnixNano())
	return affected(res, err, "prune jobs")
}

func (s *JobStore) Get(ctx context.Context, id string) (rom.Job, bool, error) {
	number, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return rom.Job{}, false, nil
	}
	row, err := models.Jobs.Query(sm.Where(models.Jobs.Columns.ID.EQ(bobsqlite.Arg(number)))).One(ctx, s.db)
	if errors.Is(err, sql.ErrNoRows) {
		return rom.Job{}, false, nil
	}
	if err != nil {
		return rom.Job{}, false, fmt.Errorf("get job: %w", err)
	}
	return toJob(row), true, nil
}

func (s *JobStore) List(ctx context.Context) ([]rom.Job, error) {
	rows, err := models.Jobs.Query(sm.OrderBy(models.Jobs.Columns.ID).Desc(), sm.Limit(maxListRows)).All(ctx, s.db)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	jobs := make([]rom.Job, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, toJob(row))
	}
	return jobs, nil
}

func (s *JobStore) mustGet(ctx context.Context, id int64) (rom.Job, error) {
	job, ok, err := s.Get(ctx, strconv.FormatInt(id, 10))
	if err != nil {
		return rom.Job{}, err
	}
	if !ok {
		return rom.Job{}, rom.ErrJobNotFound
	}
	return job, nil
}

func jobNumber(id string) (int64, error) {
	number, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("update job %s: %w", id, rom.ErrJobNotFound)
	}
	return number, nil
}

func (s *JobStore) updateLeased(ctx context.Context, lease rom.JobLease, statement string, args ...any) error {
	number, err := jobNumber(lease.JobID())
	if err != nil {
		return err
	}
	where := []any{number, lease.Until().UnixMilli(), s.now().UnixMilli()}
	res, err := s.db.ExecContext(ctx, statement, append(args[:len(args):len(args)], where...)...)
	rows, err := affected(res, err, fmt.Sprintf("update job %s", lease.JobID()))
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("update job %s: %w", lease.JobID(), ErrLeaseLost)
	}
	return nil
}

func affected(res sql.Result, err error, what string) (int, error) {
	if err != nil {
		return 0, fmt.Errorf("%s: %w", what, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("%s: %w", what, err)
	}
	return int(n), nil
}

func toJob(row *models.Job) rom.Job {
	status, _ := rom.JobStatusFromString(row.Status)
	opts := []rom.JobOption{
		rom.WithJobID(strconv.FormatInt(row.ID, 10)),
		rom.WithJobGameID(row.GameID),
		rom.WithJobTitle(row.Title),
		rom.WithJobStatus(status),
		rom.WithJobDownloaded(row.Downloaded),
		rom.WithJobTotal(row.Total),
		rom.WithJobErrorMessage(row.Error),
		rom.WithJobPath(row.Path),
		rom.WithJobStarted(time.Unix(0, row.Started)),
	}
	if row.Finished > 0 {
		opts = append(opts, rom.WithJobFinished(time.Unix(0, row.Finished)))
	}
	return rom.NewJob(opts...)
}
