package mcpserver

import "testing"

func TestHPCPartitionToolValidation(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_sjtu_hpc_partitions", map[string]any{"query": "\n"}, "参数无效"},
	})
}
