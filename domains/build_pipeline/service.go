package build_pipeline

import (
	"bufio"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/repositories"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type ServiceImpl struct {
	repo          repositories.JobRepository
	envSvc        envv1.Service
	projectSvc    projectv1.Service
	runnerFactory func(ctx context.Context, host envv1.HostConnectionSpec) (ports.ProcessRunner, error)
	bus           events.Publisher

	mu          sync.Mutex
	boardLocks  map[string]chan struct{} // Per-board concurrency limit = 1
	cancelFuncs map[string]context.CancelFunc
}

func NewService(
	repo repositories.JobRepository,
	envSvc envv1.Service,
	projectSvc projectv1.Service,
	runnerFactory func(ctx context.Context, host envv1.HostConnectionSpec) (ports.ProcessRunner, error),
	bus events.Publisher,
) v1.Service {
	return &ServiceImpl{
		repo:          repo,
		envSvc:        envSvc,
		projectSvc:    projectSvc,
		runnerFactory: runnerFactory,
		bus:           bus,
		boardLocks:    make(map[string]chan struct{}),
		cancelFuncs:   make(map[string]context.CancelFunc),
	}
}

func (s *ServiceImpl) acquireBoardSlot(boardID string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.boardLocks[boardID]
	if !ok {
		ch = make(chan struct{}, 1)
		s.boardLocks[boardID] = ch
	}
	return ch
}

func (s *ServiceImpl) StartBuild(ctx context.Context, cmd v1.StartBuildCmd) (v1.BuildJob, error) {
	hostSpec, err := s.envSvc.GetHostConnectionSpec(ctx, cmd.HostID)
	if err != nil {
		return v1.BuildJob{}, err
	}
	snap, err := s.projectSvc.ResolveBuildSpec(ctx, cmd.ProjectID)
	if err != nil {
		return v1.BuildJob{}, err
	}

	jobID := fmt.Sprintf("build-%d", time.Now().UnixNano())
	job := v1.BuildJob{
		ID:           jobID,
		ProjectID:    cmd.ProjectID,
		BoardID:      snap.Board.ID,
		HostID:       hostSpec.ID,
		Status:       v1.StatusQueued,
		CurrentStage: "queued",
		Snapshot:     snap,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.repo.Save(job); err != nil {
		return v1.BuildJob{}, err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancelFuncs[jobID] = cancel
	s.mu.Unlock()

	go s.executeJob(runCtx, job, hostSpec)
	return job, nil
}

func (s *ServiceImpl) executeJob(ctx context.Context, job v1.BuildJob, hostSpec envv1.HostConnectionSpec) {
	slot := s.acquireBoardSlot(job.BoardID)
	slot <- struct{}{}
	defer func() {
		<-slot
		s.mu.Lock()
		delete(s.cancelFuncs, job.ID)
		s.mu.Unlock()
	}()

	job.Status = v1.StatusRunning
	job.CurrentStage = "fetch"
	_ = s.repo.Save(job)
	s.emitLog(ctx, job.ID, fmt.Sprintf(">>> Starting build %s on %s for %s %s %s",
		job.ID, hostSpec.Address, job.Snapshot.Board.Arch, strings.ToLower(job.Snapshot.Stack.Name), job.Snapshot.ResolvedVersion))

	runner, err := s.runnerFactory(ctx, hostSpec)
	if err != nil {
		s.failJob(ctx, job, err.Error())
		return
	}

	stages := []struct {
		name string
		cmd  string
		args []string
	}{
		{"fetch", "echo", []string{"Resolving source " + job.Snapshot.Source.URI}},
		{"config", "echo", []string{"Applying Kconfig diffs and fragments"}},
		{"dtb", "echo", []string{"Compiling device tree overlay for " + job.Snapshot.Board.ID}},
		{"boot", "echo", []string{"Packaging bootloader " + job.Snapshot.Bootloader}},
		{"link", "echo", []string{"Linking final image for " + job.Snapshot.Board.Name}},
	}

	for _, st := range stages {
		if ctx.Err() != nil {
			job.Status = v1.StatusCanceled
			now := time.Now().UTC()
			job.FinishedAt = &now
			_ = s.repo.Save(job)
			return
		}
		job.CurrentStage = st.name
		_ = s.repo.Save(job)

		handle, err := runner.Start(ctx, ports.ExecSpec{
			Command:     st.cmd,
			Args:        st.args,
			WorkDir:     hostSpec.WorkspaceRoot,
			ContainerID: hostSpec.ContainerImage,
		})
		if err != nil {
			s.failJob(ctx, job, err.Error())
			return
		}

		scanner := bufio.NewScanner(handle.Stdout())
		for scanner.Scan() {
			s.emitLog(ctx, job.ID, fmt.Sprintf("[%s] %s", st.name, scanner.Text()))
		}
		if err := handle.Wait(); err != nil {
			s.failJob(ctx, job, err.Error())
			return
		}
	}

	cleanStack := strings.ToLower(job.Snapshot.Stack.Name)
	summary := fmt.Sprintf("success to build %s %s %s image", job.Snapshot.Board.Arch, cleanStack, job.Snapshot.ResolvedVersion)

	now := time.Now().UTC()
	job.Status = v1.StatusSucceeded
	job.CurrentStage = "done"
	job.SummaryMsg = summary
	job.FinishedAt = &now
	_ = s.repo.Save(job)

	s.emitLog(ctx, job.ID, "✔ "+summary)
	if s.bus != nil {
		_ = s.bus.Publish(ctx, events.DomainEvent{
			ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			Topic:       "BuildCompleted",
			AggregateID: job.ID,
			OccurredAt:  now,
			Payload:     job,
		})
	}
}

func (s *ServiceImpl) failJob(ctx context.Context, job v1.BuildJob, reason string) {
	now := time.Now().UTC()
	job.Status = v1.StatusFailed
	job.ErrorMsg = reason
	job.FinishedAt = &now
	_ = s.repo.Save(job)
	s.emitLog(ctx, job.ID, "✖ Build failed: "+reason)
	if s.bus != nil {
		_ = s.bus.Publish(ctx, events.DomainEvent{
			ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			Topic:       "BuildFailed",
			AggregateID: job.ID,
			OccurredAt:  now,
			Payload:     job,
		})
	}
}

func (s *ServiceImpl) emitLog(ctx context.Context, buildID, line string) {
	if s.bus == nil {
		return
	}
	_ = s.bus.Publish(ctx, events.DomainEvent{
		ID:          fmt.Sprintf("log-%d", time.Now().UnixNano()),
		Topic:       "BuildLogChunk",
		AggregateID: buildID,
		OccurredAt:  time.Now().UTC(),
		Payload:     line,
	})
}

func (s *ServiceImpl) CancelBuild(_ context.Context, buildID string) error {
	s.mu.Lock()
	cancel, ok := s.cancelFuncs[buildID]
	s.mu.Unlock()
	if ok {
		cancel()
	}
	return nil
}

func (s *ServiceImpl) GetBuildJob(_ context.Context, buildID string) (v1.BuildJob, error) {
	return s.repo.Get(buildID)
}

func (s *ServiceImpl) ListBuildJobs(_ context.Context, limit int) ([]v1.BuildJob, error) {
	return s.repo.List(limit)
}