package webpage

import (
	"io"
	"strings"

	"golang.org/x/net/html"
)

// maxTextRunes caps the text sent to the model: a homepage's first few
// thousand words say what the company does, and more only costs tokens.
const maxTextRunes = 8000

// ExtractText returns the readable text of an HTML page: its title, its meta
// description and the text of its body, without scripts, styles or markup,
// with whitespace collapsed.
func ExtractText(r io.Reader) (string, error) {
	z := html.NewTokenizer(r)
	var title, description string
	var body []string
	skip := 0 // depth inside elements whose text isn't content
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			if err := z.Err(); err != io.EOF {
				return "", err
			}
			return assemble(title, description, body), nil
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			tag := string(name)
			switch tag {
			case "script", "style", "noscript", "svg", "template", "iframe":
				skip++
			case "title":
				inTitle = true
			case "meta":
				if hasAttr && description == "" {
					description = metaDescription(z)
				}
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style", "noscript", "svg", "template", "iframe":
				if skip > 0 {
					skip--
				}
			case "title":
				inTitle = false
			}
		case html.TextToken:
			if skip > 0 {
				continue
			}
			text := strings.Join(strings.Fields(string(z.Text())), " ")
			if text == "" {
				continue
			}
			if inTitle {
				title = strings.TrimSpace(title + " " + text)
			} else {
				body = append(body, text)
			}
		}
	}
}

func metaDescription(z *html.Tokenizer) string {
	var name, content string
	for {
		key, val, more := z.TagAttr()
		switch strings.ToLower(string(key)) {
		case "name", "property":
			name = strings.ToLower(string(val))
		case "content":
			content = string(val)
		}
		if !more {
			break
		}
	}
	if name == "description" || name == "og:description" {
		return strings.Join(strings.Fields(content), " ")
	}
	return ""
}

func assemble(title, description string, body []string) string {
	var b strings.Builder
	if title != "" {
		b.WriteString("Title: " + title + "\n")
	}
	if description != "" {
		b.WriteString("Description: " + description + "\n")
	}
	b.WriteString(strings.Join(body, " "))
	text := []rune(b.String())
	if len(text) > maxTextRunes {
		text = text[:maxTextRunes]
	}
	return string(text)
}
