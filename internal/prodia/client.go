// Package prodia is a Go port of the official Prodia v2 TypeScript client
// (https://github.com/prodialabs/prodia-js). It speaks the multipart-in /
// multipart-out job protocol exposed by https://inference.prodia.com/v2.
package prodia

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultBaseURL    = "https://inference.prodia.com/v2"
	DefaultMaxErrors  = 1
	DefaultMaxRetries = 10
)

// Accept enumerates the output media types the Prodia API will return.
type Accept string

const (
	AcceptJSON      Accept = "application/json"
	AcceptJPEG      Accept = "image/jpeg"
	AcceptPNG       Accept = "image/png"
	AcceptWebP      Accept = "image/webp"
	AcceptMultipart Accept = "multipart/form-data"
	AcceptMP4       Accept = "video/mp4"
)

// Job is the request envelope: a job `type` plus arbitrary JSON `config`.
type Job struct {
	Type   string         `json:"type"`
	Config map[string]any `json:"config,omitempty"`
}

// JobResult mirrors the JSON returned in the `job` part of the response.
type JobResult struct {
	Type      string         `json:"type"`
	Config    map[string]any `json:"config,omitempty"`
	ID        string         `json:"id"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
	ExpiresAt string         `json:"expires_at"`
	Metrics   struct {
		Elapsed float64 `json:"elapsed"`
		IPS     float64 `json:"ips,omitempty"`
	} `json:"metrics"`
	Error string `json:"error,omitempty"`
}

// Input is a single multipart input (e.g. an image for img2img).
type Input struct {
	Filename    string
	ContentType string
	Data        []byte
}

// JobOptions configures a single Run call.
type JobOptions struct {
	Accept Accept
	Inputs []Input
}

// Response is the decoded multipart response.
type Response struct {
	Job    JobResult
	Output []byte
	// MediaType is the content-type of Output as returned by the API.
	MediaType string
}

// Error categories — kept narrow so callers can render helpful messages.
type (
	UserError        struct{ msg string }
	CapacityError    struct{ msg string }
	BadResponseError struct{ msg string }
	AuthError        struct{ msg string }
)

func (e *UserError) Error() string        { return e.msg }
func (e *CapacityError) Error() string    { return e.msg }
func (e *BadResponseError) Error() string { return e.msg }
func (e *AuthError) Error() string        { return e.msg }

// IsAuth reports whether err (or any wrapped err) is an AuthError.
func IsAuth(err error) bool { var t *AuthError; return errors.As(err, &t) }

// Client is the Prodia v2 API client. Construct with New.
type Client struct {
	Token      string
	BaseURL    string
	MaxErrors  int
	MaxRetries int
	HTTP       *http.Client
}

// New returns a Client with sane defaults. Token is required.
func New(token string, opts ...Option) *Client {
	c := &Client{
		Token:      token,
		BaseURL:    DefaultBaseURL,
		MaxErrors:  DefaultMaxErrors,
		MaxRetries: DefaultMaxRetries,
		HTTP:       &http.Client{Timeout: 5 * time.Minute},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Option mutates a Client at construction time.
type Option func(*Client)

func WithBaseURL(u string) Option    { return func(c *Client) { c.BaseURL = u } }
func WithMaxErrors(n int) Option     { return func(c *Client) { c.MaxErrors = n } }
func WithMaxRetries(n int) Option    { return func(c *Client) { c.MaxRetries = n } }
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.HTTP = h
		}
	}
}

// Run submits a job and waits for the multipart response, mirroring the
// retry/backoff semantics of the official JS client.
func (c *Client) Run(ctx context.Context, job Job, opts JobOptions) (*Response, error) {
	body, contentType, err := buildRequestBody(job, opts)
	if err != nil {
		return nil, err
	}

	url := strings.TrimRight(c.BaseURL, "/") + "/job"

	// Accept header: always include multipart/form-data, plus a content-type
	// hint when the caller specified one.
	acceptParts := []string{string(AcceptMultipart)}
	if opts.Accept != "" {
		acceptParts = append(acceptParts, string(opts.Accept))
	}
	acceptHeader := strings.Join(acceptParts, "; ")

	var resp *http.Response
	errs, retries := 0, 0

	for {
		req, rerr := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if rerr != nil {
			return nil, rerr
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Accept", acceptHeader)
		req.Header.Set("User-Agent", "prodia-cli/0.1 (+https://github.com/prodialabs/prodia-cli)")

		var derr error
		resp, derr = c.HTTP.Do(req)
		if derr != nil {
			// Treat transport errors like a non-2xx response for the retry loop.
			errs++
			if errs > c.MaxErrors {
				return nil, derr
			}
			if err := sleep(ctx, time.Second); err != nil {
				return nil, err
			}
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			break
		}

		// 401/403 are terminal — no point retrying with the same token.
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			msg, _ := readBody(resp)
			return nil, &AuthError{msg: fmt.Sprintf("%d %s", resp.StatusCode, strings.TrimSpace(msg))}
		}

		// 400 is also terminal — caller sent something the server rejected.
		if resp.StatusCode == http.StatusBadRequest {
			break
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			retries++
		} else {
			errs++
		}

		retryAfter := time.Second
		if v := resp.Header.Get("Retry-After"); v != "" {
			if n, perr := strconv.Atoi(v); perr == nil && n > 0 {
				retryAfter = time.Duration(n) * time.Second
			}
		}
		_ = resp.Body.Close()

		if errs > c.MaxErrors || retries > c.MaxRetries {
			break
		}

		if err := sleep(ctx, retryAfter); err != nil {
			return nil, err
		}
	}

	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &CapacityError{msg: "unable to schedule the job — are your token and job type correct?"}
	}

	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "multipart/") {
		msg, _ := readBody(resp)
		return nil, &BadResponseError{msg: fmt.Sprintf("%d %s", resp.StatusCode, strings.TrimSpace(msg))}
	}

	out, err := parseMultipartResponse(resp)
	if err != nil {
		return nil, err
	}

	// 4xx with a parseable JSON body: surface as UserError.
	if resp.StatusCode >= 400 && resp.StatusCode < 500 && out.Job.Error != "" {
		return nil, &UserError{msg: fmt.Sprintf("%s (id: %s)", out.Job.Error, out.Job.ID)}
	}

	return out, nil
}

func buildRequestBody(job Job, opts JobOptions) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	for _, in := range opts.Inputs {
		ct := in.ContentType
		if ct == "" {
			ct = "image/jpeg"
		}
		fn := in.Filename
		if fn == "" {
			fn = "image.jpg"
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="input"; filename=%q`, fn))
		h.Set("Content-Type", ct)
		part, err := mw.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		if _, err := part.Write(in.Data); err != nil {
			return nil, "", err
		}
	}

	jobJSON, err := json.Marshal(job)
	if err != nil {
		return nil, "", err
	}
	jh := textproto.MIMEHeader{}
	jh.Set("Content-Disposition", `form-data; name="job"; filename="job.json"`)
	jh.Set("Content-Type", "application/json")
	jp, err := mw.CreatePart(jh)
	if err != nil {
		return nil, "", err
	}
	if _, err := jp.Write(jobJSON); err != nil {
		return nil, "", err
	}

	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

