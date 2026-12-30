package tooladapter

type adapterError string

func (e adapterError) Error() string {
	return string(e)
}

const (
	ErrUnknownPath adapterError = "tool path has no place in the knowledge base"
	ErrMalformed   adapterError = "content cannot be converted"
)

type File struct {
	Path    string
	Content []byte
}

type Entry struct {
	Path    string
	Content []byte
}

type Adapter interface {
	Tool() string
	ToKnowledge(file File) ([]Entry, error)
	FromKnowledge(entries []Entry) ([]File, error)
	ToKnowledgePath(toolPath string) (string, bool)
	FromKnowledgePath(storePath string) (string, bool)
	ReservesNoteFile(file string) bool
	DerivedFile(toolPath string) (File, bool)
	DerivedFiles(entries []Entry) []File
}
