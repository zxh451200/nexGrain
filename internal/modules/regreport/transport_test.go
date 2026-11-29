package regreport

import (
	"context"
	"errors"
	"testing"
)

// TestUploaderRegistry 注册表：Names 含 mock，New 命中返回实例、未知名字返回 false。
func TestUploaderRegistry(t *testing.T) {
	names := Names()
	if len(names) == 0 || names[0] != "mock" {
		t.Fatalf("Names=%v，应含 mock", names)
	}
	u, ok := New("mock")
	if !ok || u == nil || u.Name() != "mock" {
		t.Fatalf("New(mock)=%v ok=%v", u, ok)
	}
	if u, ok := New("nope"); ok || u != nil {
		t.Fatalf("未知名字应返回 false，实际 %v ok=%v", u, ok)
	}
}

// TestMockUploaderDefaultOk 默认上传器返回 {Code:0, Message:"ok"}、nil 错误。
func TestMockUploaderDefaultOk(t *testing.T) {
	res, err := MockUploader{}.Upload(context.Background(), "", []byte(`{}`))
	if err != nil || res.Code != 0 || res.Message != "ok" {
		t.Fatalf("默认上传应成功: res=%+v err=%v", res, err)
	}
}

// TestMockUploaderInjectedFailure 注入失败钩子后按钩子返回。
func TestMockUploaderInjectedFailure(t *testing.T) {
	u := MockUploader{Fail: func(context.Context, string, []byte) (Result, error) {
		return Result{Code: 7, Message: "no"}, errors.New("no")
	}}
	res, err := u.Upload(context.Background(), "", nil)
	if err == nil || res.Code != 7 || res.Message != "no" {
		t.Fatalf("注入失败钩子未生效: res=%+v err=%v", res, err)
	}
}
