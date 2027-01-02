# 图书馆

## 学习空间

**查书与找书**

用 `search_sjtu_library_books` 按书名、作者或 ISBN 检索[图书馆馆藏目录](https://dainizhaoshu.lib.sjtu.edu.cn/opac-mobile/)。关键词会发送给馆方。核对版本后，把返回的 `id` 传给 `get_sjtu_library_holdings`，按副本查看馆藏地、架位、索书号及借出情况。

```sh
sjtu-mcp library books --query 计算机网络 --json
sjtu-mcp library holdings --id a6438332-dbff-4486-a5e5-09309099ab11
```

`bookStatus` 是馆方的流通规则，如短期外借、仅供阅览。`borrowed` 单独表示借出情况，缺省时未知。未标借出的副本也可能暂时不在架。未列出副本时可查其他版本。两个命令均支持 `--page`，只读公开书目，不查个人借阅记录。
