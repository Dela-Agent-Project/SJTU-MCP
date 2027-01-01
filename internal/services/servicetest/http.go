package servicetest

import (
	"io"
	"net/http"
	"strings"
)

const StorageURL = "https://s3.jcloud.sjtu.edu.cn/course/file?X-Amz-Expires=3600&X-Amz-Signature=secret-marker"
const PDFSample = "%PDF-1.7\nsample\n%%EOF"

func HTML(status int, body string) *http.Response {
	resp := JSON(status, body)
	resp.Header.Set("Content-Type", "text/html; charset=utf-8")
	return resp
}

type Transport func(*http.Request) (*http.Response, error)

func (f Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func JSON(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
