package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

type authSignInAPIStub struct {
	request *tg.AuthSignInRequest
	result  tg.AuthAuthorizationClass
	err     error
}

func (s *authSignInAPIStub) AuthSignIn(_ context.Context, request *tg.AuthSignInRequest) (tg.AuthAuthorizationClass, error) {
	s.request = request
	return s.result, s.err
}

func TestSignInWithCode(t *testing.T) {
	api := &authSignInAPIStub{result: &tg.AuthAuthorization{}}
	result, err := signInWithCode(context.Background(), api, "+123456789", "phone-code-hash", "12345")
	if err != nil {
		t.Fatalf("signInWithCode returned error: %v", err)
	}
	if result != api.result {
		t.Fatalf("expected API authorization result, got %T", result)
	}
	want := &tg.AuthSignInRequest{
		PhoneNumber:   "+123456789",
		PhoneCodeHash: "phone-code-hash",
		PhoneCode:     "12345",
	}
	if api.request.PhoneNumber != want.PhoneNumber ||
		api.request.PhoneCodeHash != want.PhoneCodeHash ||
		api.request.PhoneCode != want.PhoneCode {
		t.Fatalf("unexpected AuthSignIn request: got %+v, want %+v", api.request, want)
	}
}

func TestApiSendAuthCodeValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/auth/code/send?session=missing-code", nil)
	apiSendAuthCode(c)

	var response struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Code != http.StatusBadRequest || response.Message != "code is required" {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestValidateAuthSignInInput(t *testing.T) {
	tests := []struct {
		name        string
		phone       string
		phoneHash   string
		wantMessage string
	}{
		{name: "phone required", phoneHash: "hash", wantMessage: "phone is missing from telegram session"},
		{name: "hash required", phone: "+123456789", wantMessage: "phone_code_hash is missing from telegram session"},
		{name: "both required", phone: "+123456789", phoneHash: "hash"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateAuthSignInInput(test.phone, test.phoneHash)
			if test.wantMessage == "" {
				if err != nil {
					t.Fatalf("unexpected validation error: %v", err)
				}
				return
			}
			if err == nil || err.Error() != test.wantMessage {
				t.Fatalf("expected validation error %q, got %v", test.wantMessage, err)
			}
		})
	}
}

func validCreateAndroidClientRequest() createAndroidClientRequest {
	return createAndroidClientRequest{
		DC:             2,
		Layer:          233,
		AppVersion:     "1.0",
		DeviceModel:    "Android device",
		SystemLangCode: "en-US",
		SystemVersion:  "Android 14",
		LangCode:       "en",
	}
}

func TestValidateCreateAndroidClientRequest(t *testing.T) {
	request := validCreateAndroidClientRequest()
	if request.Phone != "" {
		t.Fatal("expected phone to be optional for Android client creation")
	}
	if err := validateCreateAndroidClientRequest(request); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}

	tests := []struct {
		name string
		edit func(*createAndroidClientRequest)
		want string
	}{
		{name: "dc", edit: func(r *createAndroidClientRequest) { r.DC = 0 }, want: "dc is required"},
		{name: "layer", edit: func(r *createAndroidClientRequest) { r.Layer = 0 }, want: "layer is required"},
		{name: "appVersion", edit: func(r *createAndroidClientRequest) { r.AppVersion = "" }, want: "appVersion is required"},
		{name: "deviceModel", edit: func(r *createAndroidClientRequest) { r.DeviceModel = "" }, want: "deviceModel is required"},
		{name: "systemLangCode", edit: func(r *createAndroidClientRequest) { r.SystemLangCode = "" }, want: "systemLangCode is required"},
		{name: "systemVersion", edit: func(r *createAndroidClientRequest) { r.SystemVersion = "" }, want: "systemVersion is required"},
		{name: "langCode", edit: func(r *createAndroidClientRequest) { r.LangCode = "" }, want: "langCode is required"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := validCreateAndroidClientRequest()
			test.edit(&request)
			if err := validateCreateAndroidClientRequest(request); err == nil || err.Error() != test.want {
				t.Fatalf("expected validation error %q, got %v", test.want, err)
			}
		})
	}
}

