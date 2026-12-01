package generatedescriptions

import taskcontracts "gitdaily/api/internal/scheduling/projecttasks/contracts"

// Job is the current project metadata snapshot used by one
// description generation attempt.
type Job struct {
	Claim             taskcontracts.Claim
	ProjectID         string
	Name              string
	GitHubDescription string
	Topics            []string
	Attempts          int32
	InputHash         string
}
