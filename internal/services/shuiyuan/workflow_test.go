package shuiyuan_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shuiyuan"
)

func TestShuiyuanAuthorizationTopicAndRevoke(t *testing.T) {
	ctx := context.Background()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}

	ch, err := shuiyuan.NewShuiyuanAuthorization()
	if err != nil {
		t.Fatal(err)
	}
	parsedURL, _ := url.Parse(ch.URL)
	if parsedURL.Query().Get("scopes") != "read" || parsedURL.Query().Get("padding") != "oaep" {
		t.Fatalf("unexpected auth params: %s", ch.URL)
	}
	block, _ := pem.Decode([]byte(parsedURL.Query().Get("public_key")))
	pubAny, _ := x509.ParsePKIXPublicKey(block.Bytes)
	pub := pubAny.(*rsa.PublicKey)

	encryptPayload := func(nonce string) string {
		raw, _ := json.Marshal(map[string]string{"key": "fixture-water", "nonce": nonce})
		ct, _ := rsa.EncryptOAEP(sha1.New(), rand.Reader, pub, raw, nil)
		return base64.StdEncoding.EncodeToString(ct)
	}
	if _, err := ch.Decode(encryptPayload("wrong-nonce")); !core.IsFailureCode(err, core.ErrAuthorization) {
		t.Fatalf("expected authorization error for wrong nonce, got %v", err)
	}
	cred, err := ch.Decode(encryptPayload(parsedURL.Query().Get("nonce")))
	if err != nil || cred.Key != "fixture-water" {
		t.Fatalf("Decode failed: %+v err=%v", cred, err)
	}
	if err := store.SaveShuiyuan(ctx, cred); err != nil {
		t.Fatal(err)
	}

	revokeFail := true
	client := &services.Client{
		Store: store,
		HTTP: &http.Client{
			Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("User-Api-Key") != "fixture-water" {
					return servicetest.JSON(403, `{}`), nil
				}
				switch r.URL.Path {
				case "/session/current.json":
					return servicetest.JSON(200, `{"current_user":{"username":"sjtu"}}`), nil
				case "/t/5.json":
					return servicetest.JSON(200, `{"id":5,"title":"校历","post_stream":{"stream":[9,11],"posts":[{"id":9,"post_number":1,"username":"op","cooked":"<p>一楼</p>"}]}}`), nil
				case "/t/5/posts.json":
					return servicetest.JSON(200, `{"post_stream":{"posts":[{"id":11,"post_number":3,"username":"u2","cooked":"<div>三楼</div>"}]}}`), nil
				case "/user-api-key/revoke":
					if revokeFail {
						return servicetest.JSON(500, `{}`), nil
					}
					return servicetest.JSON(200, `{"success":true}`), nil
				default:
					return servicetest.JSON(404, `{}`), nil
				}
			}),
		},
	}

	topic, _, err := client.Shuiyuan().ReadShuiyuanTopic(ctx, 5, 2, 1)
	if err != nil || len(topic.Items) != 1 || topic.Items[0].Number != 3 || topic.Items[0].Text != "三楼" {
		t.Fatalf("ReadShuiyuanTopic: %+v err=%v", topic, err)
	}
	// Failed remote revoke must keep local key intact for retry.
	if err := client.RevokeAndLogoutShuiyuan(ctx); !core.IsFailureCode(err, core.ErrRevoke) {
		t.Fatalf("expected revoke error, got %v", err)
	}
	if st := client.CheckService(ctx, core.ServiceShuiyuan); st.State != "connected" {
		t.Fatalf("expected connected after failed revoke, got %+v", st)
	}
	revokeFail = false
	if err := client.RevokeAndLogoutShuiyuan(ctx); err != nil {
		t.Fatalf("RevokeAndLogoutShuiyuan retry failed: %v", err)
	}
	if st := client.CheckService(ctx, core.ServiceShuiyuan); st.State != "signed_out" {
		t.Fatalf("expected signed_out after revoke, got %+v", st)
	}
}
