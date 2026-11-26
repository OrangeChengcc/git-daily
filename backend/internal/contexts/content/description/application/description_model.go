package application

import projecttasks "gitdaily/api/internal/process/projecttasks/application"

// DescriptionJob is the current project metadata snapshot used by one
// description generation attempt.
type DescriptionJob struct {
	Claim             projecttasks.Claim
	ProjectID         string
	Name              string
	GitHubDescription string
	Topics            []string
	Attempts          int32
	InputHash         string
}
