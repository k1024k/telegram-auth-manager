package tgcommon

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gotd/td/tgerr"
)

func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, recorder.Body.String())
	}
	return body
}

func newTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	return c, recorder
}

func TestWriteContextError(t *testing.T) {
	c, recorder := newTestContext()
	if !WriteContextError(c, context.DeadlineExceeded, "sess-1") {
		t.Fatal("deadline exceeded must be handled")
	}
	body := decodeBody(t, recorder)
	if body["code"] != float64(504) || body["type"] != "timeout" || body["session"] != "sess-1" {
		t.Fatalf("unexpected body: %v", body)
	}

	c, recorder = newTestContext()
	if !WriteContextError(c, context.Canceled, "") {
		t.Fatal("canceled must be handled")
	}
	body = decodeBody(t, recorder)
	if body["code"] != float64(408) || body["type"] != "canceled" {
		t.Fatalf("unexpected body: %v", body)
	}
	if _, ok := body["session"]; ok {
		t.Fatalf("empty session must not be included: %v", body)
	}

	c, _ = newTestContext()
	if WriteContextError(c, tgerr.New(400, "OTHER"), "s") {
		t.Fatal("non-context error must not be handled")
	}
}

func TestWriteTelegramRPCError(t *testing.T) {
	c, recorder := newTestContext()
	err := tgerr.New(401, "AUTH_KEY_UNREGISTERED")
	if !WriteTelegramRPCError(c, err, "sess-2") {
		t.Fatal("tgerr error must be handled")
	}
	body := decodeBody(t, recorder)
	if body["code"] != float64(401) || body["rpc_type"] != "AUTH_KEY_UNREGISTERED" || body["session"] != "sess-2" {
		t.Fatalf("unexpected body: %v", body)
	}

	c, recorder = newTestContext()
	err = &tgerr.Error{Code: 406, Type: "FRESH_RESET_AUTHORISATION_FORBIDDEN"}
	if !WriteTelegramRPCError(c, err, "") {
		t.Fatal("empty-message tgerr must be handled")
	}
	body = decodeBody(t, recorder)
	if body["message"] != "FRESH_RESET_AUTHORISATION_FORBIDDEN" {
		t.Fatalf("message fallback = %v", body["message"])
	}
	if _, ok := body["session"]; ok {
		t.Fatalf("empty session must not be included: %v", body)
	}

	c, _ = newTestContext()
	if WriteTelegramRPCError(c, context.DeadlineExceeded, "") == false {
		t.Fatal("context error must be delegated")
	}

	c, _ = newTestContext()
	if WriteTelegramRPCError(c, &testPlainError{}, "") {
		t.Fatal("plain error must not be handled")
	}
}

type testPlainError struct{}

func (testPlainError) Error() string { return "plain" }
