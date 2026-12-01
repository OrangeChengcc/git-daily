package indexing

import (
	"crypto/sha256"
	"fmt"
	"math"
	"regexp"
	"strings"

	projecttasksapp "gitdaily/api/internal/scheduling/projecttasks/application"
)

const Dimensions = 1024

const Pipeline = "qwen3-search-v3"

var codeBlock = regexp.MustCompile("(?s)```.*?```")
var htmlTag = regexp.MustCompile(`<[^>]*>`)
var mdImage = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
var url = regexp.MustCompile(`https?://[^\s)]+`)

type Source struct {
	ID                string
	FullName          string
	GithubDescription string
	Language          string
	Topics            []string
	Readme            string
}

type DocumentVersion struct {
	ProjectID       string
	ContentHash     string
	EmbeddingModel  string
	PipelineVersion string
}

type IndexJob struct {
	Claim           projecttasksapp.Claim
	ProjectID       string
	SearchText      string
	ContentHash     string
	EmbeddingModel  string
	PipelineVersion string
	Attempts        int32
}

func Document(src Source) (string, string) {
	readme := codeBlock.ReplaceAllString(src.Readme, " ")
	readme = mdImage.ReplaceAllString(readme, "$1")
	readme = htmlTag.ReplaceAllString(readme, " ")
	readme = url.ReplaceAllString(readme, " ")
	readme = strings.Join(strings.Fields(readme), " ")
	runes := []rune(readme)
	if len(runes) > 4500 {
		readme = string(runes[:4500])
	}
	text := fmt.Sprintf("Repository: %s\nDescription: %s\nLanguage: %s\nTopics: %s\nREADME: %s", src.FullName, src.GithubDescription, src.Language, strings.Join(src.Topics, ", "), readme)
	if len([]rune(text)) > 6000 {
		text = string([]rune(text)[:6000])
	}
	return text, fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

func ValidVector(v []float32) bool {
	if len(v) != Dimensions {
		return false
	}
	var norm float64
	for _, x := range v {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return false
		}
		norm += float64(x) * float64(x)
	}
	return norm > 0
}
