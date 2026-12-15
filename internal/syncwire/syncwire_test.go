package syncwire

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"claude-memory-sync/internal/domain"
)

const (
	emptySum   = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	helloSum   = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	testCommit = "0123456789abcdef0123456789abcdef01234567"
)

func bytesPtr(b []byte) *[]byte {
	return &b
}

func TestValidPath(t *testing.T) {
	t.Run("valid nested", func(t *testing.T) {
		if !ValidPath("projects/alpha/memory/note.md") {
			t.Fatal("expected valid")
		}
	})
	t.Run("two segments", func(t *testing.T) {
		if !ValidPath("rules/go.md") {
			t.Fatal("expected valid")
		}
	})
	t.Run("absolute", func(t *testing.T) {
		if ValidPath("/rules/go.md") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("parent segment", func(t *testing.T) {
		if ValidPath("rules/../go.md") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("backslash", func(t *testing.T) {
		if ValidPath("rules\\go.md") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("nul", func(t *testing.T) {
		if ValidPath("rules/go\x00.md") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("git segment", func(t *testing.T) {
		if ValidPath("rules/.git/config") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("single segment", func(t *testing.T) {
		if ValidPath("CLAUDE.md") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("dot", func(t *testing.T) {
		if ValidPath(".") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("empty", func(t *testing.T) {
		if ValidPath("") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("trailing slash", func(t *testing.T) {
		if ValidPath("rules/go/") {
			t.Fatal("expected invalid")
		}
	})
}

func TestValidSHA256(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		if !ValidSHA256(helloSum) {
			t.Fatal("expected valid")
		}
	})
	t.Run("uppercase", func(t *testing.T) {
		if ValidSHA256(strings.ToUpper(helloSum)) {
			t.Fatal("expected invalid")
		}
	})
	t.Run("too short", func(t *testing.T) {
		if ValidSHA256(helloSum[:63]) {
			t.Fatal("expected invalid")
		}
	})
	t.Run("too long", func(t *testing.T) {
		if ValidSHA256(helloSum + "0") {
			t.Fatal("expected invalid")
		}
	})
	t.Run("non hex", func(t *testing.T) {
		if ValidSHA256(strings.Repeat("g", 64)) {
			t.Fatal("expected invalid")
		}
	})
	t.Run("empty", func(t *testing.T) {
		if ValidSHA256("") {
			t.Fatal("expected invalid")
		}
	})
}

func TestSum(t *testing.T) {
	t.Run("known vector", func(t *testing.T) {
		if got := Sum([]byte("hello")); got != helloSum {
			t.Fatalf("got %s", got)
		}
	})
	t.Run("empty content", func(t *testing.T) {
		if got := Sum(nil); got != emptySum {
			t.Fatalf("got %s", got)
		}
	})
}

func TestPushRequestValidate(t *testing.T) {
	t.Run("empty request is valid", func(t *testing.T) {
		if err := (PushRequest{}).Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("opaque strings are not checked", func(t *testing.T) {
		req := PushRequest{Lists: "x", Usage: "y", Deletions: "z"}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("file without content", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: helloSum}}}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("file with matching content", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: helloSum, Content: bytesPtr([]byte("hello"))}}}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("empty content is valid", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: emptySum, Content: bytesPtr([]byte{})}}}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("nil content with any valid hash", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: emptySum, Content: nil}}}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("invalid path", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "a.md", SHA256: helloSum}}}
		err := req.Validate()
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("duplicate path", func(t *testing.T) {
		req := PushRequest{Files: []File{
			{Path: "rules/a.md", SHA256: helloSum},
			{Path: "rules/a.md", SHA256: emptySum},
		}}
		err := req.Validate()
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("bad hash", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: "abc"}}}
		err := req.Validate()
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("content hash mismatch", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: emptySum, Content: bytesPtr([]byte("hello"))}}}
		err := req.Validate()
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("oversize content", func(t *testing.T) {
		content := bytes.Repeat([]byte("a"), MaxFileSize+1)
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: Sum(content), Content: &content}}}
		err := req.Validate()
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("content at the limit", func(t *testing.T) {
		content := bytes.Repeat([]byte("a"), MaxFileSize)
		req := PushRequest{Files: []File{{Path: "rules/a.md", SHA256: Sum(content), Content: &content}}}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("carries code and path attrs", func(t *testing.T) {
		req := PushRequest{Files: []File{{Path: "a.md", SHA256: helloSum}}}
		attrs := domain.ErrorAttrs(req.Validate())
		var code, path string
		for _, attr := range attrs {
			switch attr.Key {
			case "code":
				code = attr.Value.String()
			case "path":
				path = attr.Value.String()
			}
		}
		if code != string(CodeInvalidPath) || path != "a.md" {
			t.Fatalf("code %q path %q", code, path)
		}
	})
}

func TestFilesRequestValidate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		req := FilesRequest{Version: testCommit, Paths: []string{"rules/a.md", "rules/b.md"}}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("bad version", func(t *testing.T) {
		req := FilesRequest{Version: "main", Paths: []string{"rules/a.md"}}
		if err := req.Validate(); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("uppercase version", func(t *testing.T) {
		req := FilesRequest{Version: strings.ToUpper(testCommit), Paths: []string{"rules/a.md"}}
		if err := req.Validate(); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("empty paths", func(t *testing.T) {
		req := FilesRequest{Version: testCommit}
		if err := req.Validate(); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("too many paths", func(t *testing.T) {
		paths := make([]string, 0, MaxFilesPerGet+1)
		for i := range MaxFilesPerGet + 1 {
			paths = append(paths, "rules/"+strings.Repeat("a", i+1)+".md")
		}
		req := FilesRequest{Version: testCommit, Paths: paths}
		if err := req.Validate(); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("max paths", func(t *testing.T) {
		paths := make([]string, 0, MaxFilesPerGet)
		for i := range MaxFilesPerGet {
			paths = append(paths, "rules/"+strings.Repeat("a", i+1)+".md")
		}
		req := FilesRequest{Version: testCommit, Paths: paths}
		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("invalid path", func(t *testing.T) {
		req := FilesRequest{Version: testCommit, Paths: []string{"../a/b.md"}}
		if err := req.Validate(); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("duplicate path", func(t *testing.T) {
		req := FilesRequest{Version: testCommit, Paths: []string{"rules/a.md", "rules/a.md"}}
		if err := req.Validate(); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestFileJSON(t *testing.T) {
	t.Run("nil content is omitted", func(t *testing.T) {
		out, err := json.Marshal(File{Path: "rules/a.md", SHA256: helloSum})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), "content") {
			t.Fatalf("got %s", out)
		}
		var back File
		if err := json.Unmarshal(out, &back); err != nil {
			t.Fatal(err)
		}
		if back.Content != nil {
			t.Fatal("expected nil content")
		}
	})
	t.Run("empty content is present", func(t *testing.T) {
		out, err := json.Marshal(File{Path: "rules/a.md", SHA256: emptySum, Content: bytesPtr([]byte{})})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"content":""`) {
			t.Fatalf("got %s", out)
		}
		var back File
		if err := json.Unmarshal(out, &back); err != nil {
			t.Fatal(err)
		}
		if back.Content == nil || len(*back.Content) != 0 {
			t.Fatal("expected present empty content")
		}
	})
	t.Run("non-empty content is base64", func(t *testing.T) {
		out, err := json.Marshal(File{Path: "rules/a.md", SHA256: helloSum, Content: bytesPtr([]byte("hello"))})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"content":"aGVsbG8="`) {
			t.Fatalf("got %s", out)
		}
		var back File
		if err := json.Unmarshal(out, &back); err != nil {
			t.Fatal(err)
		}
		if back.Content == nil || string(*back.Content) != "hello" {
			t.Fatal("content did not round trip")
		}
	})
}

func TestManifestResponseNormalize(t *testing.T) {
	t.Run("nil slices become empty arrays", func(t *testing.T) {
		out, err := json.Marshal(ManifestResponse{Version: testCommit}.Normalize())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"files":[]`) || !strings.Contains(string(out), `"pending":[]`) {
			t.Fatalf("got %s", out)
		}
	})
	t.Run("filled slices are kept", func(t *testing.T) {
		in := ManifestResponse{Files: []Entry{{Path: "rules/a.md", SHA256: helloSum, Size: 5}}, Pending: []string{"rules/a.md"}}
		got := in.Normalize()
		if len(got.Files) != 1 || len(got.Pending) != 1 {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestRejectionNormalize(t *testing.T) {
	t.Run("nil paths become empty array", func(t *testing.T) {
		out, err := json.Marshal(Rejection{Code: CodeMissingContent}.Normalize())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"paths":[]`) {
			t.Fatalf("got %s", out)
		}
	})
	t.Run("filled paths are kept", func(t *testing.T) {
		got := Rejection{Code: CodeMissingContent, Paths: []string{"rules/a.md"}}.Normalize()
		if len(got.Paths) != 1 {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestFilesResponseNormalize(t *testing.T) {
	t.Run("nil files become empty array", func(t *testing.T) {
		out, err := json.Marshal(FilesResponse{}.Normalize())
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != `{"files":[]}` {
			t.Fatalf("got %s", out)
		}
	})
	t.Run("filled files are kept", func(t *testing.T) {
		got := FilesResponse{Files: []File{{Path: "rules/a.md", SHA256: helloSum}}}.Normalize()
		if len(got.Files) != 1 {
			t.Fatalf("got %+v", got)
		}
	})
}
