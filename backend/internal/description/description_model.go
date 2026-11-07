package description

// DescriptionJob is the current project metadata snapshot used by one
// description generation attempt.
type DescriptionJob struct {
	ProjectID         string
	Name              string
	GitHubDescription string
	Topics            []string
	Attempts          int32
}
