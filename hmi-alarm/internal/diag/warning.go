package diag

// Warning is a diagnostic entry written to the JSON log.
type Warning struct {
	Code          string `json:"code"`
	Message       string `json:"message"`
	ComponentType string `json:"componentType,omitempty"`
	SymbolicName  string `json:"symbolicName,omitempty"`
	Row           int    `json:"row,omitempty"`
	Column        string `json:"column,omitempty"`
}
