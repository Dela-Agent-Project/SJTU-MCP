package services

import (
	"net/http"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/canvas"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jcourse"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/mail"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/share"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shuiyuan"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/teaching"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/wj"
)

// Client bundles dependencies for campus service operations so tests can inject mocks.
type Client struct {
	Store      *core.Store
	HTTP       *http.Client
	MailDialer mail.MailDialer
	Now        func() time.Time
}

// NewClient constructs a production services Client backed by store.
func NewClient(store *core.Store) *Client {
	if store == nil {
		store = core.DefaultStore()
	}
	return &Client{
		Store: store,
		HTTP:  core.NewManualHTTPClient(),
		Now:   time.Now,
	}
}

// Public deliberately leaves out the credential store, mail dialer and cookie jar.
func (c *Client) Public() shared.Public {
	return shared.NewPublic(c.HTTP, c.Now)
}

func (c *Client) session() account.Session {
	return account.Session{Store: c.Store, HTTP: c.HTTP, Now: c.Now}
}

func (c *Client) Teaching() *teaching.Client {
	return &teaching.Client{Session: c.session()}
}

func (c *Client) Canvas() *canvas.Client {
	return &canvas.Client{Session: c.session()}
}

func (c *Client) Mail() *mail.Client {
	return &mail.Client{Session: c.session(), MailDialer: c.MailDialer}
}

func (c *Client) JCourse() *jcourse.Client {
	return &jcourse.Client{Session: c.session()}
}

func (c *Client) Shuiyuan() *shuiyuan.Client {
	return &shuiyuan.Client{Session: c.session()}
}

func (c *Client) Share() *share.Client {
	return &share.Client{Session: c.session()}
}

func (c *Client) Activity() *activity.Client {
	return &activity.Client{Session: c.session()}
}

func (c *Client) WJ() *wj.Client {
	return &wj.Client{Session: c.session()}
}

func (c *Client) Pan() *pan.Client {
	return &pan.Client{Session: c.session()}
}
