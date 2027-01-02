package runtimehttp

// olderStart has the fields of POST /api/v1/sessions as an earlier version called them.
type olderStart struct {
	DisableGraphify bool `json:"disable_graphify"` // now no_map
}
