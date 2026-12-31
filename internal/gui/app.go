package gui

import (
	"embed"
	"io/fs"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

//go:embed all:web
var webAssets embed.FS

// Run starts the MyGO desktop application with the embedded Dela-inspired web frontend.
func Run(svc *services.Client, initialTab string) error {
	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		return err
	}
	mygo.SetFrontend(sub)
	mygo.Bind(NewAPI(svc, initialTab))

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "SJTU-MCP · 交大校园 MCP",
			Width:           980,
			Height:          700,
			MinWidth:        760,
			MinHeight:       540,
			BackgroundColor: "light-dark(#FDF7ED, #171412)",
			URL:             "/",
		})
	})

	return mygo.App.Run()
}