func TestBuildAndroidDeviceConfig(t *testing.T) {
	const deviceToken = "__FIREBASE_GENERATING_SINCE_123__"
	params := buildAndroidDeviceParams(deviceToken, defaultTzOffset, "org.telegram.messenger")

	values := make(map[string]interface{}, len(params.Value))
	for _, value := range params.Value {
		switch v := value.Value.(type) {
		case *tg.JSONString:
			values[value.Key] = v.Value
		case *tg.JSONNumber:
			values[value.Key] = v.Value
		}
	}
	if values["device_token"] != deviceToken || values["data"] != androidCertificateFingerprint {
		t.Fatalf("Android device params lost input values: %#v", values)
	}
	if values["package_id"] != "org.telegram.messenger" || values["installer"] != "com.android.vending" {
		t.Fatalf("unexpected Android device identity: %#v", values)
	}

	config := createAndroidDeviceConfig(&params, "1.2", "Model", "en-US", "Android 14", "en")
	if config.LangPack != "android" || config.AppVersion != "1.2" || config.DeviceModel != "Model" {
		t.Fatalf("unexpected Android device config: %+v", config)
	}
}

func TestCreateAndroidClientRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerRoutes(router)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/client/android/create", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var response struct {
		Status  string `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Status != "error" || response.Code != http.StatusBadRequest || response.Message != "dc is required" {
		t.Fatalf("unexpected validation response: %+v", response)
	}
}

func TestSetSessionPhoneFromQuery(t *testing.T) {
	t.Run("phone is required", func(t *testing.T) {
		session := &telegramClientSession{phone: "old-phone"}
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

		phone, ok := setSessionPhoneFromQuery(c, session)
		if ok {
			t.Fatal("expected missing phone to be rejected")
		}
		if phone != "" {
			t.Fatalf("expected no phone, got %q", phone)
		}
		if got := session.getPhone(); got != "old-phone" {
			t.Fatalf("expected session phone to remain unchanged, got %q", got)
		}

		var response struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if response.Code != http.StatusBadRequest || response.Message != "phone is required" {
			t.Fatalf("unexpected response: %+v", response)
		}
	})

	t.Run("phone updates session", func(t *testing.T) {
		session := &telegramClientSession{}
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		query := url.Values{"phone": []string{"+123456789"}}
		c.Request = httptest.NewRequest(http.MethodGet, "/?"+query.Encode(), nil)

		phone, ok := setSessionPhoneFromQuery(c, session)
		if !ok {
			t.Fatal("expected phone to be accepted")
		}
		if phone != "+123456789" {
			t.Fatalf("expected request phone, got %q", phone)
		}
		if got := session.getPhone(); got != phone {
			t.Fatalf("expected session phone %q, got %q", phone, got)
		}
	})
}

func TestTelegramClientSessionPhoneConcurrentAccess(t *testing.T) {
	session := &telegramClientSession{}
	const workers = 8
	const iterations = 100

	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				session.setPhone(strconv.Itoa(worker*iterations + i))
				_ = session.getPhone()
				session.setPhoneCodeHash(strconv.Itoa(worker*iterations + i))
				_ = session.getPhoneCodeHash()
			}
		}(worker)
	}
	wg.Wait()
}

func TestDecodeLogoutTokens(t *testing.T) {
	raw := []byte{0x01, 0x02, 0x03, 0x04, 0x05}
	hexValue := "0x" + hex.EncodeToString(raw)

	cases := []struct {
		name   string
		values []string
		expect int
		fail   bool
	}{
		{name: "empty", values: nil, expect: 0},
		{name: "base64", values: []string{base64.StdEncoding.EncodeToString(raw)}, expect: 1},
		{name: "hex", values: []string{hexValue}, expect: 1},
		{name: "both", values: []string{base64.StdEncoding.EncodeToString(raw), hexValue}, expect: 2},
		{name: "blank", values: []string{"   "}, fail: true},
		{name: "bad", values: []string{"not*base64"}, fail: true},
		{name: "too many", values: []string{"", "", "", "", "", "", "", "", ""}, fail: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := decodeLogoutTokens(tc.values)
			if tc.fail {
				if err == nil {
					t.Fatalf("expected error, got %d tokens", len(tokens))
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(tokens) != tc.expect {
				t.Fatalf("expected %d tokens, got %d", tc.expect, len(tokens))
			}
			for _, token := range tokens {
				if len(token) != len(raw) {
					t.Fatalf("expected %d bytes, got %d", len(raw), len(token))
				}
			}
		})
	}
}

func TestBuildCodeSettingsLogoutTokens(t *testing.T) {
	tokens := [][]byte{{0x0a, 0x0b}}

	ios := buildIOSCodeSettings("", tokens)
	if got, ok := ios.GetLogoutTokens(); !ok || len(got) != 1 {
		t.Fatalf("ios logout tokens not set: %v %v", got, ok)
	}
	if ios.GetAllowFirebase() != true {
		t.Fatal("ios allowFirebase should be true")
	}

	android := buildAndroidCodeSettings(tokens)
	if got, ok := android.GetLogoutTokens(); !ok || len(got) != 1 {
		t.Fatalf("android logout tokens not set: %v %v", got, ok)
	}
	if token, _ := android.GetToken(); token != "" {
		t.Fatal("android should not carry an APNS token")
	}

	empty := buildAndroidCodeSettings(nil)
	if _, ok := empty.GetLogoutTokens(); ok {
		t.Fatal("nil tokens should not set logout_tokens flag")
	}
}

func TestSessionPasswordNeededDetection(t *testing.T) {
	rpcErr := &tgerr.Error{Code: 401, Type: "SESSION_PASSWORD_NEEDED", Message: "SESSION_PASSWORD_NEEDED"}
	wrapped := fmt.Errorf("rpcDoRequest: %w", rpcErr)
	if !tgerr.Is(wrapped, "SESSION_PASSWORD_NEEDED") {
		t.Fatal("wrapped SESSION_PASSWORD_NEEDED must be detected")
	}
	if tgerr.Is(wrapped, "CODE_INVALID") {
		t.Fatal("unrelated rpc type must not match")
	}
}

func TestGenerateSessionIDPlatform(t *testing.T) {
	for _, tc := range []struct {
		platform string
		prefix   string
	}{
		{"ios", "ios-"},
		{"android", "android-"},
		{"ANDROID", "android-"},
		{"  ios  ", "ios-"},
		{"", "ios-"},
	} {
		id, err := generateSessionID(tc.platform)
		if err != nil {
			t.Fatalf("generateSessionID(%q): %v", tc.platform, err)
		}
		if !strings.HasPrefix(id, tc.prefix) {
			t.Fatalf("generateSessionID(%q) = %q, want prefix %q", tc.platform, id, tc.prefix)
		}
		if len(id) != len(tc.prefix)+24 {
			t.Fatalf("generateSessionID(%q) = %q, want 24 hex chars after prefix", tc.platform, id)
		}
	}
}

func TestTelegramClientSessionAuthorized(t *testing.T) {
	session := &telegramClientSession{}
	if session.isAuthorized() {
		t.Fatal("new session should not be authorized")
	}
	session.setAuthorized(true)
	if !session.isAuthorized() {
		t.Fatal("session should be authorized after success")
	}
	session.setAuthorized(false)
	if session.isAuthorized() {
		t.Fatal("session should be unauthorized when a new attempt starts")
	}
}

func TestIsSentCodePaymentRequired(t *testing.T) {
	cases := []struct {
		message string
		want    bool
	}{
		{"rpcDoRequest: unable to decode boxed value: unable to decode AuthSentCodeClass: unexpected id 0xd7cef980", true},
		{"auth.sentCodePaymentRequired", true},
		{"rpc error code 400: PHONE_NUMBER_INVALID", false},
		{"", false},
	}
	for _, tc := range cases {
		var err error
		if tc.message != "" {
			err = fmt.Errorf("%s", tc.message)
		}
		if got := isSentCodePaymentRequired(err); got != tc.want {
			t.Fatalf("isSentCodePaymentRequired(%q) = %v, want %v", tc.message, got, tc.want)
		}
	}
}

func TestAuthSentCodePaymentRequiredRoundTrip(t *testing.T) {
	src := &tg.AuthSentCodePaymentRequired{
		StoreProduct:  "premium_1y",
		PhoneCodeHash: "abcdef0123456789",
	}
	if got := src.TypeID(); got != 0xd7cef980 {
		t.Fatalf("TypeID = %#x, want 0xd7cef980", got)
	}

	var buf bin.Buffer
	buf.PutID(tg.AuthSentCodePaymentRequiredTypeID)
	if err := src.EncodeBare(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}

	var box tg.AuthSentCodeBox
	out := bin.Buffer{Buf: buf.Copy()}
	if err := box.Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	decoded, ok := box.SentCode.(*tg.AuthSentCodePaymentRequired)
	if !ok {
		t.Fatalf("decoded type = %T, want *tg.AuthSentCodePaymentRequired", box.SentCode)
	}
	if decoded.StoreProduct != src.StoreProduct || decoded.PhoneCodeHash != src.PhoneCodeHash {
		t.Fatalf("roundtrip mismatch: %+v", decoded)
	}
}

func TestAuthSentCodePaymentRequiredLegacyRoundTrip(t *testing.T) {
	src := &tg.AuthSentCodePaymentRequiredLegacy{
		StoreProduct:        "premium_1y",
		PhoneCodeHash:       "0123456789abcdef",
		SupportEmailAddress: "support@telegram.org",
		SupportEmailSubject: "SMS fee",
		PremiumDays:         365,
		Currency:            "USD",
		Amount:              499,
	}
	if got := src.TypeID(); got != 0xf8827ebf {
		t.Fatalf("TypeID = %#x, want 0xf8827ebf", got)
	}

	var buf bin.Buffer
	buf.PutID(tg.AuthSentCodePaymentRequiredLegacyTypeID)
	if err := src.EncodeBare(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}

	var box tg.AuthSentCodeBox
	out := bin.Buffer{Buf: buf.Copy()}
	if err := box.Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	decoded, ok := box.SentCode.(*tg.AuthSentCodePaymentRequiredLegacy)
	if !ok {
		t.Fatalf("decoded type = %T, want legacy", box.SentCode)
	}
	if decoded.PremiumDays != 365 || decoded.Currency != "USD" || decoded.Amount != 499 {
		t.Fatalf("roundtrip mismatch: %+v", decoded)
	}
}

func TestSentCodePaymentInfo(t *testing.T) {
	hash, product, extras, ok := sentCodePaymentInfo(&tg.AuthSentCodePaymentRequired{
		StoreProduct: "sku", PhoneCodeHash: "h1",
	})
	if !ok || hash != "h1" || product != "sku" || len(extras) != 0 {
		t.Fatalf("new layout: %q %q %v %v", hash, product, extras, ok)
	}

	hash, product, extras, ok = sentCodePaymentInfo(&tg.AuthSentCodePaymentRequiredLegacy{
		StoreProduct: "sku2", PhoneCodeHash: "h2", PremiumDays: 30, Currency: "EUR", Amount: 199,
	})
	if !ok || hash != "h2" || product != "sku2" {
		t.Fatalf("legacy layout: %q %q %v", hash, product, ok)
	}
	if extras["currency"] != "EUR" || extras["premium_days"] != 30 || extras["amount"] != int64(199) {
		t.Fatalf("legacy extras: %v", extras)
	}

	if _, _, _, ok := sentCodePaymentInfo(&tg.AuthSentCode{}); ok {
		t.Fatal("plain sentCode must not be treated as payment")
	}
}

func TestMemorySessionStorageExportable(t *testing.T) {
	var storage session.Storage = &session.StorageMemory{}
	loader := session.Loader{Storage: storage}
	src := &session.Data{
		DC:        2,
		AuthKey:   bytes.Repeat([]byte{0x11}, 256),
		AuthKeyID: []byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	if err := loader.Save(context.Background(), src); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loader.Load(context.Background())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.DC != src.DC || !bytes.Equal(got.AuthKey, src.AuthKey) {
		t.Fatalf("mismatch: dc=%d len=%d", got.DC, len(got.AuthKey))
	}

	sessionRow := &telegramClientSession{storage: storage}
	if sessionRow.storage == nil {
		t.Fatal("memory storage must not be nil")
	}
}

func TestRegisterBuildNetwork(t *testing.T) {
	direct, err := registerBuildNetwork("")
	if err != nil || direct == nil || direct.Proxy() != "" {
		t.Fatalf("direct: %v", err)
	}
	proxied, err := registerBuildNetwork("socks5://127.0.0.1:7890")
	if err != nil || proxied.Proxy() != "socks5://127.0.0.1:7890" {
		t.Fatalf("proxied: %v", err)
	}
	if !proxied.HasDialer() {
		t.Fatal("proxied dialer must not be nil")
	}
	if _, err := registerBuildNetwork("://bad"); err == nil {
		t.Fatal("invalid proxy must fail")
	}
}

func TestRegisterNetworkSwitch(t *testing.T) {
	network, _ := registerBuildNetwork("")
	if got := registerNetworkProxy("missing"); got != "" {
		t.Fatalf("unknown proxy = %q", got)
	}
	registerNetworks.Store("switch-test", network)
	defer registerNetworks.Delete("switch-test")

	target, _ := registerBuildNetwork("socks5://127.0.0.1:7890")
	network.ApplyFrom(target)
	if got := registerNetworkProxy("switch-test"); got != "socks5://127.0.0.1:7890" {
		t.Fatalf("after switch = %q", got)
	}
	network.Set("", nil)
	if got := registerNetworkProxy("switch-test"); got != "" {
		t.Fatalf("after reset = %q", got)
	}
}

func TestRegisterConnState(t *testing.T) {
	state := registerRegisterConnState("conn-test")
	defer registerConnStates.Delete("conn-test")

	if name, ok := state.Status(); name != "connecting" || !ok {
		t.Fatalf("initial = %q,%v", name, ok)
	}
	state.Update(telegram.ConnectionStateReady)
	if name, ok := state.Status(); name != "ready" || !ok {
		t.Fatalf("ready = %q,%v", name, ok)
	}
	state.Update(telegram.ConnectionStateDisconnected)
	if name, ok := state.Status(); name != "reconnecting" || !ok {
		t.Fatalf("reconnecting = %q,%v", name, ok)
	}
	state.BackdateDisconnect(time.Now().Add(-10 * time.Minute))
	if name, ok := state.Status(); name != "unavailable" || ok {
		t.Fatalf("unavailable = %q,%v", name, ok)
	}
	state.ResetAfterProxyChange()
	if name, ok := state.Status(); name != "connecting" || !ok {
		t.Fatalf("after reset = %q,%v", name, ok)
	}
	if name, ok := registerConnStatus("missing"); name != "unknown" || !ok {
		t.Fatalf("missing = %q,%v", name, ok)
	}
}
