package synthsettings

import (
	"context"
	"log/slog"
	"slices"
	"strconv"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/settings"
	"claude-memory-sync/internal/synclist"
)

const maxIntParam = 1000000

const (
	modelSonnet = "sonnet"
	modelOpus   = "opus"
	modelHaiku  = "haiku"
)

const (
	ParamExtractRetentionDays = "extract_retention_days"
	ParamRepeatMinSessions    = "repeat_min_sessions"
)

const (
	sectionModels        = "Models"
	sectionDream         = "Dream"
	sectionNotifications = "Notifications"
	sectionSync          = "Sync"
	sectionSessions      = "Sessions"
)

type paramDef struct {
	key         string
	title       string
	section     string
	def         string
	kind        ParamKind
	description string
	allowZero   bool
}

func paramCatalog() []paramDef {
	return []paramDef{
		{key: flows.ParamSynthModel, title: "Synthesis model", section: sectionModels, def: modelSonnet, kind: KindModel, description: "Model used for synthesis and drafting steps."},
		{key: flows.ParamFidelityModel, title: "Fidelity check model", section: sectionModels, def: modelHaiku, kind: KindModel, description: "Model used for cheap fidelity and judgment checks."},
		{key: flows.ParamLessonsModel, title: "Lessons model", section: sectionModels, def: modelOpus, kind: KindModel, description: "Model that reads the sessions for lessons, one call per batch. A larger model costs more per call."},
		{key: flows.ParamHabitsMarkModel, title: "Correction search model", section: sectionModels, def: modelSonnet, kind: KindModel, description: "Model that picks the messages where you corrected the assistant, one call per batch."},
		{key: flows.ParamHabitsSortModel, title: "Habit sorting model", section: sectionModels, def: modelOpus, kind: KindModel, description: "Model that sorts the corrections into habits. A larger model costs more per call."},
		{key: flows.ParamHabitsReviewModel, title: "Habit review model", section: sectionModels, def: modelOpus, kind: KindModel, description: "Model that looks for missing habits and unclear definitions twice a month. It is asked three times and only what at least two answers share is suggested."},
		{key: flows.ParamDreamArchiveMaxPercent, title: "Archive limit per project (%)", section: sectionDream, def: "20", kind: KindInt, description: "Largest share of a project's entries, in percent, that one dream run may archive. A project over it is skipped and reported."},
		{key: flows.ParamSkillReviewDays, title: flows.SkillReviewDaysTitle, section: sectionDream, def: "7", kind: KindInt, description: "Fewest days between two reviews of the global skills (merge, split, generalise, retire). Each review sends its suggestions as proposals."},
		{key: flows.ParamNotifyURL, title: "Notification URL", section: sectionNotifications, def: "", kind: KindURL, description: "URL that receives a JSON POST when a run fails or ends partially, after every dream run, and when a habit review has suggestions. Empty turns notifications off."},
		{key: flows.ParamSyncInclude, title: "Paths to take in", section: sectionSync, def: synclist.JoinLines(synclist.DefaultServer().Include), kind: KindLines, description: "Paths of the knowledge base the server takes in from the machines, works on and sends back, one pattern per line. Patterns match by path segment: global/skills covers the whole folder, * stays inside one segment."},
		{key: flows.ParamSyncExclude, title: "Paths to leave out", section: sectionSync, def: synclist.JoinLines(synclist.DefaultServer().Exclude), kind: KindLines, description: "Paths left out even when sync_include matches them, one pattern per line. A machine may still send them; the server stores them and does not use them."},
		{key: ParamExtractRetentionDays, title: "Keep sessions for (days)", section: sectionSessions, def: "90", kind: KindInt, description: "Days a session sent by a machine stays on the server after its last activity. Older ones are deleted every night. What was learned from them stays, and so does the text of corrections, which you can delete under Activity, Habits."},
		{key: ParamRepeatMinSessions, title: "Show as repeated from (sessions)", section: sectionSessions, def: "3", kind: KindInt, description: "Fewest sessions in which the same error or command sequence must appear before it is listed under Activity, Repeated. Below 2 counts as 2."},
		{key: flows.ParamLessonsMaxCalls, title: "Most lesson calls per run", section: sectionSessions, def: "5", kind: KindInt, allowZero: true, description: "Most batches of sessions one lessons run reads with the lessons model, each followed by at most one check call. The rest waits for the next run; 0 asks nothing."},
		{key: flows.ParamHabitsMaxCalls, title: "Most correction batches per run", section: sectionSessions, def: "10", kind: KindInt, allowZero: true, description: "Most batches of messages one habits run reads, each followed by the calls that sort its corrections. The rest waits for the next run; 0 asks nothing."},
	}
}

func findParam(key string) (paramDef, error) {
	for _, def := range paramCatalog() {
		if def.key == key {
			return def, nil
		}
	}
	return paramDef{}, domain.Error(domain.ErrValidation, "unknown param", slog.String("key", key))
}

func validInt(value string) bool {
	n, err := strconv.ParseUint(value, 10, 32)
	return err == nil && n > 0 && n <= maxIntParam
}

func paramValidators() map[ParamKind]func(string) bool {
	return map[ParamKind]func(string) bool{
		KindModel: func(v string) bool { return slices.Contains([]string{modelSonnet, modelOpus, modelHaiku}, v) },
		KindInt:   validInt,
		KindURL:   func(v string) bool { return v == "" || notify.ValidateURL(v) == nil },
		KindLines: func(v string) bool { return synclist.Rules{Include: synclist.ParseLines(v)}.Validate() == nil },
	}
}

func (d paramDef) validate(value string) error {
	valid, known := paramValidators()[d.kind]
	if !known || !valid(value) && (!d.allowZero || value != "0") {
		return domain.Error(domain.ErrValidation, "invalid param value", slog.String("key", d.key), slog.String("kind", string(d.kind)))
	}
	return nil
}

func (d paramDef) build(override settings.Setting, overridden bool) Param {
	p := Param{Key: d.key, Title: d.title, Section: d.section, Value: d.def, Default: d.def, Kind: d.kind, Description: d.description}
	if overridden {
		p.Value = *override.Value
		p.Overridden = true
	}
	return p
}

func (s *Service) Param(ctx context.Context, key string) (string, error) {
	def, err := findParam(key)
	if err != nil {
		return "", err
	}
	override, overridden, err := s.lookup(ctx, paramPrefix+key)
	if err != nil {
		return "", err
	}
	return def.build(override, overridden).Value, nil
}

func (s *Service) Params(ctx context.Context) ([]Param, error) {
	byKey, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	params := make([]Param, 0, len(paramCatalog()))
	for _, def := range paramCatalog() {
		override, overridden := byKey[paramPrefix+def.key]
		params = append(params, def.build(override, overridden))
	}
	return params, nil
}

func (s *Service) SetParam(ctx context.Context, key, value string) (Param, error) {
	def, err := findParam(key)
	if err != nil {
		return Param{}, err
	}
	if err := def.validate(value); err != nil {
		return Param{}, err
	}
	override, err := s.put(ctx, paramPrefix+key, value)
	if err != nil {
		return Param{}, err
	}
	override.Value = &value
	return def.build(override, true), nil
}

func (s *Service) ResetParam(ctx context.Context, key string) (Param, error) {
	def, err := findParam(key)
	if err != nil {
		return Param{}, err
	}
	if err := s.remove(ctx, paramPrefix+key); err != nil {
		return Param{}, err
	}
	return def.build(settings.Setting{}, false), nil
}
