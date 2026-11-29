package apperr

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChineseMessages(t *testing.T) {
	cases := []struct {
		code Code
		in   string
		want string
	}{
		{CodeValidation, "name is required", "请填写名称"},
		{CodeForbidden, "missing permission: sales.sales_order.view", "缺少权限：sales.sales_order.view"},
		{CodeConflict, "document has downstream documents; unapprove or void them first", "单据已被下游单据或生产工单使用，请先处理下游单据"},
		{CodeValidation, "some untranslated business rule", "输入内容有误，请检查填写内容后重试"},
		{CodeInternal, "internal server error", "服务器处理失败，请稍后重试"},
		{CodeInsufficientStock, "insufficient stock", "库存不足，请检查所选仓库和商品数量"},
		{CodeValidation, "库存不足：商品 A 在仓库 B 可用 0", "库存不足：商品 A 在仓库 B 可用 0"},
	}
	for _, tc := range cases {
		if got := Chinese(tc.code, tc.in); got != tc.want {
			t.Fatalf("Chinese(%s, %q) = %q, want %q", tc.code, tc.in, got, tc.want)
		}
	}
}

func TestErrorSerializesChineseMessage(t *testing.T) {
	err := Validation("name is required").WithField("name", "name is required")
	raw, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		t.Fatalf("marshal: %v", marshalErr)
	}
	text := string(raw)
	for _, want := range []string{`"message_zh":"请填写名称"`, `"message_key":"VALIDATION_FAILED"`, `"message_zh":"请填写名称"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("error JSON %s does not contain %s", text, want)
		}
	}
}
