package it

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const itGuideSample = `<title>无线网络-上海交通大学网络信息中心</title>
<div class="fu-top"><ul><li>服务介绍</li><li>使用说明</li><li>常见问题</li></ul></div>
<div class="fu-con">
<div class="fu-one view-cnt"><a href="../info/1111/123.htm">宣传</a></div>
<div class="fu-one"><ul class="data-list">
<li><a href="../info/1215/2711.htm">eduroam无线网络使用说明</a></li>
<li><a href="https://untrusted.invalid">secret-marker</a></li>
<li><a href="../info/1215/2711.htm?token=secret-marker">含参数</a></li>
</ul></div>
<div class="fu-one"><ul class="data-list">
<li><a href="../info/1214/3566.htm">如何连接？</a></li>
<li><a href="../info/1214/3566.htm">重复</a></li>
</ul></div>
<div class="fu-one"><ul class="data-list"><li><a href="../info/1214/122.htm">旧版</a></li></ul></div></div>`

func TestITGuidesOnlyCurrentArticles(t *testing.T) {
	const article = `<div class="view-title">如何连接？</div>
<div class="view-info">更新日期：2024年11月29日 11:06</div>
<div class="v_news_content"><p>参见<a href="https://untrusted.invalid">图示</a>。</p><img src="https://untrusted.invalid"><script>secret-marker</script></div>`
	body := article
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case "https://net.sjtu.edu.cn/xxfw/wxwl.htm":
			return servicetest.HTML(200, itGuideSample), nil
		case "https://net.sjtu.edu.cn/info/1214/3566.htm":
			return servicetest.HTML(200, body), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})}}
	list, text, err := c.ListITGuides(t.Context(), ITGuidesQuery{Query: "ＥＤＵＲＯＡＭ"})
	if err != nil || len(list.Items) != 1 || list.Items[0].Service != "wifi" || !strings.Contains(text, "service=wifi") || calls != 0 {
		t.Fatal(list, text, err)
	}
	for _, id := range []string{"wifi/1214/../../", "vpn/1/2?a=b", "bad/1214/3566", "https://untrusted.invalid"} {
		if _, _, err := c.ReadITGuide(t.Context(), ITGuideReadQuery{ID: id}); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(id, err, calls)
		}
	}
	list, text, err = c.ListITGuides(t.Context(), ITGuidesQuery{Service: "wifi"})
	if err != nil || len(list.Items) != 2 || list.Items[0].Section != "使用说明" || list.Items[1].Section != "常见问题" || strings.Contains(text, "secret-marker") {
		t.Fatal(list, text, err)
	}
	list, _, err = c.ListITGuides(t.Context(), ITGuidesQuery{Service: "wifi", Query: "连接"})
	if err != nil || len(list.Items) != 1 || list.Items[0].ID != "wifi/1214/3566" {
		t.Fatal(list, err)
	}
	if _, _, err := c.ReadITGuide(t.Context(), ITGuideReadQuery{ID: "wifi/1214/122"}); !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatal(err)
	}
	read := ITGuideReadQuery{ID: list.Items[0].ID}
	item, text, err := c.ReadITGuide(t.Context(), read)
	if err != nil || item.Body != "参见图示。" || item.Updated != "2024年11月29日 11:06" || strings.Contains(text, "secret-marker") || strings.Contains(text, "untrusted.invalid") {
		t.Fatal(item, text, err)
	}
	for _, bad := range []string{strings.Replace(article, "如何连接？", "另一个问题", 1), strings.Replace(article, "v_news_content", "unknown", 1)} {
		body = bad
		if _, _, err := c.ReadITGuide(t.Context(), read); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(err)
		}
	}
}

func TestITGuideSpecialTabs(t *testing.T) {
	const ipv6 = `<title>IPv6-上海交通大学网络信息中心</title><ul class="fu-top"><li>概述</li><li>服务介绍</li></ul>
<div class="fu-con"><div class="fu-one"></div><div class="fu-one"><ul class="data-list">
<li><a href="../info/1237/1111.htm">服务介绍</a></li></ul></div></div>`
	const sms = `<title>网络短信-上海交通大学网络信息中心</title><ul class="fu-top"><li>服务介绍</li><li>使用说明</li></ul>
<div class="fu-con"><div class="fu-one"></div><div class="fu-one"><ul class="data-list">
<li><a href="http://sms.sjtu.edu.cn/SMS/pages/help.htm#h08">个人费用查询</a></li></ul></div></div>`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/xxfw/IPv6.htm":
			return servicetest.HTML(200, ipv6), nil
		case "/xxfw/wldx.htm":
			return servicetest.HTML(200, sms), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})}}
	p, _, err := c.ListITGuides(t.Context(), ITGuidesQuery{Service: "ipv6"})
	if err != nil || len(p.Items) != 1 || p.Items[0].Section != "服务介绍" {
		t.Fatal(p, err)
	}
	p, text, err := c.ListITGuides(t.Context(), ITGuidesQuery{Service: "sms"})
	if err != nil || len(p.Items) != 0 || !strings.Contains(text, itSite+"/xxfw/wldx.htm") || strings.Contains(text, "sms.sjtu.edu.cn") {
		t.Fatal(p, text, err)
	}
}

func TestITGuidesRejectWrongOrBrokenPanels(t *testing.T) {
	for _, body := range []string{"", strings.Replace(itGuideSample, "无线网络-", "邮箱-", 1), strings.Replace(itGuideSample, "data-list", "other", 1), strings.Replace(itGuideSample, "常见问题", "旧版", 1)} {
		c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(*http.Request) (*http.Response, error) { return servicetest.HTML(200, body), nil })}}
		if _, _, err := c.ListITGuides(t.Context(), ITGuidesQuery{Service: "wifi"}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(err)
		}
	}
}
