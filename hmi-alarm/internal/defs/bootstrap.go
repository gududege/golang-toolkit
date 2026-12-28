package defs

// BootstrapSummary is the summary shared by the init log and bootstrap helpers.
type BootstrapSummary struct {
	Types            int `json:"types"`
	Members          int `json:"members"`
	CommentedMembers int `json:"commentedMembers"`
}
