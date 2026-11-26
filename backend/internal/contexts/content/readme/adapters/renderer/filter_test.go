package renderer

import (
	"strings"
	"testing"
)

func TestReadmeFiltersPromotionalSectionsWithoutRemovingGuides(t *testing.T) {
	content := `# Project

![Logo](./logo.png)

## Features
keep-feature

## 💖 Sponsors
remove-sponsor
![Sponsor](./sponsor.png)
### Gold sponsors
remove-gold

## Installation
keep-install

## Contributors
remove-contributor
![Wall](https://contrib.rocks/image?repo=owner/repo)

## Contributing
keep-contribution-guide

## Support
keep-technical-support

## Acknowledgements
keep-thanks

## Support us
remove-donation

## API
keep-api

## 捐赠支持
remove-chinese-donation

## 使用说明
keep-chinese-guide
`
	output, err := RenderHTML(content, renderSource)
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{"keep-feature", "keep-install", "keep-contribution-guide", "keep-technical-support", "keep-thanks", "keep-api", "keep-chinese-guide", "/docs/logo.png"} {
		if !strings.Contains(output, keep) {
			t.Errorf("removed real content %q:\n%s", keep, output)
		}
	}
	for _, remove := range []string{"remove-", "sponsor.png", "contrib.rocks"} {
		if strings.Contains(output, remove) {
			t.Errorf("promotional content %q survived:\n%s", remove, output)
		}
	}
	media := MediaFromHTML(output)
	if len(media) != 1 || !strings.Contains(media[0].URL, "/docs/logo.png") {
		t.Fatal("media API must match filtered HTML", media)
	}
}

func TestReadmeFiltersWallsAndPreservesIndividualAvatar(t *testing.T) {
	content := `<p><img alt="Author" src="https://avatars.githubusercontent.com/u/1"></p>
<p><a href="https://github.com/sponsors/owner"><img src="https://img.shields.io/badge/Sponsor-pink"></a></p>
<p><img src="https://opencollective.com/project/contributors.svg?width=890"></p>
<p><a href="https://github.com/owner/repo/graphs/contributors"><img src="https://contrib.rocks/image?repo=owner/repo"></a></p>
<table><tr><td><a href="https://github.com/a"><img src="https://avatars.githubusercontent.com/u/2"></a></td><td><img src="https://avatars.githubusercontent.com/u/3"></td><td><img src="https://avatars.githubusercontent.com/u/4"></td></tr></table>
<p>Technical example <img src="./diagram.png"></p>
<p><a href="https://github.com/sponsors/owner">Read about sponsorship</a></p>`
	output, err := RenderHTML(content, renderSource)
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{"/u/1", "diagram.png", "Read about sponsorship"} {
		if !strings.Contains(output, keep) {
			t.Errorf("removed valid content %q: %s", keep, output)
		}
	}
	for _, remove := range []string{"/u/2", "/u/3", "/u/4", "contributors.svg", "contrib.rocks", "badge/Sponsor"} {
		if strings.Contains(output, remove) {
			t.Errorf("wall survived %q: %s", remove, output)
		}
	}
}

func TestReadmeSectionFilteringAcrossHTMLWrappersAndHeadingLevels(t *testing.T) {
	for _, content := range []string{
		`<div><h2>Sponsors</h2><p>remove-me</p><h3>Gold sponsors</h3><p>remove-gold</p></div><div><h2>Usage</h2><p>keep-me</p></div>`,
		`<h1>Project</h1><div><h2>Sponsors</h2><p>remove-me</p><div><h3>Tier</h3>remove-gold</div><h1>Usage</h1><p>keep-me</p></div>`,
	} {
		output, err := RenderHTML(content, renderSource)
		if err != nil || strings.Contains(output, "remove-") || !strings.Contains(output, "keep-me") {
			t.Fatal("incorrect section boundary", output, err)
		}
	}
}
