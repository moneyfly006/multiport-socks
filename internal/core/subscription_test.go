package core

import (
	"testing"
)

func TestUpdateSubscription(t *testing.T) {
	c, _, dir := newTestCore(t)

	if err := c.AddSubscription("旧名字", "https://example.com/a?token=aaaa", "ua-old"); err != nil {
		t.Fatalf("AddSubscription: %v", err)
	}
	st := c.State()
	if len(st.Subscriptions) != 1 {
		t.Fatalf("订阅数 = %d，期望 1", len(st.Subscriptions))
	}
	sub := st.Subscriptions[0]

	sub.Name = "新名字"
	sub.URL = "https://example.com/b?token=bbbb"
	sub.UA = "v2rayN/6.42"
	if err := c.UpdateSubscription(sub); err != nil {
		t.Fatalf("UpdateSubscription: %v", err)
	}
	got := c.State().Subscriptions[0]
	if got.Name != "新名字" || got.URL != sub.URL || got.UA != sub.UA {
		t.Fatalf("内存中未更新：%+v", got)
	}

	// 重新打开同一数据目录，确认已持久化到 SQLite。
	c2, err := New(dir)
	if err != nil {
		t.Fatalf("重新打开 Core: %v", err)
	}
	defer c2.Close()
	subs := c2.State().Subscriptions
	if len(subs) != 1 || subs[0].Name != "新名字" || subs[0].URL != sub.URL {
		t.Fatalf("持久化后不一致：%+v", subs)
	}

	// 非法 URL 应被拒绝并保留原值。
	bad := got
	bad.URL = "ftp://example.com/x"
	if err := c.UpdateSubscription(bad); err == nil {
		t.Fatal("非法 URL 应返回错误")
	}
	if c.State().Subscriptions[0].URL != sub.URL {
		t.Fatal("非法 URL 被写入了")
	}

	// 不存在的订阅应报错。
	missing := got
	missing.ID = "not-exist"
	if err := c.UpdateSubscription(missing); err == nil {
		t.Fatal("不存在的订阅应返回错误")
	}
}
