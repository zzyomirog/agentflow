package confluence

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type Auth struct{ Bearer, Username, APIToken string }

func ResolveAuth(bearer, user, token string) (Auth, error) {
	if bearer == "" {
		bearer = os.Getenv("CONFLUENCE_TOKEN")
	}
	if user == "" {
		user = os.Getenv("CONFLUENCE_USERNAME")
	}
	if token == "" {
		token = os.Getenv("CONFLUENCE_API_TOKEN")
	}
	if bearer != "" {
		return Auth{Bearer: bearer}, nil
	}
	if user != "" && token != "" {
		return Auth{Username: user, APIToken: token}, nil
	}
	return Auth{}, fmt.Errorf("missing confluence auth")
}

func ParsePageRef(pageURL string) (base string, pageID string, space string, title string, err error) {
	u, err := url.Parse(pageURL)
	if err != nil {
		return
	}
	base = u.Scheme + "://" + u.Host
	if id := u.Query().Get("pageId"); id != "" {
		pageID = id
		return
	}
	r1 := regexp.MustCompile(`/wiki/spaces/([^/]+)/pages/(\d+)/`)
	if m := r1.FindStringSubmatch(u.Path); m != nil {
		space = m[1]
		pageID = m[2]
		return
	}
	r2 := regexp.MustCompile(`/(?:wiki/)?display/([^/]+)/(.+)`)
	if m := r2.FindStringSubmatch(u.Path); m != nil {
		space = m[1]
		title = strings.ReplaceAll(m[2], "+", " ")
		return
	}
	err = fmt.Errorf("unsupported page url")
	return
}

type Client struct {
	HTTP *http.Client
	Base string
	Auth Auth
}

func (c Client) req(method, path string, body any) (map[string]any, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r, err := http.NewRequest(method, c.Base+path, rd)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Content-Type", "application/json")
	if c.Auth.Bearer != "" {
		r.Header.Set("Authorization", "Bearer "+c.Auth.Bearer)
	} else {
		r.SetBasicAuth(c.Auth.Username, c.Auth.APIToken)
	}
	resp, err := c.HTTP.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("confluence %d: %s", resp.StatusCode, string(b))
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

func (c Client) ResolvePageID(space, title, id string) (string, error) {
	if id != "" {
		return id, nil
	}
	path := "/wiki/rest/api/content?spaceKey=" + url.QueryEscape(space) + "&title=" + url.QueryEscape(title) + "&expand=version"
	m, err := c.req("GET", path, nil)
	if err != nil {
		return "", err
	}
	res, _ := m["results"].([]any)
	if len(res) == 0 {
		return "", fmt.Errorf("page not found")
	}
	first := res[0].(map[string]any)
	return fmt.Sprintf("%v", first["id"]), nil
}

func MarkdownToStorage(md string) string {
	s := md
	s = regexp.MustCompile(`\*\*(.+?)\*\*`).ReplaceAllString(s, `<strong>$1</strong>`)
	s = regexp.MustCompile(`\*(.+?)\*`).ReplaceAllString(s, `<em>$1</em>`)
	s = regexp.MustCompile("`(.+?)`").ReplaceAllString(s, `<code>$1</code>`)
	s = regexp.MustCompile(`\[(.+?)\]\((.+?)\)`).ReplaceAllString(s, `<a href="$2">$1</a>`)
	s = strings.ReplaceAll(s, "\n", "<br/>")
	return "<p>" + s + "</p>"
}

func GetPage(c Client, pageID string, plain bool) (map[string]any, error) {
	m, err := c.req("GET", "/wiki/rest/api/content/"+pageID+"?expand=version,body.storage", nil)
	if err != nil {
		return nil, err
	}
	storage := digString(m, "body", "storage", "value")
	out := map[string]any{"success": true, "page_id": fmt.Sprintf("%v", m["id"]), "page_title": fmt.Sprintf("%v", m["title"]), "version": int(digFloat(m, "version", "number")), "body_storage": storage}
	if plain {
		out["body_text"] = strings.NewReplacer("<br/>", "\n", "<p>", "", "</p>", "").Replace(storage)
	}
	return out, nil
}

func UpdatePage(c Client, pageID string, content string, format string) (map[string]any, error) {
	cur, err := c.req("GET", "/wiki/rest/api/content/"+pageID+"?expand=version,title", nil)
	if err != nil {
		return nil, err
	}
	ov := int(digFloat(cur, "version", "number"))
	nv := ov + 1
	if format == "markdown" {
		content = MarkdownToStorage(content)
	}
	payload := map[string]any{"id": pageID, "type": "page", "title": fmt.Sprintf("%v", cur["title"]), "version": map[string]any{"number": nv}, "body": map[string]any{"storage": map[string]any{"value": content, "representation": "storage"}}}
	_, err = c.req("PUT", "/wiki/rest/api/content/"+pageID, payload)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "page_id": pageID, "page_title": fmt.Sprintf("%v", cur["title"]), "old_version": ov, "new_version": nv, "body_length": len(content)}, nil
}

func digString(m map[string]any, path ...string) string {
	cur := any(m)
	for _, p := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = mm[p]
	}
	return fmt.Sprintf("%v", cur)
}
func digFloat(m map[string]any, path ...string) float64 {
	cur := any(m)
	for _, p := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return 0
		}
		cur = mm[p]
	}
	switch v := cur.(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}
