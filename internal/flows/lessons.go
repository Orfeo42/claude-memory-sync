package flows

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/lessons"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/workrepo"
)

const (
	lessonsExtractPrompt = "lessons-extract"
	lessonsCheckPrompt   = "lessons-check"
	lessonsCommitPrefix  = "lesson: "
	lessonsReasonLead    = "Said in a session: "
	lessonsNoteExt       = ".md"

	lessonsSubjectMaxRunes = 72
	lessonsFirstSuffix     = 2
)

type lessonsWork struct {
	planned lessons.Planned
	limit   int
}

type lessonsPick struct {
	Batches    int                 `json:"batches"`
	Limit      int                 `json:"limit"`
	Unreadable int                 `json:"unreadable"`
	Planned    []lessonsPickedPart `json:"planned"`
}

type lessonsPickedPart struct {
	Project  string `json:"project"`
	Batches  int    `json:"batches"`
	Sessions int    `json:"sessions"`
}

type lessonsFound struct {
	parsed  lessons.Parsed
	covered map[string]string
}

type lessonsReport struct {
	Saved   []string          `json:"saved"`
	Known   []lessonsCovered  `json:"known"`
	Dropped []lessons.Dropped `json:"dropped"`
}

type lessonsCovered struct {
	Name string `json:"name"`
	By   string `json:"by"`
}

func (r *Runner) lessons(ctx context.Context, x *run) error {
	if err := x.step(ctx, stepEnsureWork, r.intakeEnsureWork); err != nil {
		return err
	}

	var work lessonsWork
	err := x.step(ctx, stepPickSessions, func(ctx context.Context) (string, error) {
		var err error
		work, err = r.lessonsPlan(ctx)
		if err != nil {
			return "", err
		}
		x.count("sessions_unreadable", work.planned.Unreadable)

		report := lessonsPick{Batches: len(work.planned.Batches), Limit: work.limit, Unreadable: work.planned.Unreadable, Planned: []lessonsPickedPart{}}
		parts := map[string]int{}
		for _, batch := range work.planned.Batches {
			index, listed := parts[batch.Project]
			if !listed {
				index = len(report.Planned)
				parts[batch.Project] = index
				report.Planned = append(report.Planned, lessonsPickedPart{Project: batch.Project})
			}
			report.Planned[index].Batches++
			report.Planned[index].Sessions += batch.Sessions
		}
		out, err := json.Marshal(report)
		if err != nil {
			return "", domain.Error(err, "encode lessons plan failed")
		}
		return string(out), nil
	})
	if err != nil {
		return err
	}

	return r.lessonsBatches(ctx, x, work)
}

func (r *Runner) lessonsPlan(ctx context.Context) (lessonsWork, error) {
	read, err := r.deps.Progress.Load()
	if err != nil {
		return lessonsWork{}, err
	}
	raw, err := r.deps.Settings.Param(ctx, ParamLessonsMaxCalls)
	if err != nil {
		return lessonsWork{}, domain.WrapError(err, slog.String("param", ParamLessonsMaxCalls))
	}
	limit, err := strconv.Atoi(raw)
	if err != nil {
		return lessonsWork{}, domain.Error(domain.ErrValidation, "lessons_max_calls is not an integer", slog.String("value", raw))
	}
	planned, err := lessons.Plan(ctx, r.deps.Sessions, read)
	if err != nil {
		return lessonsWork{}, err
	}
	return lessonsWork{planned: planned, limit: limit}, r.deps.Progress.Advance(planned.Empty)
}

func (r *Runner) lessonsBatches(ctx context.Context, x *run, work lessonsWork) error {
	failed := map[string]bool{}
	noted := map[string]bool{}
	asked := 0
	for _, batch := range work.planned.Batches {
		name := stepLessonsPrefix + batch.Project
		if failed[batch.Project] {
			if noted[batch.Project] {
				continue
			}
			noted[batch.Project] = true
			if err := x.mark(ctx, name, "an earlier part of this project failed; these sessions are read again next run"); err != nil {
				return err
			}
			continue
		}
		if asked >= work.limit {
			break
		}
		asked++
		err := x.step(ctx, name, func(ctx context.Context) (string, error) {
			return r.lessonsBatch(ctx, x, batch)
		})
		if err != nil && ctx.Err() != nil {
			return domain.Error(ctx.Err(), "lessons cancelled")
		}
		failed[batch.Project] = err != nil
	}
	x.count("batches_waiting", len(work.planned.Batches)-asked)
	return nil
}

