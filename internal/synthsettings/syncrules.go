package synthsettings

import (
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/synclist"
)

func SyncRules(params []Param) synclist.Rules {
	rules := synclist.Rules{Include: []string{}, Exclude: []string{}}
	for _, param := range params {
		switch param.Key {
		case flows.ParamSyncInclude:
			rules.Include = synclist.ParseLines(param.Value)
		case flows.ParamSyncExclude:
			rules.Exclude = synclist.ParseLines(param.Value)
		}
	}
	return rules
}
