package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// client reads and writes one repository over the GitHub REST API. The token never appears in errors or output.
type client struct {
	base, repo, token string
	http              *http.Client
}

func newClient(base, repo, token string) *client {
	return &client{base: base, repo: repo, token: token, http: &http.Client{Timeout: 30 * time.Second}}
}

// do returns the status code and decoded body; a non-2xx answer is an error except where the caller passes it in ok.
func (c *client) do(method, path string, in, out any, ok ...int) (int, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+"/repos/"+c.repo+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%s %s: %w", method, path, urlErrorWithoutURL(err))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return 0, err
	}
	good := resp.StatusCode/100 == 2
	for _, c := range ok {
		good = good || resp.StatusCode == c
	}
	if !good {
		return resp.StatusCode, fmt.Errorf("%s %s: %s", method, path, resp.Status)
	}
	if out != nil && resp.StatusCode/100 == 2 {
		return resp.StatusCode, json.Unmarshal(data, out)
	}
	return resp.StatusCode, nil
}

func urlErrorWithoutURL(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err
	}
	return err
}

// tagExists asks the remote; matching-refs is a prefix match, so v1.2.3 also returns v1.2.30.
func (c *client) tagExists(version string) (bool, error) {
	var refs []struct {
		Ref string `json:"ref"`
	}
	if _, err := c.do(http.MethodGet, "/git/matching-refs/tags/"+url.PathEscape(version), nil, &refs); err != nil {
		return false, err
	}
	for _, r := range refs {
		if r.Ref == "refs/tags/"+version {
			return true, nil
		}
	}
	return false, nil
}

func (c *client) checkRuns(sha string) ([]checkRun, error) {
	var all []checkRun
	for page := 1; ; page++ {
		var res struct {
			Total int        `json:"total_count"`
			Runs  []checkRun `json:"check_runs"`
		}
		path := fmt.Sprintf("/commits/%s/check-runs?filter=all&per_page=100&page=%d", url.PathEscape(sha), page)
		if _, err := c.do(http.MethodGet, path, nil, &res); err != nil {
			return nil, err
		}
		all = append(all, res.Runs...)
		if len(res.Runs) == 0 || len(all) >= res.Total {
			return all, nil
		}
	}
}

func (c *client) statuses(sha string) ([]commitStatus, error) {
	var all []commitStatus
	for page := 1; ; page++ {
		var res []commitStatus
		path := fmt.Sprintf("/commits/%s/statuses?per_page=100&page=%d", url.PathEscape(sha), page)
		if _, err := c.do(http.MethodGet, path, nil, &res); err != nil {
			return nil, err
		}
		all = append(all, res...)
		if len(res) < 100 {
			return all, nil
		}
	}
}

// commitTree returns the tree of a commit, and false when GitHub does not know the commit.
func (c *client) commitTree(sha string) (string, bool, error) {
	var res struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	code, err := c.do(http.MethodGet, "/git/commits/"+url.PathEscape(sha), nil, &res, http.StatusNotFound, http.StatusUnprocessableEntity)
	if code == http.StatusNotFound || code == http.StatusUnprocessableEntity {
		return "", false, nil
	}
	return res.Tree.SHA, err == nil, err
}

func (c *client) setStatus(sha, description string) error {
	in := map[string]string{"state": "success", "context": statusContext, "description": description}
	_, err := c.do(http.MethodPost, "/statuses/"+url.PathEscape(sha), in, nil)
	return err
}
