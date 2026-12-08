package knowgraph

import "time"

const FormatVersion = 3

type NodeKind string

const (
	KindMemory   NodeKind = "memory"
	KindIndex    NodeKind = "index"
	KindRule     NodeKind = "rule"
	KindSkill    NodeKind = "skill"
	KindAgent    NodeKind = "agent"
	KindClaudeMD NodeKind = "claude-md"
	KindTopic    NodeKind = "topic"
	KindProject  NodeKind = "project"
)

type EdgeKind string

const (
	EdgeLink    EdgeKind = "link"
	EdgeIndex   EdgeKind = "index"
	EdgeTopic   EdgeKind = "topic"
	EdgeParent  EdgeKind = "parent"
	EdgeRelated EdgeKind = "related"
	EdgeProject EdgeKind = "project"
)

type Provenance string

const (
	ProvenanceExtracted Provenance = "extracted"
	ProvenanceInferred  Provenance = "inferred"
)

type IndexGapKind string

const (
	GapUnindexed IndexGapKind = "unindexed"
	GapDangling  IndexGapKind = "dangling"
)

type Node struct {
	ID                 string   `json:"id"`
	Kind               NodeKind `json:"kind"`
	Project            string   `json:"project"`
	Name               string   `json:"name"`
	Type               string   `json:"type"`
	Description        string   `json:"description"`
	Bytes              int      `json:"bytes"`
	Lines              int      `json:"lines"`
	LastCommit         int64    `json:"last_commit"`
	Indexed            bool     `json:"indexed"`
	Scoped             bool     `json:"scoped"`
	InDegree           int      `json:"in_degree"`
	OutDegree          int      `json:"out_degree"`
	BrokenLinks        int      `json:"broken_links"`
	Orphan             bool     `json:"orphan"`
	PromotionCandidate bool     `json:"promotion_candidate"`
	Uses               int      `json:"uses"`
	LastUsed           string   `json:"last_used,omitempty"`
	Topics             []string `json:"topics"`
	Members            int      `json:"members"`
	Parent             string   `json:"parent,omitempty"`
	Depth              int      `json:"depth"`
	Total              int      `json:"total"`
	Children           int      `json:"children"`
}

type Edge struct {
	Source       string     `json:"source"`
	Target       string     `json:"target"`
	Kind         EdgeKind   `json:"kind"`
	Provenance   Provenance `json:"provenance"`
	CrossProject bool       `json:"cross_project"`
	Ambiguous    bool       `json:"ambiguous"`
	Reason       string     `json:"reason,omitempty"`
}

type BrokenLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type IndexGap struct {
	Project string       `json:"project"`
	Kind    IndexGapKind `json:"kind"`
	Path    string       `json:"path"`
}

type Graph struct {
	BuiltFrom   string       `json:"built_from"`
	GeneratedAt time.Time    `json:"generated_at"`
	Nodes       []Node       `json:"nodes"`
	Edges       []Edge       `json:"edges"`
	BrokenLinks []BrokenLink `json:"broken_links"`
	IndexGaps   []IndexGap   `json:"index_gaps"`
}

type Filter struct {
	Project  string
	Kind     NodeKind
	Type     string
	Orphans  bool
	Broken   bool
	Index    bool
	Projects bool
}

type NodeRef struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Project string   `json:"project"`
	Kind    NodeKind `json:"kind"`
}

type Hub struct {
	NodeRef
	InDegree           int  `json:"in_degree"`
	LinkingProjects    int  `json:"linking_projects"`
	PromotionCandidate bool `json:"promotion_candidate"`
}

type Counts struct {
	Nodes       int `json:"nodes"`
	Edges       int `json:"edges"`
	BrokenLinks int `json:"broken_links"`
	Orphans     int `json:"orphans"`
	Unindexed   int `json:"unindexed"`
	Dangling    int `json:"dangling"`
	Promotion   int `json:"promotion"`
	Topics      int `json:"topics"`
	Untopiced   int `json:"untopiced"`
	Roots       int `json:"roots"`
	MaxDepth    int `json:"max_depth"`

	ForgetCandidates int `json:"forget_candidates"`
}

type Overview struct {
	BuiltFrom   string       `json:"built_from"`
	GeneratedAt time.Time    `json:"generated_at"`
	Counts      Counts       `json:"counts"`
	Hubs        []Hub        `json:"hubs"`
	Orphans     []NodeRef    `json:"orphans"`
	BrokenLinks []BrokenLink `json:"broken_links"`
	IndexGaps   []IndexGap   `json:"index_gaps"`

	UsageSince       string    `json:"usage_since,omitempty"`
	ForgetCandidates []NodeRef `json:"forget_candidates"`

	Topics    []TopicSummary   `json:"topics"`
	Untopiced []UntopicedCount `json:"untopiced"`
}

type TopicSummary struct {
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Parent      string `json:"parent"`
	Members     int    `json:"members"`
	Depth       int    `json:"depth"`
	Total       int    `json:"total"`
	Children    int    `json:"children"`
}

type UntopicedCount struct {
	Project string `json:"project"`
	Count   int    `json:"count"`
}

type Neighbour struct {
	NodeRef
	EdgeKind   EdgeKind   `json:"edge_kind"`
	Provenance Provenance `json:"provenance"`
}

type NodeDetail struct {
	Node     Node        `json:"node"`
	Content  string      `json:"content"`
	LinksOut []Neighbour `json:"links_out"`
	LinksIn  []Neighbour `json:"links_in"`
	Broken   []string    `json:"broken"`
	Page     *TopicPage  `json:"page,omitempty"`
}

type PageRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Project     string `json:"project"`
	Description string `json:"description"`
}

type PageRelation struct {
	PageRef
	Reason string `json:"reason"`
}

type PageFact struct {
	Text    string    `json:"text"`
	Sources []PageRef `json:"sources"`
}

type TopicPage struct {
	Parent   *PageRef       `json:"parent,omitempty"`
	Related  []PageRelation `json:"related"`
	Facts    []PageFact     `json:"facts"`
	Children []PageRef      `json:"children"`
	Notes    []PageRef      `json:"notes"`
}
