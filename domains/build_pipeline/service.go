package build_pipeline

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/entities"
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
	artifactsSvc  artifactsv1.Service
	runnerFactory func(ctx context.Context, host envv1.HostConnectionSpec) (ports.ProcessRunner, error)
	bus           events.Publisher

	mu          sync.Mutex
	boardLocks  map[string]chan struct{}
	cancelFuncs map[string]context.CancelFunc
}

func NewService(
	repo repositories.JobRepository,
	envSvc envv1.Service,
	projectSvc projectv1.Service,
	artifactsSvc artifactsv1.Service,
	runnerFactory func(ctx context.Context, host envv1.HostConnectionSpec) (ports.ProcessRunner, error),
	bus events.Publisher,
) v1.Service {
	return &ServiceImpl{
		repo:          repo,
		envSvc:        envSvc,
		projectSvc:    projectSvc,
		artifactsSvc:  artifactsSvc,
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

	ws, err := entities.PrepareBuildWorkspace(hostSpec.WorkspaceRoot, job.ID, job.Snapshot)
	if err != nil {
		s.failJob(ctx, job, "workspace prep failed: "+err.Error())
		return
	}

	s.emitLog(ctx, job.ID, fmt.Sprintf(">>> Starting build %s in %s for %s %s %s",
		job.ID, ws.WorkDir, job.Snapshot.Board.Arch, strings.ToLower(job.Snapshot.Stack.Name), job.Snapshot.ResolvedVersion))

	runner, err := s.runnerFactory(ctx, hostSpec)
	if err != nil {
		s.failJob(ctx, job, err.Error())
		return
	}

	for _, st := range ws.Stages {
		if ctx.Err() != nil {
			job.Status = v1.StatusCanceled
			now := time.Now().UTC()
			job.FinishedAt = &now
			_ = s.repo.Save(job)
			return
		}
		job.CurrentStage = st.Name
		_ = s.repo.Save(job)

		stageDir := st.WorkDir
		if stageDir == "" {
			stageDir = ws.WorkDir
		}

		execCmd := st.Command
		execArgs := st.Args
		if hostSpec.ContainerImage != "" {
			execCmd = "docker"
			execArgs = append([]string{
				"run", "--rm",
				"-v", ws.WorkDir + ":/work",
				"-v", stageDir + ":" + stageDir,
				"-w", stageDir,
				hostSpec.ContainerImage,
				st.Command,
			}, st.Args...)
		}

		handle, err := runner.Start(ctx, ports.ExecSpec{
			Command: execCmd,
			Args:    execArgs,
			WorkDir: stageDir,
		})
		if err != nil {
			s.failJob(ctx, job, err.Error())
			return
		}

		combined := io.MultiReader(handle.Stdout(), handle.Stderr())
		scanner := bufio.NewScanner(combined)
		for scanner.Scan() {
			s.emitLog(ctx, job.ID, fmt.Sprintf("[%s] %s", st.Name, scanner.Text()))
		}
		if err := handle.Wait(); err != nil {
			s.failJob(ctx, job, err.Error())
			return
		}
	}

	if s.artifactsSvc != nil {
		manifest, err := s.artifactsSvc.PublishArtifact(ctx, artifactsv1.PublishArtifactCmd{
			BuildID:       job.ID,
			BoardID:       job.Snapshot.Board.ID,
			BoardName:     job.Snapshot.Board.Name,
			Arch:          job.Snapshot.Board.Arch,
			KernelLabel:   fmt.Sprintf("%s %s", job.Snapshot.Stack.Name, job.Snapshot.ResolvedVersion),
			Bootloader:    job.Snapshot.Bootloader,
			FileName:      ws.OutputFileName,
			SourceFile:    ws.OutputBinary,
			SigningKeyRef: job.Snapshot.SigningKeyRef,
		})
		if err != nil {
			s.failJob(ctx, job, "artifact publish failed: "+err.Error())
			return
		}
		s.emitLog(ctx, job.ID, fmt.Sprintf("[artifact] Published %s (ID: %s, SHA-256: %s)", manifest.FileName, manifest.ID, manifest.SHA256[:16]))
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