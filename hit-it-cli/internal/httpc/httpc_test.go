package httpc

import (
	"net/http"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestDirectClientDoesNotUseProxy(t *testing.T) {
	client := New(5 * time.Second)
	transport, ok := client.HTTP.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("unexpected transport type %T", client.HTTP.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("direct transport must not use proxy")
	}
}

func TestDecodeTextGBKAndUTF8(t *testing.T) {
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("中文"))
	if err != nil {
		t.Fatal(err)
	}
	if got := DecodeText(gbk); got != "中文" {
		t.Fatalf("DecodeText(GBK)=%q", got)
	}
	if got := DecodeText([]byte("中文")); got != "中文" {
		t.Fatalf("DecodeText(UTF8)=%q", got)
	}
}
