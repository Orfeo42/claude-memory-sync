package syncstatus

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/synclist"
)

const (
	mainRef     = "refs/heads/main"
	sampleLimit = 20
)

type Patterns struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

type Root struct {
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Kind    string   `json:"kind"`
	Send    Patterns `json:"send"`
	Receive Patterns `json:"receive"`
}

type Lists struct {
	Conflict string `json:"conflict"`
	Roots    []Root `json:"roots"`
}

type Access struct {
	ID        string     `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	RotatedAt *time.Time `json:"rotated_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}

type Machine struct {
	ID           string     `json:"id"`
	LastPush     *time.Time `json:"last_push"`
	HasLists     bool       `json:"has_lists"`
	Lists        *Lists     `json:"lists,omitempty"`
	Sent         int        `json:"sent"`
	Unused       int        `json:"unused"`
	UnusedSample []string   `json:"unused_sample"`
	Access       *Access    `json:"access"`
}

type Source struct {
	ReposDir string
	Registry machines.Store
}

func AccessOf(machine machines.Machine) Access {
	return Access{ID: machine.ID, CreatedAt: machine.CreatedAt, RotatedAt: machine.RotatedAt, RevokedAt: machine.RevokedAt}
}

func (s Source) Machines(ctx context.Context, rules synclist.Rules) ([]Machine, error) {
	repoMachines, err := Machines(ctx, s.ReposDir, rules)
	if err != nil {
		return nil, err
	}
	registered, err := s.Registry.List(ctx)
	if err != nil {
		return nil, err
	}

	indexByName := map[string]int{}
	for i, machine := range repoMachines {
		indexByName[machine.ID] = i
	}
	for _, entry := range registered {
		index, found := indexByName[entry.Name]
		if !found {
			repoMachines = append(repoMachines, Machine{ID: entry.Name, UnusedSample: []string{}})
			index = len(repoMachines) - 1
			indexByName[entry.Name] = index
		}
		if repoMachines[index].Access == nil || accessPreferred(entry, *repoMachines[index].Access) {
			access := AccessOf(entry)
			repoMachines[index].Access = &access
		}
	}

	slices.SortFunc(repoMachines, func(a, b Machine) int { return strings.Compare(a.ID, b.ID) })
	return repoMachines, nil
}

func accessPreferred(entry machines.Machine, current Access) bool {
	if (entry.RevokedAt == nil) != (current.RevokedAt == nil) {
		return entry.RevokedAt == nil
	}
	return entry.CreatedAt.After(current.CreatedAt)
}

func Machines(ctx context.Context, reposDir string, rules synclist.Rules) ([]Machine, error) {
	dirs, err := gitutil.ClientRepoDirs(reposDir)
	if err != nil {
		return nil, err
	}

	machines := make([]Machine, 0, len(dirs))
	for _, dir := range dirs {
		id := strings.TrimSuffix(dir, ".git")
		machine, found, err := readMachine(ctx, filepath.Join(reposDir, "clients", dir), id, rules)
		if err != nil {
			return nil, domain.WrapError(err, slog.String("client", id))
		}
		if found {
			machines = append(machines, machine)
		}
	}

	slices.SortFunc(machines, func(a, b Machine) int { return strings.Compare(a.ID, b.ID) })
	return machines, nil
}

func readMachine(ctx context.Context, repoDir, id string, rules synclist.Rules) (Machine, bool, error) {
	head, _ := gitutil.RunOutput(ctx, repoDir, "rev-parse", "--verify", "--quiet", mainRef)
	if head == "" {
		return Machine{}, false, nil
	}

	seconds, err := gitutil.RunOutput(ctx, repoDir, "log", "-1", "--format=%ct", mainRef)
	if err != nil {
		return Machine{}, false, domain.Error(err, "read head commit time failed")
	}
	unix, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil {
		return Machine{}, false, domain.Error(err, "parse head commit time failed")
	}

	listing, err := gitutil.RunOutput(ctx, repoDir, "ls-tree", "-r", "-z", "--name-only", mainRef)
	if err != nil {
		return Machine{}, false, domain.Error(err, "list client files failed")
	}

	namespacePrefixes := []string{"global/", "projects/", "roots/"}
	lastPush := time.Unix(unix, 0).UTC()
	machine := Machine{ID: id, LastPush: &lastPush, UnusedSample: []string{}}
	for name := range strings.SplitSeq(listing, "\x00") {
		if !slices.ContainsFunc(namespacePrefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) }) {
			continue
		}
		machine.Sent++
		if rules.Match(name) {
			continue
		}
		machine.Unused++
		machine.UnusedSample = append(machine.UnusedSample, name)
	}
	slices.Sort(machine.UnusedSample)
	machine.UnusedSample = machine.UnusedSample[:min(len(machine.UnusedSample), sampleLimit)]

	machine.Lists = readLists(ctx, repoDir)
	machine.HasLists = machine.Lists != nil
	return machine, true, nil
}

func readLists(ctx context.Context, repoDir string) *Lists {
	blob, _ := gitutil.RunOutput(ctx, repoDir, "rev-parse", "--verify", "--quiet", mainRef+":"+synclist.FileName)
	if blob == "" {
		return nil
	}
	content, err := gitutil.RunOutput(ctx, repoDir, "cat-file", "blob", blob)
	if err != nil {
		return nil
	}
	client, err := synclist.ParseClient([]byte(content))
	if err != nil {
		return nil
	}
	lists := &Lists{Conflict: string(client.Conflict), Roots: []Root{}}
	for _, name := range client.RootNames() {
		root := client.Roots[name]
		lists.Roots = append(lists.Roots, Root{
			Name:    name,
			Path:    root.Path,
			Kind:    string(root.Kind),
			Send:    Patterns{Include: root.Send.Include, Exclude: root.Send.Exclude},
			Receive: Patterns{Include: root.Receive.Include, Exclude: root.Receive.Exclude},
		})
	}
	return lists
}
