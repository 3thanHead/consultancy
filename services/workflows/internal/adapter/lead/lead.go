// Package lead is the lead adapter: its actions change leads through the lead
// service's API at LEAD_URL. Locally that's the service `make dev` runs.
package lead

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

const requestTimeout = 10 * time.Second

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// Adapter returns the lead adapter for the lead service at baseURL.
func Adapter(baseURL string) (adapter.Adapter, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return adapter.Adapter{}, errors.New("LEAD_URL must be a URL such as http://localhost:8082")
	}
	c := &client{base: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: requestTimeout}}
	return adapter.Adapter{
		Name: "lead",
		Actions: map[string]adapter.Action{
			"set-stage": {
				Description: "Moves a lead to a stage. Moving it to the stage it's at already does nothing, so a step can run again.",
				Inputs: map[string]adapter.Input{
					"lead":   {Description: "The lead's ID.", Required: true},
					"stage":  {Description: "new, contacted, qualified, discovery, proposal, agreement, won, declined or closed.", Required: true},
					"reason": {Description: "Why. Required for declined and closed."},
				},
				Outputs: []string{"lead", "stage"},
				Run:     c.setStage,
			},
		},
	}, nil
}

type client struct {
	base string
	http *http.Client
}

// setStage's errors are stored on the run, so they never repeat the inputs or
// what the service answered.
func (c *client) setStage(ctx context.Context, in map[string]string) (map[string]string, error) {
	if !idPattern.MatchString(in["lead"]) {
		return nil, errors.New("lead must be a lead's ID")
	}
	body, err := json.Marshal(map[string]string{"stage": in["stage"], "reason": in["reason"]})
	if err != nil {
		return nil, errors.New("encode the request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/leads/"+in["lead"]+"/stage", bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("build the request to the lead service")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error // its text has the URL, and so the lead's ID
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("call the lead service: %w", err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest:
		return nil, errors.New("the lead service refused the stage or reason: check that the stage exists, and that declined or closed has a reason")
	case http.StatusNotFound:
		return nil, errors.New("no such lead")
	case http.StatusConflict:
		return nil, errors.New("the lead can't move to that stage from the one it's at")
	default:
		return nil, fmt.Errorf("the lead service answered %d", res.StatusCode)
	}
	var l struct {
		ID    string `json:"id"`
		Stage string `json:"stage"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&l); err != nil || l.ID == "" || l.Stage == "" {
		return nil, errors.New("the lead service's answer isn't a lead")
	}
	return map[string]string{"lead": l.ID, "stage": l.Stage}, nil
}