func (r *Runner) lessonsBatch(ctx context.Context, x *run, batch lessons.Batch) (string, error) {
	known, err := lessons.ReadKnown(r.cfg.WorkDir, batch.Project)
	if err != nil {
		return "", err
	}
	found, err := r.lessonsFind(ctx, x, batch, known)
	if err != nil {
		return "", domain.WrapError(err, slog.String("project", batch.Project))
	}

	report := lessonsReport{Saved: []string{}, Known: []lessonsCovered{}, Dropped: append([]lessons.Dropped{}, found.parsed.Dropped...)}
	for _, lesson := range found.parsed.Lessons {
		if by, ok := found.covered[lesson.Name]; ok {
			report.Known = append(report.Known, lessonsCovered{Name: lesson.Name, By: by})
			x.count("lessons_known", 1)
			continue
		}
		name, err := r.lessonsSave(ctx, x, batch.Project, lesson)
		if err != nil {
			return "", err
		}
		report.Saved = append(report.Saved, name)
		x.count("learned", 1)
	}

	if err := r.deps.Progress.Advance(batch.Read); err != nil {
		return "", err
	}
	x.count("sessions", batch.Sessions)
	if err := workrepo.Push(ctx, r.cfg.WorkDir, r.cfg.Lock); err != nil {
		return "", err
	}

	out, err := json.Marshal(report)
	if err != nil {
		return "", domain.Error(err, "encode lessons result failed", slog.String("project", batch.Project))
	}
	return string(out), nil
}

func (r *Runner) lessonsFind(ctx context.Context, x *run, batch lessons.Batch, known lessons.Known) (lessonsFound, error) {
	input := "KNOWN:\n" + known.Titles() + "\n\nSESSIONS:\n" + batch.Text
	answer, err := x.askSchema(ctx, lessonsExtractPrompt, ParamLessonsModel, input, lessons.ExtractSchema)
	if err != nil {
		return lessonsFound{}, err
	}
	parsed, err := lessons.Parse(answer, batch.Text)
	if err != nil {
		return lessonsFound{}, err
	}
	x.count("lessons_found", len(parsed.Lessons)+len(parsed.Dropped))
	x.count("lessons_dropped", len(parsed.Dropped))
	if len(parsed.Lessons) == 0 {
		return lessonsFound{parsed: parsed}, nil
	}

	check := lessons.NewCheck(parsed.Lessons, known)
	schema, err := check.Schema()
	if err != nil {
		return lessonsFound{}, err
	}
	answer, err = x.askSchema(ctx, lessonsCheckPrompt, ParamSynthModel, check.Input(), schema)
	if err != nil {
		return lessonsFound{}, err
	}
	covered, err := check.Parse(answer)
	if err != nil {
		return lessonsFound{}, err
	}
	return lessonsFound{parsed: parsed, covered: covered}, nil
}

func (r *Runner) lessonsSave(ctx context.Context, x *run, project string, lesson lessons.Lesson) (string, error) {
	subject := []rune(lesson.Description)
	if len(subject) > lessonsSubjectMaxRunes {
		subject = subject[:lessonsSubjectMaxRunes]
	}

	var rel, sha string
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		name, err := r.lessonsFreeName(project, lesson.Name)
		if err != nil {
			return err
		}
		lesson.Name = name
		rel = layout.Note(project, name+lessonsNoteExt)

		root, err := os.OpenRoot(r.cfg.WorkDir)
		if err != nil {
			return domain.Error(err, "open work directory failed")
		}
		defer root.Close()

		err = root.MkdirAll(path.Dir(rel), 0o700)
		if err == nil {
			err = root.WriteFile(rel, lesson.Note(), 0o600)
		}
		if err != nil {
			err = domain.Error(err, "write lesson note failed", slog.String("path", rel))
		}
		if err == nil {
			sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, lessonsCommitPrefix+string(subject), []string{rel})
		}
		if err == nil {
			return nil
		}
		return r.dreamAbort(ctx, err)
	})
	if err != nil {
		return "", domain.WrapError(err, slog.String("project", project))
	}

	err = r.recordChange(ctx, x, client.CreateChangeRequest{
		Kind:      changes.KindLearned,
		Reason:    lessonsReasonLead + lesson.Evidence,
		Summary:   lesson.Description,
		Paths:     []string{rel},
		CommitSHA: sha,
	})
	if err != nil {
		return "", err
	}
	return lesson.Name, nil
}

func (r *Runner) lessonsFreeName(project, wanted string) (string, error) {
	name := wanted
	for suffix := lessonsFirstSuffix; ; suffix++ {
		rel := layout.Note(project, name+lessonsNoteExt)
		_, err := os.Stat(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(rel)))
		if errors.Is(err, os.ErrNotExist) {
			return name, nil
		}
		if err != nil {
			return "", domain.Error(err, "check note name failed", slog.String("path", rel))
		}
		name = wanted + "-" + strconv.Itoa(suffix)
	}
}
