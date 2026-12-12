package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/imagvfx/forge"
)

var assetVersion = strconv.FormatInt(time.Now().Unix(), 36)

// entryPropertiesRecipe is the data of the entry-properties.bml template.
type entryPropertiesRecipe struct {
	Entry             *forge.Entry
	Props             []string
	UpdateMarkerLasts int
}

var pageHandlerFuncs = template.FuncMap{
	"entryProperties": func(ent *forge.Entry, props []string, updateMarkerLasts int) entryPropertiesRecipe {
		return entryPropertiesRecipe{Entry: ent, Props: props, UpdateMarkerLasts: updateMarkerLasts}
	},
	"assetVer": func() string {
		return assetVersion
	},
	"inc": func(i int) int {
		return i + 1
	},
	"add": func(a, b int) int {
		return a + b
	},
	"addString": func(a, b string) string {
		return a + b
	},
	"strIndex": strings.Index,
	"min": func(a, b int) int {
		if a < b {
			return a
		}
		return b
	},
	"has": func(s, tok string) bool {
		return strings.Contains(s, tok)
	},
	"hasPrefix":  strings.HasPrefix,
	"trim":       strings.TrimSpace,
	"trimPrefix": strings.TrimPrefix,
	"remapFrom": func(s string) string {
		return strings.Split(s, ";")[0]
	},
	"remapTo": func(s string) string {
		if !strings.Contains(s, ";") {
			return ""
		}
		return strings.Split(s, ";")[1]
	},
	"formatTime": func(t time.Time) string {
		return t.Format(time.RFC3339)
	},
	"entryName": func(name string) template.HTML {
		// wrap entry name after underscore or before camel cases
		wasUnder := false
		wasUpper := false
		word := ""
		words := make([]string, 0)
		for _, r := range name {
			s := string(r)
			under := false
			upper := false
			if s == "_" {
				under = true
			} else if strings.ToUpper(s) == s {
				upper = true
			}
			if (wasUnder && !under) || (!wasUpper && upper) {
				words = append(words, word)
				word = ""
			}
			wasUnder = under
			wasUpper = upper
			word += s
		}
		if word != "" {
			words = append(words, word)
		}
		text := strings.Join(words, "<wbr>")
		return template.HTML(text)
	},
	"pathLinks": func(path string) (template.HTML, error) {
		if !strings.HasPrefix(path, "/") {
			return "", fmt.Errorf("path should start with /")
		}
		full := ""
		link := ""
		ps := strings.Split(path[1:], "/")
		for _, p := range ps {
			p = template.HTMLEscapeString("/" + p)
			link += p
			full += fmt.Sprintf(`<a class="pathLink" href="%v">%v</a>`, link, p)
		}
		return template.HTML(full), nil
	},
	"handleAsset": func(asset string) template.HTML {
		lines := strings.Split(asset, "\n")
		res := ""
		for _, ln := range lines {
			ln = strings.TrimSpace(ln)
			if !strings.HasPrefix(ln, "/") {
				continue
			}
			toks := strings.Split(ln, "/")
			name := toks[len(toks)-1]
			if len(ln) == 1 {
				// show root as /
				name = "/"
			}
			res += fmt.Sprintf(`<div class="assetLink copyable" data-entry-path="%s"><div class="assetStatus"></div>%s</div>`, ln, name)
		}
		return template.HTML(res)
	},
	"handleKeyshot": func(asset string) template.HTML {
		lines := strings.Split(asset, "\n")
		res := ""
		for _, ln := range lines {
			ln = strings.TrimSpace(ln)
			if !strings.HasPrefix(ln, "/") {
				continue
			}
			toks := strings.Split(ln, "/")
			name := toks[len(toks)-1]
			if len(ln) == 1 {
				// show root as /
				name = "/"
			}
			res += fmt.Sprintf(`<div class="keyshotLink copyable" data-entry-path="%s"><div class="keyshotStatus"></div>%s</div>`, ln, name)
		}
		return template.HTML(res)
	},
	"sortProperty": func(p string) string {
		if len(p) == 0 {
			return ""
		}
		if len(p) == 1 {
			// only sort order defined
			return ""
		}
		return p[1:]
	},
	"sortDesc": func(p string) bool {
		if len(p) == 0 {
			return false
		}
		order := p[0]
		// '+' means ascending, '-' means descending order
		return order == '-'
	},
	"marshalJS": func(v any) (template.JS, error) {
		b, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return template.JS(string(b)), nil
	},
	"infoValueElement":  infoValueElement,
	"entryPropertyData": entryPropertyData,
	"escapeQuery": func(s string) string {
		return url.QueryEscape(s)
	},
	// topName is name of the entry directly under the root for given path.
	// Which indicates a show name.
	"topName": func(s string) string {
		return strings.Split(s, "/")[1]
	},
	"setAlphaToColor": func(c string, alpha float32) string {
		c = strings.TrimSpace(c)
		hexChar := "0123456789ABCDEF"
		if strings.HasPrefix(c, "#") {
			cc := c[1:]
			if len(cc) != 3 && len(cc) != 6 {
				return c
			}
			long := len(cc) == 6
			a := int(alpha * 255)
			astr := string(hexChar[a/16])
			if long {
				astr += string(hexChar[a%16])
			}
			return c + astr
		}
		return c
	},
	"recent": func(t time.Time, days int) (bool, error) {
		delta := time.Now().UTC().Sub(t)
		if delta < time.Duration(days)*24*time.Hour {
			return true, nil
		}
		return false, nil
	},
	"dir":  filepath.Dir,
	"base": filepath.Base,
	"statusSummary": func(entGroups [][]*forge.Entry) map[string]map[string]int {
		// to know what is entGroups, see subEntryGroups
		summary := make(map[string]map[string]int) // map[entryType][status]occurence
		for _, ents := range entGroups {
			for _, ent := range ents {
				if summary[ent.Type] == nil {
					summary[ent.Type] = make(map[string]int)
				}
				stat := ""
				if ent.Property["status"] != nil {
					stat = ent.Property["status"].Eval
				}
				summary[ent.Type][stat]++
			}
		}
		return summary
	},
}

