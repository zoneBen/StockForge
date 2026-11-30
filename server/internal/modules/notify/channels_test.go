package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMaskChannelConfig(t *testing.T) {
	cfg := map[string]any{
		"access_key_id":     "AK123",
		"access_key_secret": "top-secret",
		"sign_name":         "StockForge",
		"nested":            map[string]any{"password": "p"},
	}
	masked := MaskChannelConfig(cfg)
	if masked["access_key_secret"] != MaskValue {
		t.Fatalf("secret = %v", masked["access_key_secret"])
	}
	if masked["sign_name"] != "StockForge" {
		t.Fatalf("sign_name = %v", masked["sign_name"])
	}
	nested, _ := masked["nested"].(map[string]any)
	if nested["password"] != MaskValue {
		t.Fatalf("nested password = %v", nested["password"])
	}
	// The original map must not be mutated.
	if cfg["access_key_secret"] != "top-secret" {
		t.Fatal("original config was mutated")
	}
}

func TestMergeChannelConfigPreservesSecrets(t *testing.T) {
	existing := map[string]any{"access_key_id": "AK", "access_key_secret": "secret", "sign_name": "old"}
	incoming := map[string]any{"access_key_id": MaskValue, "access_key_secret": "", "sign_name": "new"}
	out := MergeChannelConfig(existing, incoming)
	if out["access_key_secret"] != "secret" {
		t.Fatalf("secret not preserved: %v", out["access_key_secret"])
	}
	if out["access_key_id"] != "AK" {
		t.Fatalf("masked id not preserved: %v", out["access_key_id"])
	}
	if out["sign_name"] != "new" {
		t.Fatalf("non-secret not updated: %v", out["sign_name"])
	}
}

func TestValidateChannelConfig(t *testing.T) {
	if err := ValidateChannelConfig(ChannelTypeSMSAliyun, map[string]any{}, true); err == nil {
		t.Fatal("missing config accepted")
	}
	complete := map[string]any{
		"access_key_id": "AK", "access_key_secret": "S",
		"sign_name": "sign", "template_code": "TPL",
	}
	if err := ValidateChannelConfig(ChannelTypeSMSAliyun, complete, true); err != nil {
		t.Fatalf("complete config rejected: %v", err)
	}
	if err := ValidateChannelConfig(ChannelTypeSMSAliyun, nil, false); err != nil {
		t.Fatalf("disabled channel rejected: %v", err)
	}
}

func TestProviderStubErrorsAreClear(t *testing.T) {
	stub := providerStub{typ: ChannelTypeWeCom, required: requiredConfigKeys(ChannelTypeWeCom)}
	err := stub.Send(context.Background(), Notification{}, Recipient{UserID: 1}, ChannelConfig{Type: ChannelTypeWeCom, Enabled: false})
	if !errors.Is(err, ErrChannelDisabled) {
		t.Fatalf("disabled error = %v", err)
	}
	err = stub.Send(context.Background(), Notification{}, Recipient{UserID: 1}, ChannelConfig{Type: ChannelTypeWeCom, Enabled: true})
	if !errors.Is(err, ErrChannelNotConfigured) {
		t.Fatalf("missing config error = %v", err)
	}
	err = stub.Send(context.Background(), Notification{}, Recipient{UserID: 1}, ChannelConfig{
		Type: ChannelTypeWeCom, Enabled: true,
		Config: map[string]any{"corp_id": "c", "agent_id": "1", "secret": "s"},
	})
	if !errors.Is(err, ErrChannelNotWired) {
		t.Fatalf("unwired error = %v", err)
	}
	if !strings.Contains(err.Error(), "首期") {
		t.Fatalf("error message = %q", err.Error())
	}
}

func TestInAppChannelPushesToHub(t *testing.T) {
	hub := NewHub(discardLogger())
	conn := newFakeConn(2)
	sub := hub.Subscribe(1, 5, conn)
	defer sub.Close()
	ch := InAppChannel{Hub: hub}
	n := Notification{ID: 77, TenantID: 1, Title: "标题", Body: "内容", Severity: SeverityInfo, CreatedAt: time.Now().UTC()}
	if err := ch.Send(context.Background(), n, Recipient{UserID: 5}, ChannelConfig{Type: ChannelTypeInApp, Enabled: true}); err != nil {
		t.Fatalf("send: %v", err)
	}
	data := waitMessage(t, conn.ch)
	if !strings.Contains(string(data), `"notification"`) || !strings.Contains(string(data), `"77"`) {
		t.Fatalf("message = %s", data)
	}
}

func TestMergeChannelRowsAddsBuiltins(t *testing.T) {
	rows := []ChannelConfig{{Code: "inapp", Type: ChannelTypeInApp, Name: "站内通知", Enabled: false}}
	merged := MergeChannelRows(rows)
	found := false
	for _, cfg := range merged {
		if cfg.Code == "inapp" {
			found = true
			if cfg.Enabled {
				t.Fatal("stored row did not override builtin")
			}
		}
	}
	if !found {
		t.Fatal("inapp missing")
	}
	// Providers not stored are still discoverable.
	count := 0
	for _, cfg := range merged {
		if cfg.Type == ChannelTypeSMSAliyun {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("alias sms channels = %d", count)
	}
}
