package generatedescriptions

import projecttasks "gitdaily/api/internal/scheduling/projecttasks/application"

// Job is the current project metadata snapshot used by one
// description generation attempt.
type Job struct {
	Claim             projecttasks.Claim
	ProjectID         string
	Name              string
	GitHubDescription string
	Topics            []string
	Attempts          int32
	InputHash         string
}
