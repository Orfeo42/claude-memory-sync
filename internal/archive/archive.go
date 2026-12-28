package archive

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storelinks"
)

type archiveError string

func (e archiveError) Error() string { return string(e) }

const ErrMalformedHeader archiveError = "malformed archive header"

type Reason string

const (
	ReasonSuperseded Reason = "superseded"
	ReasonExpired    Reason = "expired"
	ReasonLifted     Reason = "lifted"
	ReasonUnused     Reason = "unused"
	ReasonDuplicate  Reason = "duplicate"
)

type Record struct {
	Project string
	File    string
	Reason  Reason
	Detail  string
	RunID   string
	At      time.Time
}

const (
	noteExtension = ".md"

	headerStart = "<!-- archived\n"
	headerEnd   = "-->\n"
	shaPrefix   = "sha256: "

	reasonPrefix = "reason: "
	detailPrefix = "detail: "
	runPrefix    = "run: "
	atPrefix     = "at: "
)

func Path(project, file string) string {
	return layout.ArchivedNote(project, file)
}

type Moved struct {
	Changed     []string
	Replacement storelinks.Replacement
}

func ReplacementOf(rec Record, content []byte) storelinks.Replacement {
	successor := layout.Note(rec.Project, rec.Detail)
	targets := map[Reason]string{ReasonLifted: rec.Detail, ReasonSuperseded: successor, ReasonDuplicate: successor}
	return storelinks.Replacement{Project: rec.Project, Names: storelinks.Names(rec.File, content), Target: targets[rec.Reason]}
}

func Replacements(workDir string) ([]storelinks.Replacement, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	archived, err := fs.Glob(root.FS(), layout.ArchivedNote("*", "*"+noteExtension))
	if err != nil {
		return nil, domain.Error(err, "list archive failed")
	}
	slices.Sort(archived)

	var replacements []storelinks.Replacement
	records := map[string]int{}
	for _, p := range archived {
		data, err := root.ReadFile(p)
		if err != nil {
			return nil, domain.Error(err, "read archive entry failed", slog.String("path", p))
		}
		rec, recErr := Read(data)
		body, bodyErr := Body(data)
		err = errors.Join(recErr, bodyErr)
		if errors.Is(err, ErrMalformedHeader) {
			continue
		}
		if err != nil {
			return nil, domain.WrapError(err, slog.String("path", p))
		}
		place := layout.Classify(p)
		rec.Project, rec.File = place.Project, place.File
		replacement := ReplacementOf(rec, body)
		for _, name := range replacement.Names {
			records[name]++
		}
		replacements = append(replacements, replacement)
	}
	return slices.DeleteFunc(replacements, func(replacement storelinks.Replacement) bool {
		shared := slices.ContainsFunc(replacement.Names, func(name string) bool { return records[name] > 1 })
		return shared || replacement.Target == ""
	}), nil
}

func Move(workDir string, rec Record) (Moved, error) {
	if err := validate(rec); err != nil {
		return Moved{}, err
	}

	source := filepath.Join(workDir, filepath.FromSlash(layout.Note(rec.Project, rec.File)))
	info, err := os.Lstat(source)
	if os.IsNotExist(err) {
		return Moved{}, domain.Error(domain.ErrNotFound, "memory entry to archive missing", slog.String("path", source))
	}
	if err != nil {
		return Moved{}, domain.Error(err, "stat memory entry failed")
	}
	if !info.Mode().IsRegular() {
		return Moved{}, domain.Error(domain.ErrNotFound, "memory entry to archive is not a regular file", slog.String("path", source))
	}

	content, err := os.ReadFile(source)
	if err != nil {
		return Moved{}, domain.Error(err, "read memory entry failed")
	}

	sum := sha256.Sum256(content)
	header := headerStart +
		reasonPrefix + string(rec.Reason) + "\n" +
		detailPrefix + oneLine(rec.Detail) + "\n" +
		runPrefix + oneLine(rec.RunID) + "\n" +
		atPrefix + rec.At.UTC().Format(time.RFC3339) + "\n" +
		shaPrefix + hex.EncodeToString(sum[:]) + "\n" +
		headerEnd

	root, err := os.OpenRoot(workDir)
	if err != nil {
		return Moved{}, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	target := Path(rec.Project, rec.File)
	if err := root.MkdirAll(path.Dir(target), 0o750); err != nil {
		return Moved{}, domain.Error(err, "create archive directory failed")
	}
	if err := root.WriteFile(target, append([]byte(header), content...), 0o600); err != nil {
		return Moved{}, domain.Error(err, "write archive entry failed")
	}
	if err := os.Remove(source); err != nil {
		return Moved{}, domain.Error(err, "remove archived source failed")
	}

	replacement := ReplacementOf(rec, content)
	changed, err := storelinks.Follow(workDir, []storelinks.Replacement{replacement})
	return Moved{Changed: changed, Replacement: replacement}, err
}

func Known(workDir, project, file string, same func(rec Record, body []byte) bool) (bool, error) {
	data, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(Path(project, file))))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, domain.Error(err, "read archive entry failed")
	}

	rec, recErr := Read(data)
	body, bodyErr := Body(data)
	if err := errors.Join(recErr, bodyErr); err != nil {
		return false, domain.WrapError(err, slog.String("project", project), slog.String("file", file))
	}
	return same(rec, body), nil
}

