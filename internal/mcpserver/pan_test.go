package mcpserver

import (
	"testing"
)

func TestPanToolArguments(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_pan_directory", map[string]any{"path": "/"}, "login pan"},
		{"list_pan_directory", map[string]any{"path": "/../secret"}, "参数无效"},
		{"get_pan_info", map[string]any{"path": "/"}, "login pan"},
		{"download_pan_file", map[string]any{"path": "/a.pdf", "confirmSave": false}, "confirmSave"},
		{"download_pan_file", map[string]any{"path": "/", "confirmSave": true}, "非空云盘文件路径"},
		{"download_pan_file", map[string]any{"path": "/a.pdf", "confirmSave": true}, "login pan"},
		{"create_pan_directory", map[string]any{"path": "/"}, "非空云盘目录路径"},
		{"create_pan_directory", map[string]any{"path": "/new"}, "login pan"},
		{"upload_pan_file", map[string]any{"path": "/", "localPath": "/tmp/a.txt"}, "非空的目标云盘文件路径"},
		{"upload_pan_file", map[string]any{"path": "/a.txt", "localPath": "/tmp/a.txt"}, "login pan"},
	})
}
