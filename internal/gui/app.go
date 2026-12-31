package gui

import (
	"embed"
	"io/fs"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

//go:embed all:web
var webAssets embed.FS

// Run starts the MyGO desktop application with the embedded web frontend.
func Run(svc *services.Client, initialTab string) error {
	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		return err
	}
	mygo.SetFrontend(sub)
	mygo.Bind(NewAPI(svc, initialTab))

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "sjtu-mcp",
			Width:           820,
			Height:          620,
			MinWidth:        620,
			MinHeight:       460,
			BackgroundColor: "light-dark(#f4f4f6, #1a1a1e)",
			URL:             "/",
		})
	})

	return mygo.App.Run()
}