func splitHeader(data string) (string, string, error) {
	rest, ok := strings.CutPrefix(data, headerStart)
	if !ok {
		return "", "", ErrMalformedHeader
	}
	block, body, ok := strings.Cut(rest, headerEnd)
	if !ok {
		return "", "", ErrMalformedHeader
	}
	return headerStart + block + headerEnd, body, nil
}

func Body(data []byte) ([]byte, error) {
	header, body, err := splitHeader(string(data))
	if err != nil {
		return nil, err
	}
	if err := checkHeaderSHA(header); err != nil {
		return nil, err
	}
	return []byte(body), nil
}

func WithBody(data, body []byte) ([]byte, error) {
	header, _, err := splitHeader(string(data))
	if err != nil {
		return nil, err
	}
	if err := checkHeaderSHA(header); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	lines := strings.Split(header, "\n")
	for i, line := range lines {
		if value, found := strings.CutPrefix(line, shaPrefix); found && value != "" {
			lines[i] = shaPrefix + hex.EncodeToString(sum[:])
			break
		}
	}
	return append([]byte(strings.Join(lines, "\n")), body...), nil
}

func WithDetail(data []byte, detail string) ([]byte, error) {
	header, body, err := splitHeader(string(data))
	if err != nil {
		return nil, err
	}
	lines := strings.Split(header, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, detailPrefix) {
			lines[i] = detailPrefix + oneLine(detail)
			break
		}
	}
	return []byte(strings.Join(lines, "\n") + body), nil
}

func Read(data []byte) (Record, error) {
	header, _, err := splitHeader(string(data))
	if err != nil {
		return Record{}, err
	}
	var rec Record
	for _, line := range strings.Split(header, "\n") {
		if value, found := strings.CutPrefix(line, reasonPrefix); found {
			rec.Reason = Reason(value)
		}
		if value, found := strings.CutPrefix(line, detailPrefix); found {
			rec.Detail = value
		}
		if value, found := strings.CutPrefix(line, runPrefix); found {
			rec.RunID = value
		}
		if value, found := strings.CutPrefix(line, atPrefix); found {
			at, err := time.Parse(time.RFC3339, value)
			if err != nil {
				return Record{}, domain.Error(ErrMalformedHeader, "parse archive time failed", slog.String("value", value))
			}
			rec.At = at
		}
	}
	return rec, nil
}

func checkHeaderSHA(data string) error {
	rest, ok := strings.CutPrefix(data, headerStart)
	if !ok {
		return ErrMalformedHeader
	}
	block, _, ok := strings.Cut(rest, headerEnd)
	if !ok {
		return ErrMalformedHeader
	}
	for _, line := range strings.Split(block, "\n") {
		if value, found := strings.CutPrefix(line, shaPrefix); found && value != "" {
			return nil
		}
	}
	return ErrMalformedHeader
}

func validate(rec Record) error {
	if !singleSegment(rec.Project) {
		return domain.Error(domain.ErrValidation, "invalid archive project", slog.String("project", rec.Project))
	}
	if !singleSegment(rec.File) || !strings.HasSuffix(rec.File, noteExtension) {
		return domain.Error(domain.ErrValidation, "invalid archive file", slog.String("file", rec.File))
	}
	switch rec.Reason {
	case ReasonSuperseded, ReasonExpired, ReasonLifted, ReasonUnused, ReasonDuplicate:
		return nil
	}
	return domain.Error(domain.ErrValidation, "invalid archive reason", slog.String("reason", string(rec.Reason)))
}

func singleSegment(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\\x00")
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(s, "-->", "- >")
}
