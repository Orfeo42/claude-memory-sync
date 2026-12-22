package synthsettings

import (
	"testing"

	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/synclist"

	"github.com/stretchr/testify/assert"
)

func TestSyncRules(t *testing.T) {
	t.Run("parses the include and exclude params", func(t *testing.T) {
		rules := SyncRules([]Param{
			{Key: flows.ParamSynthModel, Value: "sonnet"},
			{Key: flows.ParamSyncInclude, Value: "global/skills\n# note\n\nprojects/*/memory\n"},
			{Key: flows.ParamSyncExclude, Value: "global/skills/.trash"},
		})

		assert.Equal(t, synclist.Rules{Include: []string{"global/skills", "projects/*/memory"}, Exclude: []string{"global/skills/.trash"}}, rules)
	})

	t.Run("missing params give empty lists", func(t *testing.T) {
		assert.Equal(t, synclist.Rules{Include: []string{}, Exclude: []string{}}, SyncRules(nil))
	})
}
