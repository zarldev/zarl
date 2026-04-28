package taskrunner

import (
	"context"
	"log/slog"

	"github.com/robfig/cron/v3"
	"github.com/zarldev/zarl/repository"
)

// Scheduler loads recurring tasks from the database and enqueues new task
// instances when their cron expressions fire.
type Scheduler struct {
	tasks  *repository.TaskRepo
	runner *Runner
	cron   *cron.Cron
}

// NewScheduler creates a Scheduler backed by the given repo and runner.
func NewScheduler(tasks *repository.TaskRepo, runner *Runner) *Scheduler {
	return &Scheduler{
		tasks:  tasks,
		runner: runner,
	}
}

// Start loads scheduled tasks from the database and registers a cron entry for
// each one. When an entry fires it creates a one-shot task instance and
// enqueues it for execution.
func (s *Scheduler) Start(ctx context.Context) error {
	s.cron = cron.New()

	scheduled, err := s.tasks.ListScheduled(ctx)
	if err != nil {
		return err
	}

	for _, t := range scheduled {
		_, err := s.cron.AddFunc(t.Schedule, func() {
			instance, err := s.tasks.Create(ctx, t.Prompt, t.PersonName, t.SessionID, "", t.ProfileName, "", t.MaxIterations)
			if err != nil {
				slog.Error("scheduler: create task instance", "schedule_id", t.ID, "err", err)
				return
			}
			slog.Info("scheduler: task fired", "schedule_id", t.ID, "instance_id", instance.ID)
			s.runner.Enqueue(repository.TaskID(instance.ID))
		})
		if err != nil {
			slog.Error("scheduler: add cron entry", "id", t.ID, "schedule", t.Schedule, "err", err)
			continue
		}
		slog.Info("scheduler: registered entry", "id", t.ID, "schedule", t.Schedule)
	}

	s.cron.Start()
	return nil
}

// Reload stops the scheduler and restarts it with fresh data from the database.
// Call this after a new scheduled task is added.
func (s *Scheduler) Reload(ctx context.Context) {
	if s.cron != nil {
		s.cron.Stop()
	}
	if err := s.Start(ctx); err != nil {
		slog.Error("scheduler: reload", "err", err)
	}
}

// Stop halts the scheduler, waiting for any running jobs to complete.
func (s *Scheduler) Stop() {
	if s.cron != nil {
		s.cron.Stop()
	}
}
