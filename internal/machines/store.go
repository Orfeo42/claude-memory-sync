package machines

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"claude-memory-sync/internal/clientid"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	fileVersion  = 1
	fileMode     = 0o600
	dirMode      = 0o700
	lockSuffix   = ".lock"
	tmpSuffix    = ".tmp"
	tokenPrefix  = "cms_"
	tokenBytes   = 32
	idBytes      = 16
	unauthorized = "invalid token"
)

type Machine struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	RotatedAt *time.Time `json:"rotated_at,omitempty"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type Issued struct {
	Machine Machine
	Token   string
}

type Store struct {
	Path string
}

type entry struct {
	Machine
	TokenSHA256 string `json:"token_sha256"`
}

type document struct {
	Version  int     `json:"version"`
	Machines []entry `json:"machines"`
}

func ValidName(name string) bool {
	return clientid.Valid(name)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomBytes(size int) ([]byte, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return nil, domain.Error(domain.ErrInternal, "random generation failed")
	}
	return buf, nil
}

func (s Store) load() (document, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return document{Version: fileVersion}, nil
	}
	if err != nil {
		return document{}, domain.Error(domain.ErrInternal, "read machines file failed", slog.String("path", s.Path))
	}

	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return document{}, domain.Error(domain.ErrInternal, "machines file is corrupt", slog.String("path", s.Path))
	}
	if doc.Version != fileVersion {
		return document{}, domain.Error(domain.ErrInternal, "machines file has unknown version", slog.String("path", s.Path), slog.Int("version", doc.Version))
	}

	return doc, nil
}

func (s Store) save(doc document) error {
	data, err := json.Marshal(doc)
	if err != nil {
		return domain.Error(domain.ErrInternal, "encode machines file failed")
	}

	tmp := s.Path + tmpSuffix
	if err := os.WriteFile(tmp, data, fileMode); err != nil {
		return domain.Error(domain.ErrInternal, "write machines file failed", slog.String("path", tmp))
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.Remove(tmp)
		return domain.Error(domain.ErrInternal, "replace machines file failed", slog.String("path", s.Path))
	}

	return nil
}

func (s Store) locked(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return domain.Error(err, "context done")
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), dirMode); err != nil {
		return domain.Error(domain.ErrInternal, "create machines directory failed", slog.String("path", s.Path))
	}

	return gitutil.WithFileLock(s.Path+lockSuffix, fn)
}

func (s Store) List(ctx context.Context) ([]Machine, error) {
	machines := []Machine{}
	err := s.locked(ctx, func() error {
		doc, err := s.load()
		if err != nil {
			return err
		}
		for _, e := range doc.Machines {
			machines = append(machines, e.Machine)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(machines, func(a, b Machine) int {
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})

	return machines, nil
}

func (s Store) Issue(ctx context.Context, name string, now time.Time) (Issued, error) {
	if !ValidName(name) {
		return Issued{}, domain.Error(domain.ErrValidation, "invalid machine name")
	}

	rawToken, err := randomBytes(tokenBytes)
	if err != nil {
		return Issued{}, err
	}
	token := tokenPrefix + base64.RawURLEncoding.EncodeToString(rawToken)
	rawID, err := randomBytes(idBytes)
	if err != nil {
		return Issued{}, err
	}

	now = now.UTC()
	var issued Issued
	err = s.locked(ctx, func() error {
		doc, err := s.load()
		if err != nil {
			return err
		}

		index := slices.IndexFunc(doc.Machines, func(e entry) bool {
			return e.Name == name && e.RevokedAt == nil
		})
		if index < 0 {
			doc.Machines = append(doc.Machines, entry{
				Machine:     Machine{ID: hex.EncodeToString(rawID), Name: name, CreatedAt: now},
				TokenSHA256: hashToken(token),
			})
			index = len(doc.Machines) - 1
		} else {
			doc.Machines[index].TokenSHA256 = hashToken(token)
			doc.Machines[index].RotatedAt = &now
		}

		if err := s.save(doc); err != nil {
			return err
		}
		issued = Issued{Machine: doc.Machines[index].Machine, Token: token}
		return nil
	})
	if err != nil {
		return Issued{}, err
	}

	return issued, nil
}

func (s Store) Revoke(ctx context.Context, id string, now time.Time) error {
	now = now.UTC()
	return s.locked(ctx, func() error {
		doc, err := s.load()
		if err != nil {
			return err
		}

		index := slices.IndexFunc(doc.Machines, func(e entry) bool { return e.ID == id })
		if index < 0 {
			return domain.Error(domain.ErrNotFound, "machine not found")
		}
		if doc.Machines[index].RevokedAt != nil {
			return nil
		}

		doc.Machines[index].RevokedAt = &now
		return s.save(doc)
	})
}

func (s Store) Authenticate(ctx context.Context, token string) (Machine, error) {
	if token == "" {
		return Machine{}, domain.Error(domain.ErrUnauthorized, unauthorized)
	}

	hash := []byte(hashToken(token))
	var found Machine
	matched := false
	err := s.locked(ctx, func() error {
		doc, err := s.load()
		if err != nil {
			return err
		}
		for _, e := range doc.Machines {
			if e.RevokedAt != nil {
				continue
			}
			if subtle.ConstantTimeCompare(hash, []byte(e.TokenSHA256)) == 1 {
				found = e.Machine
				matched = true
			}
		}
		return nil
	})
	if err != nil {
		return Machine{}, err
	}
	if !matched {
		return Machine{}, domain.Error(domain.ErrUnauthorized, unauthorized)
	}

	return found, nil
}
