package canvas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const (
	videoToolID = "8329"
	videoOrigin = "https://v.sjtu.edu.cn"
	videoAPI    = videoOrigin + "/jy-application-resourcemanage/"
	videoUI     = "/jy-application-resourcemanage-ui/"
)

// The Canvas bearer is used only for the fixed sessionless launch endpoint.
// Login forms and redirects use a fresh jar. Stop before loading the player.
func (c *Client) launchVideo(ctx context.Context, token string, course int) (string, error) {
	u, _ := url.Parse(fmt.Sprintf("%scourses/%d/external_tools/sessionless_launch", canvasAPI, course))
	u.RawQuery = url.Values{"id": {videoToolID}, "launch_type": {"course_navigation"}}.Encode()
	b, _, err := c.canvasGet(ctx, token, u)
	if err != nil {
		return "", err
	}
	var launch struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(b, &launch) != nil {
		return "", core.NewFailure(core.ErrResponse)
	}
	next, err := url.Parse(launch.URL)
	launchPath := fmt.Sprintf("/courses/%d/external_tools/%s", course, videoToolID)
	if err != nil || next.Path != launchPath || next.Host != "oc.sjtu.edu.cn" {
		return "", core.NewFailure(core.ErrResponse)
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.HTTPClient().Transport
	client.Jar, _ = cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	loginCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var form url.Values
	for step := 0; step < 12; step++ {
		if next.Scheme != "https" || next.User != nil || next.RawPath != "" || path.Clean(next.Path) != strings.TrimSuffix(next.Path, "/") {
			return "", core.NewFailure(core.ErrResponse)
		}
		if step > 0 {
			switch {
			case next.Host == "v.sjtu.edu.cn" && next.Path == videoUI && form == nil:
				// The player route uses a hash fragment, not an HTTP query.
				route, err := url.Parse(next.Fragment)
				if err != nil || route.Path != "/lms/launch" {
					return "", core.NewFailure(core.ErrResponse)
				}
				jwt, err := core.ValidateToken(route.Query().Get("jwt_token"))
				if err != nil {
					return "", core.NewFailure(core.ErrResponse)
				}
				return jwt, nil
			case next.Host == "oc.sjtu.edu.cn" && form == nil &&
				(next.Path == launchPath || next.Path == "/api/lti/authorize_redirect" || next.Path == "/api/lti/authorize"):
			case next.Host == "v.sjtu.edu.cn" && form != nil &&
				(next.Path == "/jy-lti-adapter/lti/canvas/oidc/login-initiation/canvas-record" || next.Path == "/jy-lti-adapter/lti/canvas/launch/canvas-record"):
			default:
				return "", core.NewFailure(core.ErrResponse)
			}
		}
		method := http.MethodGet
		var data io.Reader
		if form != nil {
			method = http.MethodPost
			data = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(loginCtx, method, next.String(), data)
		if err != nil {
			return "", core.NewFailure(core.ErrResponse)
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return "", core.NewFailure(core.ErrInterrupted)
			}
			return "", core.NewFailure(core.ErrNetwork)
		}
		next, form, err = nextVideoLogin(next, resp)
		if err != nil {
			return "", err
		}
	}
	return "", core.NewFailure(core.ErrResponse)
}

func nextVideoLogin(current *url.URL, resp *http.Response) (*url.URL, url.Values, error) {
	defer resp.Body.Close()
	invalid := core.NewFailure(core.ErrResponse)
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		location := resp.Header.Get("Location")
		loc, err := current.Parse(location)
		if err != nil || location == "" {
			return nil, nil, invalid
		}
		return loc, nil, nil
	case http.StatusOK:
	case http.StatusForbidden, http.StatusUnauthorized:
		return nil, nil, core.NewFailure(core.ErrDenied)
	default:
		return nil, nil, invalid
	}
	b, err := core.ReadBodyLimit(resp.Body, 2<<20, core.ErrResponse)
	if err != nil {
		return nil, nil, invalid
	}
	doc, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		return nil, nil, invalid
	}
	f := shared.FirstTag(doc, "form")
	if f == nil || current.Host != "oc.sjtu.edu.cn" || !strings.EqualFold(shared.Attr(f, "method"), "POST") {
		return nil, nil, invalid
	}
	action := strings.TrimSpace(shared.Attr(f, "action"))
	target, err := current.Parse(action)
	if err != nil || action == "" {
		return nil, nil, invalid
	}
	values := url.Values{}
	for n := range f.Descendants() {
		if n.Type == html.ElementNode && n.Data == "input" && shared.Attr(n, "name") != "" {
			values.Add(shared.Attr(n, "name"), shared.Attr(n, "value"))
		}
	}
	return target, values, nil
}

// A separate client keeps both the user's Canvas credentials and login cookies
// out of the recording API. Only the selected fields of data are decoded.
func (c *Client) videoGet(ctx context.Context, jwt, endpoint string, params url.Values, out any) error {
	u, _ := url.Parse(videoAPI + endpoint)
	u.RawQuery = params.Encode()
	client := core.NewManualHTTPClient()
	client.Transport = c.HTTPClient().Transport
	api := account.Session{HTTP: client}
	b, _, err := api.GetJSON(ctx, u, map[string]string{"jwt-token": jwt, "Referer": videoOrigin + videoUI})
	if core.IsFailureCode(err, core.ErrExpired) {
		return core.NewFailure(core.ErrDenied)
	}
	if err != nil {
		return err
	}
	var resp struct {
		Status int             `json:"status"`
		OK     *bool           `json:"ok"`
		DataOK *bool           `json:"dataOk"`
		Code   json.RawMessage `json:"code"`
		Data   json.RawMessage `json:"data"`
	}
	if json.Unmarshal(b, &resp) != nil || resp.Status != 0 && resp.Status != 200 || resp.OK != nil && !*resp.OK {
		return core.NewFailure(core.ErrResponse)
	}
	// The three AI endpoints use this exact envelope when no content is available.
	if resp.DataOK != nil && !*resp.DataOK && resp.Status == 200 && resp.OK != nil &&
		strings.HasPrefix(endpoint, "v1/course/ai/") && string(resp.Code) == "null" && string(resp.Data) == "null" {
		return nil
	}
	if resp.DataOK != nil && !*resp.DataOK || string(resp.Data) == "null" || json.Unmarshal(resp.Data, out) != nil {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}
