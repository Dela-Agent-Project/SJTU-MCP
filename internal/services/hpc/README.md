# 交我算

## 软件与网络

用 `list_sjtu_hpc_partitions` 查看[计算系统](https://docs.hpc.sjtu.edu.cn/system/computesystem.html)里每个队列的硬件和节点总数。可在本机按多个关键词筛选，例如 `sjtu-mcp hpc partitions --query "思源 A100"`。

表中 `debug/small/cpu` 等共用一行的队列会原样保留。节点数来自手册，实际可用量和排队情况要在平台查看。查询不连接计算节点。需要作业提交和账号说明时，用 `search_sjtu_hpc_docs` 查手册。
