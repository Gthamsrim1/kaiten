// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/platform"
)

type Client struct {
	ref    image.Ref
	http   *http.Client
	scope  string
	token  string
	user   string
	pass   string
	scheme string
	host   string
	top    string

	extraScopes []string
	lazy        bool
	platform    *platform.Platform
}

func New(ref image.Ref, push bool) *Client {
	c := &Client{ref: ref, http: http.DefaultClient, scope: "pull", scheme: "https"}
	if push {
		c.scope = "pull,push"
	}
	if image.OnLoopback(ref.Registry) {
		c.scheme = "http"
	}
	c.user, c.pass = Credentials(ref.Registry)
	return c
}

func (c *Client) url(path string) string {
	host := c.ref.Host()
	if c.host != "" {
		host = c.host
	}
	return fmt.Sprintf("%s://%s/v2/%s/%s", c.scheme, host, c.ref.Repo, path)
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	resp, err := c.send(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	resp.Body.Close()

	if err := c.authenticate(challenge); err != nil {
		return nil, err
	}
	if req.GetBody != nil {
		if req.Body, err = req.GetBody(); err != nil {
			return nil, err
		}
	}
	return c.send(req)
}

func (c *Client) send(req *http.Request) (*http.Response, error) {
	switch {
	case c.token != "":
		req.Header.Set("Authorization", "Bearer "+c.token)
	case c.user != "":
		req.SetBasicAuth(c.user, c.pass)
	}
	return c.http.Do(req)
}

func (c *Client) authenticate(challenge string) error {
	scheme, params := parseChallenge(challenge)
	if scheme == "basic" {
		if c.user == "" {
			return fmt.Errorf("%s requires login: run `kaiten login %s`", c.ref.Registry, c.ref.Registry)
		}
		return nil
	}

	if realm, err := url.Parse(params["realm"]); err != nil || realm.Scheme != "https" && c.scheme != "http" {
		return fmt.Errorf("auth %s: token server %q does not use https", c.ref.Registry, params["realm"])
	}
	q := url.Values{"service": {params["service"]}, "scope": append([]string{"repository:" + c.ref.Repo + ":" + c.scope}, c.extraScopes...)}
	req, err := http.NewRequest("GET", params["realm"]+"?"+q.Encode(), nil)
	if c.user == "<token>" {
		q.Set("grant_type", "refresh_token")
		q.Set("refresh_token", c.pass)
		q.Set("client_id", "kaiten")
		req, err = http.NewRequest("POST", params["realm"], strings.NewReader(q.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}
	if err != nil {
		return err
	}
	if c.user != "" && c.user != "<token>" {
		req.SetBasicAuth(c.user, c.pass)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized && c.user != "" && c.scope == "pull" {
		fmt.Fprintf(os.Stderr, "kaiten: %s rejected the saved credentials, pulling anonymously (`kaiten login %s` with an access token fixes this)\n", c.ref.Registry, c.ref.Registry)
		c.user, c.pass = "", ""
		return c.authenticate(challenge)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("auth %s: %s", c.ref.Registry, resp.Status)
	}

	var tok struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return err
	}
	c.token = tok.Token
	if c.token == "" {
		c.token = tok.AccessToken
	}
	return nil
}

func parseChallenge(h string) (string, map[string]string) {
	scheme, rest, _ := strings.Cut(h, " ")
	params := map[string]string{}
	for _, part := range strings.Split(rest, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			params[k] = strings.Trim(v, `"`)
		}
	}
	return strings.ToLower(scheme), params
}

func httpError(resp *http.Response, what string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("%s: %s %s", what, resp.Status, strings.TrimSpace(string(body)))
}