func parseMultipartResponse(resp *http.Response) (*Response, error) {
	mediaType, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, &BadResponseError{msg: "invalid Content-Type: " + err.Error()}
	}
	if !strings.HasPrefix(mediaType, "multipart/") {
		return nil, &BadResponseError{msg: "unexpected Content-Type: " + mediaType}
	}
	boundary := params["boundary"]
	if boundary == "" {
		return nil, &BadResponseError{msg: "missing multipart boundary"}
	}

	mr := multipart.NewReader(resp.Body, boundary)
	out := &Response{}
	for {
		part, perr := mr.NextPart()
		if errors.Is(perr, io.EOF) {
			break
		}
		if perr != nil {
			return nil, &BadResponseError{msg: "reading multipart: " + perr.Error()}
		}
		data, rerr := io.ReadAll(part)
		_ = part.Close()
		if rerr != nil {
			return nil, &BadResponseError{msg: "reading part: " + rerr.Error()}
		}
		switch part.FormName() {
		case "job":
			if jerr := json.Unmarshal(data, &out.Job); jerr != nil {
				return nil, &BadResponseError{msg: "decoding job JSON: " + jerr.Error()}
			}
		case "output":
			out.Output = data
			out.MediaType = part.Header.Get("Content-Type")
		}
	}
	return out, nil
}

func readBody(resp *http.Response) (string, error) {
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
