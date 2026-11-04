package search

import (
	"crypto/sha256"
	"fmt"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"regexp"
	"strings"
)

var codeBlock = regexp.MustCompile("(?s)```.*?```")
var htmlTag = regexp.MustCompile(`<[^>]*>`)
var mdImage = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
var url = regexp.MustCompile(`https?://[^\s)]+`)

func document(src db.ListSearchSourcesRow) (string, string) {
	readme := codeBlock.ReplaceAllString(src.Readme, " ")
	readme = mdImage.ReplaceAllString(readme, "$1")
	readme = htmlTag.ReplaceAllString(readme, " ")
	readme = url.ReplaceAllString(readme, " ")
	readme = strings.Join(strings.Fields(readme), " ")
	runes := []rune(readme)
	if len(runes) > 4500 {
		readme = string(runes[:4500])
	}
	text := fmt.Sprintf("Repository: %s\nDescription: %s\n介绍: %s\nLanguage: %s\nTopics: %s\nTags: %s\nAliases: %s\nREADME: %s", src.FullName, src.GithubDescription, src.Description, src.Language.String, strings.Join(src.Topics, ", "), strings.Join(src.Tags, ", "), src.Aliases, readme)
	if len([]rune(text)) > 6000 {
		text = string([]rune(text)[:6000])
	}
	return text, fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}
