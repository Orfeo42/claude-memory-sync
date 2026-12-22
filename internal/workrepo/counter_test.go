package workrepo

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const concurrentRecords = 100

func TestWithCommitCounter(t *testing.T) {
	t.Run("every commit helper and revert records", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		counter := &CommitCounter{}
		ctx := WithCommitCounter(t.Context(), counter)
		lock := filepath.Join(t.TempDir(), "canonical.lock")

		require.NoError(t, os.WriteFile(filepath.Join(workDir, "a.md"), []byte("a"), 0o600))
		_, err := Commit(ctx, CommitOptions{WorkDir: workDir, Lock: lock, Message: "a", Pathspec: "a.md"})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "b.md"), []byte("b"), 0o600))
		_, err = CommitPathspecs(ctx, workDir, "b", []string{"b.md"})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "c.md"), []byte("c"), 0o600))
		sha, err := CommitPaths(ctx, workDir, "c", []string{"c.md"})
		require.NoError(t, err)
		_, err = Revert(ctx, workDir, sha)
		require.NoError(t, err)

		assert.Equal(t, 4, counter.Count())
	})

	t.Run("nothing to commit records nothing", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		counter := &CommitCounter{}
		ctx := WithCommitCounter(t.Context(), counter)

		_, err := CommitPathspecs(ctx, workDir, "no-op", []string{"."})
		require.NoError(t, err)
		_, err = CommitPaths(ctx, workDir, "no-op", []string{"README.md"})
		require.NoError(t, err)
		_, err = Revert(ctx, workDir, "0123456789abcdef0123456789abcdef01234567")
		require.Error(t, err)

		assert.Zero(t, counter.Count())
	})

	t.Run("a commit under another context is not recorded", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		counter := &CommitCounter{}
		WithCommitCounter(t.Context(), counter)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "a.md"), []byte("a"), 0o600))

		sha, err := CommitPaths(t.Context(), workDir, "a", []string{"a.md"})

		require.NoError(t, err)
		assert.NotEmpty(t, sha)
		assert.Zero(t, counter.Count())
	})

	t.Run("a context derived without cancel still records", func(t *testing.T) {
		counter := &CommitCounter{}

		recordCommit(context.WithoutCancel(WithCommitCounter(t.Context(), counter)))

		assert.Equal(t, 1, counter.Count())
	})

	t.Run("concurrent records are all counted", func(t *testing.T) {
		counter := &CommitCounter{}
		ctx := WithCommitCounter(t.Context(), counter)
		var wg sync.WaitGroup

		for range concurrentRecords {
			wg.Go(func() { recordCommit(ctx) })
		}
		wg.Wait()

		assert.Equal(t, concurrentRecords, counter.Count())
	})
}

func TestCommitSites(t *testing.T) {
	t.Run("only the known files pass a commit creating verb to git", func(t *testing.T) {
		verbs := []string{"commit", "commit-tree", "revert", "merge", "cherry-pick", "rebase", "pull", "am"}
		root := filepath.Join("..", "..")
		found := []string{}
		fileSet := token.NewFileSet()

		for _, top := range []string{"cmd", "internal"} {
			err := filepath.WalkDir(filepath.Join(root, top), func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
					return err
				}
				file, err := parser.ParseFile(fileSet, path, nil, 0)
				if err != nil {
					return err
				}
				ast.Inspect(file, func(node ast.Node) bool {
					var values []ast.Expr
					switch n := node.(type) {
					case *ast.CompositeLit:
						if array, ok := n.Type.(*ast.ArrayType); ok {
							if element, ok := array.Elt.(*ast.Ident); ok && element.Name == "string" {
								values = n.Elts
							}
						}
					case *ast.CallExpr:
						if selector, ok := n.Fun.(*ast.SelectorExpr); ok {
							if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "gitutil" {
								values = n.Args
							}
						}
					}
					for _, value := range values {
						literal, ok := value.(*ast.BasicLit)
						if !ok || literal.Kind != token.STRING {
							continue
						}
						text, err := strconv.Unquote(literal.Value)
						rel, relErr := filepath.Rel(root, path)
						if err == nil && relErr == nil && slices.Contains(verbs, text) {
							found = append(found, filepath.ToSlash(rel))
						}
					}
					return true
				})
				return nil
			})
			require.NoError(t, err)
		}

		slices.Sort(found)
		assert.Equal(t, []string{
			"internal/storemigrate/tree.go",
			"internal/syncapi/git.go",
			"internal/workrepo/commit.go",
			"internal/workrepo/revert.go",
		}, slices.Compact(found), "a new commit site must go through internal/workrepo so flow runs count it")
	})
}
