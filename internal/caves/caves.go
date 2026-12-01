// Package caves knows what dsbox shows of caves (components/caves-serve):
// its web app's link on the tailnet, and whether it answers.
package caves

import (
	"bufio"
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Jenish-1235/dsbox/internal/layout"
)

// Link returns caves' web app on the tailnet, as devbox-caves serve wrote it
// when it started caves there, or "" when caves isn't on the tailnet.
func Link(l layout.Layout) string {
	data, err := os.ReadFile(l.CavesTailnetFile())
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	if !sc.Scan() {
		return ""
	}
	link := strings.TrimSpace(sc.Text())
	if u, err := url.Parse(link); err != nil || u.Scheme != "http" || u.Host == "" {
		return ""
	}
	return link
}

// Running reports whether the caves at link answers, within half a second.
// It is asked on this machine, where it listens on the same port.
func Running(ctx context.Context, link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Port() == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+u.Port()+"/", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close() // nothing to read
	return resp.StatusCode == http.StatusOK
}
