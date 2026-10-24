package tooling

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func metadataClient(responses map[string]string) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		body, ok := responses[r.URL.String()]
		if !ok {
			return nil, fmt.Errorf("測試禁止未指定的網路請求：%s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: r}, nil
	})}
}

func TestRemovedToolsCannotQueryNetwork(t *testing.T) {
	for _, kind := range []string{"aapt2", "unknown"} {
		calls := 0
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) { calls++; return nil, fmt.Errorf("不應連線") })}
		if _, err := latest(context.Background(), kind, client); err == nil || calls != 0 {
			t.Fatal("退役工具仍查詢網路", kind, calls, err)
		}
	}
}

func TestLatestSDKStableWindows(t *testing.T) {
	archive := `<archive><host-os>windows</host-os><complete><size>1234</size><checksum type="sha1">` + strings.Repeat("a", 40) + `</checksum><url>platform-tools_r38.1.2-win.zip</url></complete></archive>`
	x := `<repository><channel id="stable-channel">stable</channel><channel id="preview-channel">beta</channel><remotePackage path="platform-tools"><revision><major>99</major></revision><channelRef ref="preview-channel"/><archives>` + archive + `</archives></remotePackage><remotePackage path="platform-tools"><revision><major>38</major><minor>1</minor><micro>2</micro></revision><channelRef ref="stable-channel"/><archives>` + archive + `</archives></remotePackage></repository>`
	s, err := latest(context.Background(), "adb", metadataClient(map[string]string{sdkRepository: x}))
	if err != nil || s.Version != "38.1.2" || s.Algorithm != "SHA-1" || s.Size != 1234 || s.SHA256 != "" {
		t.Fatal(s, err)
	}
	for _, invalid := range []string{strings.ReplaceAll(x, `type="sha1"`, `type="md5"`), strings.ReplaceAll(x, "platform-tools_r38.1.2-win.zip", "../evil.zip"), "<broken>"} {
		if _, err := latest(context.Background(), "adb", metadataClient(map[string]string{sdkRepository: invalid})); err == nil {
			t.Fatal("接受異常清單")
		}
	}
}

func TestMetadataBoundsCancelAndSource(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := metadata(ctx, metadataClient(map[string]string{sdkRepository: "data"}), sdkRepository, 5); err == nil {
		t.Fatal("未取消")
	}
	if _, err := metadata(context.Background(), metadataClient(map[string]string{sdkRepository: "123456"}), sdkRepository, 5); err == nil {
		t.Fatal("未限制大小")
	}
	if _, err := metadata(context.Background(), metadataClient(nil), "https://example.org/a", 5); err == nil {
		t.Fatal("接受非官方來源")
	}
}