// infoValueElement renders the value of an info for the entry page.
func infoValueElement(p *forge.Property) template.HTML {
	if p.ValueError != nil {
		return template.HTML("<div class='invalid infoValue'>" + p.ValueError.Error() + "</div>")
	}
	t := ""
	if p.Type == "chat" {
		val := p.Eval
		var conv func(string, int) (string, error)
		conv = func(msg string, d int) (string, error) {
			output := ""
			chats := strings.Split(msg, "\n"+strings.Repeat("|", d)+"* ")
			for i, chat := range chats {
				if chat == "" {
					continue
				}
				thisChat, replies, _ := strings.Cut(chat, "\n"+strings.Repeat("|", d+1)+"* ")
				head, body, ok := strings.Cut(thisChat, "\n")
				if !ok {
					return "", fmt.Errorf("invalid chat data")
				}
				toks := strings.Split(head, " ")
				if len(toks) != 3 {
					return "", fmt.Errorf("invalid chat data")
				}
				who := toks[1]
				when := toks[2]
				open := ""
				if d != 0 {
					open = "open"
				} else if i == len(chats)-1 {
					// last base chat should be shown
					open = "open"
				}
				output += "<details class='detailContent' " + open + ">"
				output += "<summary>"
				output += "<span class='convToCalled' data-user='" + template.HTMLEscapeString(who) + "'></span> "
				w, err := time.Parse(time.RFC3339, when)
				if err != nil {
					return "", fmt.Errorf("invalid chat data")
				}
				output += w.Local().Format("2006-01-02")
				output += "</summary>"
				output += "<div class='detailContent'>"
				for _, line := range strings.Split(body, "\n") {
					if !strings.HasPrefix(line, strings.Repeat("|", d+1)+" ") {
						return "", fmt.Errorf("invalid chat data")
					}
					output += "<div>" + template.HTMLEscapeString(line[d+2:]) + "</div>"
				}
				output += "</div>"
				if replies != "" {
					out, err := conv(replies, d+1)
					if err != nil {
						return "", err
					}
					output += out
				}
				output += "</details>"
			}
			return output, nil
		}
		t, err := conv(val, 0)
		if err != nil {
			return template.HTML("<div class='invalid infoValue'>" + template.HTMLEscapeString(err.Error()+": "+val) + "</div>")
		}
		return template.HTML("<div class='infoValue'>" + t + "</div>")
	}
	lines := strings.Split(p.Eval, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			t += "<br>"
			continue
		}
		if p.Type == "tag" {
			t += "<div class='tagLink' data-tag-name='" + p.Name + "' data-tag-value='" + line + "'>" + line + "</div>"
		} else if p.Type == "entry_link" {
			t += "<a class='entryLink' href='" + line + "'>" + line + "</a>"
		} else if p.Type == "search" {
			name, query, ok := strings.Cut(line, "|")
			if !ok {
				continue
			}
			andSearch := ""
			if strings.HasPrefix(query, "&") {
				andSearch = "andSearch"
			}
			t += "<div class='searchLink " + andSearch + "' data-search-from='" + p.EntryPath + "' data-search-query='" + query + "'>" + name + "</div>"
		} else {
			// p.Type == text, etc...
			line = template.HTMLEscapeString(line)
			if strings.HasPrefix(line, "/") {
				t += "<div class='pathText'>" + line + "</div>"
			} else if strings.HasPrefix(line, "https://") {
				t += "<div class='externalLinkContainer'><div class='externalLinkIcon'></div><a class='externalLink' href='" + line + "' target='_blank'>" + line[8:] + "</a></div>"
			} else {
				t += "<div>" + line + "</div>"
			}
		}
	}
	return template.HTML("<div class='infoValue'>" + t + "</div>")
}

// entryPropertyData returns the shown properties of the entries as JSON, for the entry page to render them in JS.
// Values of an entry follow the property filter of its type, and a missing property is null.
// A value is [eval, updated unix time], with the error added when it is invalid.
// The property types are given once for each entry type.
func entryPropertyData(entsByTypeByGroup map[string]map[string][]*forge.Entry, filters map[string][]string) (template.JS, error) {
	types := make(map[string][]string)
	ents := make(map[string][]any)
	for typ, entsByGroup := range entsByTypeByGroup {
		names := filters[typ]
		ptypes := make([]string, len(names))
		for _, groupEnts := range entsByGroup {
			for _, ent := range groupEnts {
				vals := make([]any, len(names))
				for i, name := range names {
					p := ent.Property[name]
					if p == nil {
						continue
					}
					ptypes[i] = p.Type
					v := []any{p.Eval, p.UpdatedAt.Unix()}
					if p.ValueError != nil {
						v = append(v, p.ValueError.Error())
					}
					vals[i] = v
				}
				ents[ent.Path] = vals
			}
		}
		types[typ] = ptypes
	}
	b, err := json.Marshal(map[string]any{"types": types, "entries": ents})
	if err != nil {
		return "", err
	}
	return template.JS(b), nil
}
