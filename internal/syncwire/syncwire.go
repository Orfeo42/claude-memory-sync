package syncwire

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"strings"

	"claude-memory-sync/internal/domain"
)

const (
	PathPush     = "/v1/sync/push"
	PathManifest = "/v1/sync/manifest"
	PathFiles    = "/v1/sync/files"
	PathExtracts = "/v1/sync/extracts"

	MaxFileSize    = 1 << 20
	MaxRequestSize = 64 << 20
	MaxFilesPerGet = 500

	MaxExtractSize        = 8 << 20
	MaxExtractContentSize = 64 << 20

	sha256HexLen   = 64
	versionHexLen  = 40
	minPathSegment = 2
	gitSegment     = ".git"
)

type Code string

const (
	CodeMissingContent   Code = "missing_content"
	CodeHashMismatch     Code = "hash_mismatch"
	CodeInvalidPath      Code = "invalid_path"
	CodeFileTooLarge     Code = "file_too_large"
	CodeSecretDetected   Code = "secret_detected"
	CodeHiddenText       Code = "hidden_text"
	CodeInvalidLists     Code = "invalid_lists"
	CodeInvalidDeletions Code = "invalid_deletions"
	CodeInvalidUsage     Code = "invalid_usage"
	CodeUnknownVersion   Code = "unknown_version"
	CodeInvalidExtract   Code = "invalid_extract"
)

type File struct {
	Path    string  `json:"path"`
	SHA256  string  `json:"sha256"`
	Content *[]byte `json:"content,omitempty"`
}

type PushRequest struct {
	Lists     string `json:"lists"`
	Usage     string `json:"usage"`
	Deletions string `json:"deletions"`
	Files     []File `json:"files"`
}

type PushResponse struct {
	Commit  string `json:"commit"`
	Changed int    `json:"changed"`
}

type Rejection struct {
	Code  Code     `json:"code"`
	Paths []string `json:"paths"`
}

type Entry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type ManifestResponse struct {
	Version   string   `json:"version"`
	Lists     string   `json:"lists"`
	Files     []Entry  `json:"files"`
	Processed bool     `json:"processed"`
	Pending   []string `json:"pending"`
}

type FilesRequest struct {
	Version string   `json:"version"`
	Paths   []string `json:"paths"`
}

type FilesResponse struct {
	Files []File `json:"files"`
}

type ExtractRequest struct {
	Tool    string `json:"tool,omitempty"`
	Project string `json:"project"`
	Session string `json:"session"`
	Log     string `json:"log"`
	Dropped int    `json:"dropped"`
	Content []byte `json:"content"`
}

type ExtractResponse struct {
	Stored  bool `json:"stored"`
	Entries int  `json:"entries"`
	Dropped int  `json:"dropped"`
}

func isLowerHex(s string, length int) bool {
	if len(s) != length {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func ValidPath(path string) bool {
	if path == "." || !fs.ValidPath(path) {
		return false
	}
	if strings.ContainsAny(path, "\\\x00") {
		return false
	}
	segments := strings.Split(path, "/")
	if len(segments) < minPathSegment {
		return false
	}
	for _, segment := range segments {
		if segment == gitSegment {
			return false
		}
	}
	return true
}

func ValidSHA256(sum string) bool {
	return isLowerHex(sum, sha256HexLen)
}

func Sum(content []byte) string {
	digest := sha256.Sum256(content)
	return hex.EncodeToString(digest[:])
}

func (r PushRequest) Validate() error {
	seen := make(map[string]bool, len(r.Files))
	for _, file := range r.Files {
		if !ValidPath(file.Path) {
			return domain.Error(domain.ErrValidation, "push file path is invalid", slog.String("code", string(CodeInvalidPath)), slog.String("path", file.Path))
		}
		if seen[file.Path] {
			return domain.Error(domain.ErrValidation, "push file path is duplicated", slog.String("code", string(CodeInvalidPath)), slog.String("path", file.Path))
		}
		seen[file.Path] = true
		if !ValidSHA256(file.SHA256) {
			return domain.Error(domain.ErrValidation, "push file hash is invalid", slog.String("code", string(CodeHashMismatch)), slog.String("path", file.Path))
		}
		if file.Content == nil {
			continue
		}
		if len(*file.Content) > MaxFileSize {
			return domain.Error(domain.ErrValidation, "push file is too large", slog.String("code", string(CodeFileTooLarge)), slog.String("path", file.Path))
		}
		if Sum(*file.Content) != file.SHA256 {
			return domain.Error(domain.ErrValidation, "push file content does not match its hash", slog.String("code", string(CodeHashMismatch)), slog.String("path", file.Path))
		}
	}
	return nil
}

func (r FilesRequest) Validate() error {
	if !isLowerHex(r.Version, versionHexLen) {
		return domain.Error(domain.ErrValidation, "files request version is invalid", slog.String("code", string(CodeUnknownVersion)), slog.String("path", ""))
	}
	if len(r.Paths) == 0 {
		return domain.Error(domain.ErrValidation, "files request has no paths", slog.String("code", string(CodeInvalidPath)), slog.String("path", ""))
	}
	if len(r.Paths) > MaxFilesPerGet {
		return domain.Error(domain.ErrValidation, "files request has too many paths", slog.String("code", string(CodeInvalidPath)), slog.String("path", ""))
	}
	seen := make(map[string]bool, len(r.Paths))
	for _, path := range r.Paths {
		if !ValidPath(path) {
			return domain.Error(domain.ErrValidation, "files request path is invalid", slog.String("code", string(CodeInvalidPath)), slog.String("path", path))
		}
		if seen[path] {
			return domain.Error(domain.ErrValidation, "files request path is duplicated", slog.String("code", string(CodeInvalidPath)), slog.String("path", path))
		}
		seen[path] = true
	}
	return nil
}

func (r ManifestResponse) Normalize() ManifestResponse {
	if r.Files == nil {
		r.Files = []Entry{}
	}
	if r.Pending == nil {
		r.Pending = []string{}
	}
	return r
}

func (r Rejection) Normalize() Rejection {
	if r.Paths == nil {
		r.Paths = []string{}
	}
	return r
}

func (r FilesResponse) Normalize() FilesResponse {
	if r.Files == nil {
		r.Files = []File{}
	}
	return r
}
