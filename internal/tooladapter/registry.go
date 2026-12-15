package tooladapter

import "slices"

type Registry struct {
	adapters []Adapter
}

func NewRegistry(adapters ...Adapter) Registry {
	return Registry{adapters: slices.Clone(adapters)}
}

func (r Registry) For(kind string) (Adapter, bool) {
	for _, adapter := range r.adapters {
		if adapter.Tool() == kind {
			return adapter, true
		}
	}
	return nil, false
}

func (r Registry) Adapters() []Adapter {
	return slices.Clone(r.adapters)
}

func (r Registry) ReservesNoteFile(file string) bool {
	for _, adapter := range r.adapters {
		if adapter.ReservesNoteFile(file) {
			return true
		}
	}
	return false
}
