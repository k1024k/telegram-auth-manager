package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/gin-gonic/gin"
	"github.com/gotd/log/logzap"
	"github.com/gotd/td/apns"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/core-server/internal/tgcommon"
	"github.com/gotd/td/core-server/telethonsession"
	"github.com/gotd/td/crypto"
	"github.com/gotd/td/mt"
	"github.com/gotd/td/mtproto"
	"github.com/gotd/td/proto"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"go.uber.org/zap"
)

const (
	IOSAppId   = 8
	IOSAppHash = "7245de8e747a0d6fbe11f7cc14fcc0bb"
)
const (
	DesktopAppId   = 2040
	DesktopAppHash = "b18441a1ff607e10a989891a5462e627"
)
const (
	WebAppId   = 2496
	WebAppHash = "8da85b0d5bfe62527e5b244c209159c3"
	// web 默认值取自线上 web.telegram.org/k 的 bundle（2026-12-14 抓取）：
	//   App.version = "2.3"，主域下 initConnection 的 app_version = version + " " + suffix("K")
	//   device_model = navigator.userAgent，system_version = navigator.platform
	webDefaultAppVersion  = "2.3 K"
	webDefaultDeviceModel = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	webDefaultSystemVer   = "Win32"
)
const (
	AndroidAppId                  = 4
	AndroidAppHash                = "014b35b6184100b085b0d0572f9b5103"
	androidCertificateFingerprint = "49C1522548EBACD46CE322B6FD47F6092BB745D0F88082145CAF35E14DCC38E1"
)

type apnsSession struct {
	client   *apns.ApnsClient
	jsonData []byte
}

var apnsSessions = struct {
	sync.RWMutex
	items map[string]*apnsSession
}{
	items: make(map[string]*apnsSession),
}

type apnsCreateRequest struct {
	Session string          `json:"session"`
	JSON    json.RawMessage `json:"json"`
	Proxy   *apns.Proxy     `json:"proxy"`
}

type createIOSClientRequest struct {
	Session        string   `json:"session"`
	SessionPath    string   `json:"sessionPath"`
	Phone          string   `json:"phone"`
	DC             int      `json:"dc"`
	DeviceToken    string   `json:"deviceToken"`
	LogoutTokens   []string `json:"logoutTokens,omitempty"`
	Layer          int      `json:"layer"`
	AppVersion     string   `json:"appVersion"`
	DeviceModel    string   `json:"deviceModel"`
	SystemLangCode string   `json:"systemLangCode"`
	SystemVersion  string   `json:"systemVersion"`
	LangCode       string   `json:"langCode"`
	Proxy          string   `json:"proxy"`
	TzOffset       *int     `json:"tz_offset,omitempty"`
}

type createAndroidClientRequest struct {
	Session        string   `json:"session"`
	SessionPath    string   `json:"sessionPath"`
	Phone          string   `json:"phone"`
	DC             int      `json:"dc"`
	LogoutTokens   []string `json:"logoutTokens,omitempty"`
	Layer          int      `json:"layer"`
	AppVersion     string   `json:"appVersion"`
	DeviceModel    string   `json:"deviceModel"`
	SystemLangCode string   `json:"systemLangCode"`
	SystemVersion  string   `json:"systemVersion"`
	LangCode       string   `json:"langCode"`
	Proxy          string   `json:"proxy"`
	TzOffset       *int     `json:"tz_offset,omitempty"`
}

type authWithRecaptchaRequest struct {
	Session string `json:"session"`
	Token   string `json:"token"`
}

type authSignUpRequest struct {
	Session   string `json:"session"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

type setTwoFactorRequest struct {
	Session     string  `json:"session"`
	NewPassword string  `json:"newPassword"`
	OldPassword string  `json:"oldPassword"`
	Hint        string  `json:"hint"`
	Email       *string `json:"email,omitempty"`
}

type switchClientProxyRequest struct {
	Session string `json:"session"`
	// Proxy 为空字符串表示改为直连。
	Proxy string `json:"proxy"`
}

type confirmPasswordEmailRequest struct {
	Session string `json:"session"`
	Code    string `json:"code"`
}

type checkTwoFactorRequest struct {
	Session  string `json:"session"`
	Password string `json:"password"`
}

type exportTelethonRequest struct {
	Session string `json:"session"`
}

type exportSessionMinRequest struct {
	Session string `json:"session"`
}

type telegramClientSession struct {
	client           *telegram.Client
	cancel           context.CancelFunc
	drivenByRun      bool
	storage          session.Storage
	platform         string
	create           int
	dc               int
	phoneMu          sync.RWMutex
	phone            string
	phoneCodeHashMu  sync.RWMutex
	phone_code_hash  string
	lastActionMu     sync.RWMutex
	last_action      string
	last_action_at   int64
	authorizedMu     sync.RWMutex
	authorized       bool
	device_token     string
	logout_tokens    [][]byte
	layer            int
	app_version      string
	device_model     string
	system_lang_code string
	system_version   string
	lang_code        string
	device_params    tg.JSONObject

	// 当前停在哪一步（给「继续注册」用）：payment_required / code_sent /
	// signup_required / password_required / authorized，空表示刚创建
	stepMu    sync.RWMutex
	last_step string
	sent_type string
	next_type string
	payment   map[string]interface{}
}

func (s *telegramClientSession) getPhone() string {
	s.phoneMu.RLock()
	defer s.phoneMu.RUnlock()
	return s.phone
}

func (s *telegramClientSession) setPhone(phone string) {
	s.phoneMu.Lock()
	defer s.phoneMu.Unlock()
	s.phone = phone
}

func (s *telegramClientSession) getPhoneCodeHash() string {
	s.phoneCodeHashMu.RLock()
	defer s.phoneCodeHashMu.RUnlock()
	return s.phone_code_hash
}

func (s *telegramClientSession) setPhoneCodeHash(phoneCodeHash string) {
	s.phoneCodeHashMu.Lock()
	defer s.phoneCodeHashMu.Unlock()
	s.phone_code_hash = phoneCodeHash
}

func (s *telegramClientSession) getLastAction() string {
	s.lastActionMu.RLock()
	defer s.lastActionMu.RUnlock()
	return s.last_action
}

func (s *telegramClientSession) setLastAction(action string) {
	s.lastActionMu.Lock()
	defer s.lastActionMu.Unlock()
	s.last_action = action
	s.last_action_at = time.Now().Unix()
}

// rememberSentCode 记录「已发码」以及通道/备用通道，供「继续注册」还原界面。
func rememberSentCode(session *telegramClientSession, sentCode *tg.AuthSentCode) {
	if session == nil || sentCode == nil {
		return
	}
	sentType, nextType := "", ""
	if sentCode.Type != nil {
		sentType = sentTypeToString(sentCode.Type)
	}
	if sentCode.NextType != nil {
		nextType = sentTypeToString(sentCode.NextType)
	}
	session.setStep("code_sent", sentType, nextType)
}

// setStep 记录「当前停在哪一步」以及验证码通道，供前端「继续注册」还原界面。
func (s *telegramClientSession) setStep(step, sentType, nextType string) {
	s.stepMu.Lock()
	defer s.stepMu.Unlock()
	s.last_step = step
	s.sent_type = sentType
	s.next_type = nextType
	if step != "payment_required" {
		s.payment = nil
	}
}

// setPayment 记录付费授权所需信息（买 Premium 才发码的场景）。
func (s *telegramClientSession) setPayment(info map[string]interface{}) {
	s.stepMu.Lock()
	defer s.stepMu.Unlock()
	s.payment = info
}

// stepSnapshot 一次性取回当前步骤状态，避免多次加锁读到不一致的值。
func (s *telegramClientSession) stepSnapshot() (step, sentType, nextType string, payment map[string]interface{}) {
	s.stepMu.RLock()
	defer s.stepMu.RUnlock()
	return s.last_step, s.sent_type, s.next_type, s.payment
}

// getLastActionAt 返回 last_action 的 Unix 秒时间戳（0 表示还没记过）
func (s *telegramClientSession) getLastActionAt() int64 {
	s.lastActionMu.RLock()
	defer s.lastActionMu.RUnlock()
	return s.last_action_at
}

// getPhoneCodeHash 仅供列表展示判断「是否在等验证码」，不要把 hash 本身返回给前端
func (s *telegramClientSession) hasPhoneCodeHash() bool {
	s.phoneCodeHashMu.RLock()
	defer s.phoneCodeHashMu.RUnlock()
	return s.phone_code_hash != ""
}

// storageKind 返回 "file" 或 "memory"：决定客户端关掉后凭证还在不在
func (s *telegramClientSession) storageKind() string {
	if _, ok := s.storage.(*session.FileStorage); ok {
		return "file"
	}
	return "memory"
}

// isAuthorized 表示该会话是否已经走完注册/登录链路（SignIn、SignUp、2FA 校验、
// 或注册时设置 2FA 成功）。仅用于列表展示，不做实时网络校验。
func (s *telegramClientSession) isAuthorized() bool {
	s.authorizedMu.RLock()
	defer s.authorizedMu.RUnlock()
	return s.authorized
}

func (s *telegramClientSession) setAuthorized(value bool) {
	s.authorizedMu.Lock()
	defer s.authorizedMu.Unlock()
	s.authorized = value
}

func setSessionPhoneFromQuery(c *gin.Context, session *telegramClientSession) (string, bool) {
	phone := c.Query("phone")
	if phone == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "phone is required",
		})
		return "", false
	}

	session.setPhone(phone)
	return phone, true
}

var telegramSessions sync.Map
var authKeyLoginSessions sync.Map

var (
	telegramLoggerOnce sync.Once
	telegramLogger     *zap.Logger
	telegramLoggerErr  error
)

func getTelegramDebugLogger() (*zap.Logger, error) {
	telegramLoggerOnce.Do(func() {
		config := zap.NewDevelopmentConfig()
		config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
		telegramLogger, telegramLoggerErr = config.Build()
	})
	return telegramLogger, telegramLoggerErr
}

const recaptchaCheckPrefix = "RECAPTCHA_CHECK_"

func sentTypeToString(sentCodeType interface {
	TypeID() uint32
	TypeName() string
}) string {
	switch sentCodeType.(type) {
	case *tg.AuthSentCodePaymentRequired:
		return "PaymentRequired"
	case *tg.AuthSentCodeTypeApp:
		return "AppSMS"
	case *tg.AuthSentCodeTypeSMS:
		return "SMS"
	case *tg.AuthCodeTypeSMS:
		return "SMS"
	case *tg.AuthSentCodeTypeCall:
		return "Call"
	case *tg.AuthSentCodeTypeFlashCall:
		return "FlashCall"
	case *tg.AuthSentCodeTypeMissedCall:
		return "MissedCall"
	case *tg.AuthSentCodeTypeFragmentSMS:
		return "FragmentSMS"
	case *tg.AuthSentCodeTypeEmailCode:
		return "EmailCode"
	case *tg.AuthSentCodeTypeSetUpEmailRequired:
		return "EmailRequired"
	case *tg.AccountEmailVerifiedLogin:
		return "EmailVerifiedLogin"
	case *tg.AuthSentCodeSuccess:
		return "Success"
	default:
		if sentCodeType != nil {
			return sentCodeType.TypeName()
		}
		return "unknown"
	}
}

// sentCodeEmailPattern 取「验证码发到哪个邮箱」的掩码（如 d***@gmail.com）。
// 只有 auth.sentCodeTypeEmailCode 带这个字段，其它类型返回空串。
func sentCodeEmailPattern(t tg.AuthSentCodeTypeClass) string {
	if t == nil {
		return ""
	}
	if v, ok := t.(*tg.AuthSentCodeTypeEmailCode); ok {
		return v.EmailPattern
	}
	return ""
}

func parseRecaptchaCheckError(err error) (action, keyID string, ok bool) {
	if err == nil {
		return "", "", false
	}

	message := err.Error()
	start := strings.Index(message, recaptchaCheckPrefix)
	if start < 0 {
		return "", "", false
	}
	value := message[start:]
	separator := strings.Index(value, "__")
	if separator <= len(recaptchaCheckPrefix) || separator+2 >= len(value) {
		return "", "", false
	}

	return value[len(recaptchaCheckPrefix):separator], value[separator+2:], true
}

// authSentCodePaymentRequiredID 是 auth.sentCodePaymentRequired#d7cef980 的构造器 ID，
// 也就是 Telegram 的「SMS Fee」：该号码/运营商短信成本高，必须先买 Premium 才发码。
// 当前 TL 表没有这个构造器，解码层只会报 unexpected id，所以按 ID 文本识别。
const authSentCodePaymentRequiredID = "0xd7cef980"

func isSentCodePaymentRequired(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, authSentCodePaymentRequiredID) ||
		strings.Contains(message, "sentCodePaymentRequired")
}

func writeSentCodePaymentRequired(c *gin.Context, sessionID string) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "error",
		"code":    http.StatusPaymentRequired,
		"type":    "payment_required",
		"session": sessionID,
		"message": "telegram requires Telegram Premium for this number before sending the login code (SMS fee)",
	})
}

// applySentCodePayment 处理 auth.sentCodePaymentRequired：把 hash 与 store_product 写进响应，
// 并把 status/code 改成 402（Telegram 的 SMS fee，需先买 Premium）。
// 返回 true 表示已写出响应，调用方应直接 return。
// sentCodePaymentInfo 从两种布局里取出付费信息。
//
// 服务端在不同方法上返回的布局不一致：auth.sendCode 是 #d7cef980（store_product +
// phone_code_hash），auth.resendCode 仍是 #f8827ebf（多出 premium_days/currency/amount
// 等字段，schema 中以 ...Legacy 别名承载）。两套都要认。
func sentCodePaymentInfo(sentCode tg.AuthSentCodeClass) (hash, storeProduct string, extras gin.H, ok bool) {
	switch p := sentCode.(type) {
	case *tg.AuthSentCodePaymentRequired:
		return p.PhoneCodeHash, p.StoreProduct, nil, true
	case *tg.AuthSentCodePaymentRequiredLegacy:
		extras = gin.H{
			"premium_days": p.PremiumDays,
			"currency":     p.Currency,
			"amount":       p.Amount,
		}
		if p.SupportEmailAddress != "" {
			extras["support_email_address"] = p.SupportEmailAddress
		}
		if p.SupportEmailSubject != "" {
			extras["support_email_subject"] = p.SupportEmailSubject
		}
		return p.PhoneCodeHash, p.StoreProduct, extras, true
	}
	return "", "", nil, false
}

func applySentCodePayment(c *gin.Context, sessionID string, sentCode tg.AuthSentCodeClass, session *telegramClientSession, response gin.H) bool {
	hash, storeProduct, extras, ok := sentCodePaymentInfo(sentCode)
	if !ok {
		return false
	}
	if hash != "" {
		session.setPhoneCodeHash(hash)
		response["phone_code_hash"] = hash
	}
	response["status"] = "error"
	response["code"] = http.StatusPaymentRequired
	response["type"] = "payment_required"
	response["payment_required"] = true
	response["store_product"] = storeProduct
	for k, v := range extras {
		response[k] = v
	}
	// 记录到会话：列表页/「继续注册」要能还原到付费这一步
	payment := map[string]interface{}{"store_product": storeProduct}
	for k, v := range extras {
		payment[k] = v
	}
	session.setPayment(payment)
	session.setStep("payment_required", "", "")
	response["message"] = "telegram requires Telegram Premium for this number before sending the login code (SMS fee)"
	c.JSON(http.StatusOK, response)
	return true
}

// 下列错误响应辅助函数与 help_tool 共用实现（internal/tgcommon/httpresp.go），
// 保留原函数名以免调用点变化。

func writeRetryLimitError(c *gin.Context, err error) bool {
	return tgcommon.WriteRetryLimitError(c, err)
}

func writeTelegramRPCError(c *gin.Context, err error) bool {
	return tgcommon.WriteTelegramRPCError(c, err, "")
}

func writeFloodWaitError(c *gin.Context, err error, sessionID string) bool {
	if _, ok := tgerr.AsFloodWait(err); !ok {
		return false
	}
	return tgcommon.WriteTelegramRPCError(c, err, sessionID)
}

// writeContextError 把 context 超时/取消转成稳定响应（实现见 tgcommon）。
func writeContextError(c *gin.Context, err error, sessionID string) bool {
	return tgcommon.WriteContextError(c, err, sessionID)
}

func writeTelegramRPCErrorForSession(c *gin.Context, err error, sessionID string) bool {
	return tgcommon.WriteTelegramRPCError(c, err, sessionID)
}

// 网络出口与连接状态机的实现由两个服务共用，放在 internal/tgcommon。
// 这里保留原有函数名，服务代码与测试无需改变调用方式。

type registerNetwork = tgcommon.Network

// registerNetworks 保存 session -> 网络对象，供切换出口时查找。
var registerNetworks tgcommon.NetworkRegistry

func registerBuildNetwork(proxyURL string) (*registerNetwork, error) {
	return tgcommon.BuildNetwork(proxyURL)
}

func registerNetworkProxy(sessionID string) string {
	return registerNetworks.Proxy(sessionID)
}

type registerConnState = tgcommon.ConnState

var registerConnStates tgcommon.ConnRegistry

func registerReconnectionBackoff() backoff.BackOff {
	return tgcommon.ReconnectionBackoff()
}

func registerRegisterConnState(sessionID string) *registerConnState {
	return registerConnStates.Register(sessionID)
}

func registerConnStatus(sessionID string) (string, bool) {
	return registerConnStates.Status(sessionID)
}

func registerResetConnState(sessionID string) {
	registerConnStates.Reset(sessionID)
}

// generateSessionID 生成带平台前缀的 session 标识，例如 ios-a1b2... / android-c3d4...。
// 前缀便于在多平台混合的客户端列表里直接区分来源。
func generateSessionID(platform string) (string, error) {
	randomBytes := make([]byte, 12)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("generate session: %w", err)
	}
	prefix := strings.ToLower(strings.TrimSpace(platform))
	if prefix == "" {
		prefix = "ios"
	}
	return prefix + "-" + hex.EncodeToString(randomBytes), nil
}

func storeApnsSession(session string, client *apns.ApnsClient, jsonData []byte) {
	apnsSessions.Lock()
	defer apnsSessions.Unlock()

	if old := apnsSessions.items[session]; old != nil && old.client != nil && old.client != client {
		old.client.Close()
	}
	apnsSessions.items[session] = &apnsSession{
		client:   client,
		jsonData: append([]byte(nil), jsonData...),
	}
}

func getApnsSession(session string) (*apnsSession, bool) {
	apnsSessions.RLock()
	defer apnsSessions.RUnlock()
	item, ok := apnsSessions.items[session]
	return item, ok
}

func deleteApnsSession(session string) (*apnsSession, bool) {
	apnsSessions.Lock()
	defer apnsSessions.Unlock()
	item, ok := apnsSessions.items[session]
	if !ok {
		return nil, false
	}
	delete(apnsSessions.items, session)
	return item, true
}

func normalizeApnsJSON(data json.RawMessage) ([]byte, error) {
	data = json.RawMessage((string(data)))
	if len(data) == 0 || string(data) == "null" {
		return nil, fmt.Errorf("json certificate data is required")
	}
	if data[0] == '"' {
		var jsonString string
		if err := json.Unmarshal(data, &jsonString); err != nil {
			return nil, fmt.Errorf("invalid json certificate string: %w", err)
		}
		data = json.RawMessage(jsonString)
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid json certificate data")
	}
	return append([]byte(nil), data...), nil
}

// GetDCByPhone 根据电话号码获取分配的 Telegram 数据中心（映射表由两个服务共用）。
func GetDCByPhone(phone string) int {
	return tgcommon.GetDCByPhone(phone)
}

func buildAndroidDeviceParams(deviceToken string, tzOffset int, packageID string) tg.JSONObject {
	if packageID == "" {
		packageID = "org.telegram.messenger"
	}
	return tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "tz_offset", Value: &tg.JSONNumber{Value: float64(tzOffset)}},
		{Key: "device_token", Value: &tg.JSONString{Value: deviceToken}},
		{Key: "data", Value: &tg.JSONString{Value: androidCertificateFingerprint}},
		{Key: "perf_cat", Value: &tg.JSONNumber{Value: 2}},
		{Key: "installer", Value: &tg.JSONString{Value: "com.android.vending"}},
		{Key: "package_id", Value: &tg.JSONString{Value: packageID}},
	}}
}
func buildIOSDeviceParams(deviceToken string, tzOffset int) tg.JSONObject {
	return tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "tz_offset", Value: &tg.JSONNumber{Value: float64(tzOffset)}},
		{Key: "device_token", Value: &tg.JSONString{Value: deviceToken}},
		{Key: "device_token_environment", Value: &tg.JSONString{Value: "production"}},
		{Key: "device_token_type", Value: &tg.JSONString{Value: "apns"}},
		{Key: "bundleId", Value: &tg.JSONString{Value: "ph.telegra.Telegraph"}},
	}}
}

// defaultTzOffset is used when the request does not specify tz_offset.
const defaultTzOffset = 28800

// registerTzOffset returns the request tz_offset or the default.
func registerTzOffset(value *int) int {
	if value != nil {
		return *value
	}
	return defaultTzOffset
}

func normalizeAndroidDeviceToken() string {
	return fmt.Sprintf("__FIREBASE_GENERATING_SINCE_%d__", time.Now().Unix())
}
func normalizeDeviceToken(value string) (hexToken string, base64Token string, err error) {
	value = (value)
	if value == "" {
		return "", "", nil
	}

	var raw []byte
	if len(value) == 64 {
		raw, err = hex.DecodeString(value)
	}
	if err == nil && len(raw) == 32 {
		return strings.ToLower(hex.EncodeToString(raw)), base64.StdEncoding.EncodeToString(raw), nil
	}

	raw, err = base64.StdEncoding.DecodeString(value)
	if err == nil && len(raw) == 32 {
		return strings.ToLower(hex.EncodeToString(raw)), base64.StdEncoding.EncodeToString(raw), nil
	}

	return "", "", fmt.Errorf("device token must be a 32-byte APNS token in hex or Base64")
}

// decodeLogoutTokens parses auth.sendCode code_settings.logout_tokens values.
//
// 每个元素是 auth.logOut 返回的 future_auth_token，用于让同一设备重新登录时跳过验证码。
// 默认按 Base64 解析（与接口返回的 futureAuthToken 一致）；加 0x 前缀则按十六进制解析。
func decodeLogoutTokens(values []string) ([][]byte, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) > 8 {
		return nil, fmt.Errorf("logoutTokens allows at most 8 entries")
	}
	tokens := make([][]byte, 0, len(values))
	for index, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			return nil, fmt.Errorf("logoutTokens[%d] is empty", index)
		}
		var raw []byte
		var err error
		if strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0X") {
			raw, err = hex.DecodeString(trimmed[2:])
		} else {
			raw, err = base64.StdEncoding.DecodeString(trimmed)
		}
		if err != nil || len(raw) == 0 {
			return nil, fmt.Errorf("logoutTokens[%d] must be Base64, or hex with 0x prefix", index)
		}
		if len(raw) > 128 {
			return nil, fmt.Errorf("logoutTokens[%d] is too long", index)
		}
		tokens = append(tokens, raw)
	}
	return tokens, nil
}

func buildIOSCodeSettings(deviceToken string, logoutTokens [][]byte) tg.CodeSettings {
	settings := tg.CodeSettings{}
	if len(logoutTokens) > 0 {
		settings.SetLogoutTokens(logoutTokens)
	}
	settings.SetAllowMissedCall(true)
	settings.SetAllowFirebase(true)
	settings.SetToken(deviceToken)
	settings.SetAppSandbox(false)
	settings.SetCurrentNumber(false)
	settings.SetAllowAppHash(false)
	settings.SetUnknownNumber(false)

	return settings
}

// buildAndroidCodeSettings 构造 Android 端的 code_settings，与 iOS 的差异是不带 APNS
// token / allow_missed_call / allow_app_hash，只保留 Firebase 与 logout_tokens。
// buildWebCodeSettings web 端不声明 firebase/missed_call，只带 logout_tokens。
func buildWebCodeSettings(logoutTokens [][]byte) tg.CodeSettings {
	settings := tg.CodeSettings{}
	if len(logoutTokens) > 0 {
		settings.SetLogoutTokens(logoutTokens)
	}
	return settings
}

func buildAndroidCodeSettings(logoutTokens [][]byte) tg.CodeSettings {
	settings := tg.CodeSettings{}
	if len(logoutTokens) > 0 {
		settings.SetLogoutTokens(logoutTokens)
	}
	settings.SetAllowFirebase(true)
	settings.SetAppSandbox(false)
	settings.SetCurrentNumber(false)
	settings.SetUnknownNumber(false)

	return settings
}

func buildIOSInitConnection(session *telegramClientSession, query *tg.AuthSendCodeRequest) *tg.InitConnectionRequest {
	request := &tg.InitConnectionRequest{
		APIID:          query.APIID,
		DeviceModel:    session.device_model,
		SystemVersion:  session.system_version,
		AppVersion:     session.app_version,
		SystemLangCode: session.system_lang_code,
		LangPack:       "ios",
		LangCode:       session.lang_code,
		Query:          query,
	}
	request.SetParams(&session.device_params)
	return request
}

func appCredentialsForPlatform(platform string) (int, string, error) {
	switch platform {
	case "ios":
		return IOSAppId, IOSAppHash, nil
	case "android":
		return AndroidAppId, AndroidAppHash, nil
	case "web":
		return WebAppId, WebAppHash, nil
	default:
		return 0, "", fmt.Errorf("unsupported telegram session platform: %q", platform)
	}
}

// moduleInfoFromSession builds the module JSON descriptor from the client data.
func moduleInfoFromSession(session *telegramClientSession, user *tg.User, now int64) telethonsession.ModuleInfo {
	appID, appHash, _ := appCredentialsForPlatform(session.platform)
	deviceModel := session.device_model
	if deviceModel == "" {
		deviceModel = "Desktop"
	}
	langCode := session.lang_code
	if langCode == "" {
		langCode = "en"
	}
	systemLangCode := session.system_lang_code
	if systemLangCode == "" {
		systemLangCode = "en-US"
	}
	langPack := ""
	switch session.platform {
	case "ios":
		langPack = "ios"
	case "android":
		langPack = "android"
	case "web":
		langPack = "webk"
	}
	tzOffset := 28800
	if value, ok := deviceParam(session.device_params, "tz_offset"); ok {
		if parsed, err := strconv.Atoi(value); err == nil {
			tzOffset = parsed
		}
	}
	perfCat := 0
	if value, ok := deviceParam(session.device_params, "perf_cat"); ok {
		if parsed, err := strconv.Atoi(value); err == nil {
			perfCat = parsed
		}
	}
	packageID, _ := deviceParam(session.device_params, "package_id")
	if packageID == "" {
		packageID, _ = deviceParam(session.device_params, "bundleId")
	}
	installer, _ := deviceParam(session.device_params, "installer")

	phone := session.getPhone()
	info := telethonsession.ModuleInfo{
		SessionFile:    phone,
		Phone:          phone,
		AppID:          appID,
		AppHash:        appHash,
		SDK:            session.system_version,
		AppVersion:     session.app_version,
		Device:         deviceModel,
		DeviceModel:    deviceModel,
		LangPack:       langPack,
		SystemLangPack: langPack,
		SystemLangCode: systemLangCode,
		LangCode:       langCode,
		DeviceToken:    session.device_token,
		TzOffset:       tzOffset,
		PerfCat:        perfCat,
		Avatar:         "img/default.png",
		PackageID:      packageID,
		Installer:      installer,
		RegisterTime:   now,
		LastCheckTime:  now,
	}
	if info.PackageID == "" {
		switch session.platform {
		case "ios":
			info.PackageID = "ph.telegra.Telegraph"
		case "android":
			info.PackageID = "org.telegram.messenger"
		}
	}
	if info.Installer == "" {
		switch session.platform {
		case "ios":
			info.Installer = "unknown"
		case "android":
			info.Installer = "com.android.vending"
		}
	}
	if user != nil {
		info.FirstName = user.FirstName
		info.LastName = user.LastName
		if info.Phone == "" {
			info.Phone = user.Phone
			info.SessionFile = user.Phone
		}
	}
	return info
}

func deviceParam(obj tg.JSONObject, key string) (string, bool) {
	for _, item := range obj.Value {
		if item.Key != key {
			continue
		}
		switch value := item.Value.(type) {
		case *tg.JSONString:
			return value.Value, true
		case *tg.JSONNumber:
			return strconv.FormatInt(int64(value.Value), 10), true
		case *tg.JSONBool:
			return strconv.FormatBool(value.Value), true
		}
	}
	return "", false
}

func buildAuthSendCodeRequest(session *telegramClientSession, phone string) (*tg.AuthSendCodeRequest, error) {
	apiID, apiHash, err := appCredentialsForPlatform(session.platform)
	if err != nil {
		return nil, err
	}
	settings := buildIOSCodeSettings(session.device_token, session.logout_tokens)
	switch session.platform {
	case "android":
		settings = buildAndroidCodeSettings(session.logout_tokens)
	case "web":
		settings = buildWebCodeSettings(session.logout_tokens)
	}
	return &tg.AuthSendCodeRequest{
		PhoneNumber: phone,
		APIID:       apiID,
		APIHash:     apiHash,
		Settings:    settings,
	}, nil
}

func createAndroidDeviceConfig(params *tg.JSONObject, appVersion string, deviceModel string, systemLangCode string, systemVersion string, langCode string) telegram.DeviceConfig {
	return telegram.DeviceConfig{
		DeviceModel:    deviceModel,
		SystemVersion:  systemVersion,
		AppVersion:     appVersion,
		SystemLangCode: systemLangCode,
		LangPack:       "android",
		LangCode:       langCode,
		Params:         params,
	}
}
func createIOSDeviceConfig(params *tg.JSONObject, appVersion string, deviceModel string, systemLangCode string, systemVersion string, langCode string) telegram.DeviceConfig {
	return telegram.DeviceConfig{
		DeviceModel:    deviceModel,
		SystemVersion:  systemVersion,
		AppVersion:     appVersion,
		SystemLangCode: systemLangCode,
		LangPack:       "ios",
		LangCode:       langCode,
		Params:         params,
	}
}

func tlSendLoggingEnabled() bool {
	for _, name := range []string{"TL_SEND_LOG", "TL_LOG_SEND"} {
		value := strings.ToLower((os.Getenv(name)))
		if value == "1" || value == "true" || value == "yes" {
			return true
		}
	}
	return true
	//return false
}

func tlStructureSummary(input bin.Encoder) string {
	switch value := input.(type) {
	case *tg.InvokeWithReCaptchaRequest:
		return fmt.Sprintf("invokeWithReCaptcha(token_len=%d query=%s)",
			len(value.Token), tlNestedStructureSummary(value.Query))
	case *tg.InvokeWithLayerRequest:
		return fmt.Sprintf("invokeWithLayer(layer=%d query=%s)",
			value.Layer, tlNestedStructureSummary(value.Query))
	case *tg.InitConnectionRequest:
		return fmt.Sprintf("initConnection(api_id=%d query=%s)",
			value.APIID, tlNestedStructureSummary(value.Query))
	default:
		return fmt.Sprintf("%T", input)
	}
}

func tlNestedStructureSummary(input bin.Object) string {
	if input == nil {
		return "<nil>"
	}
	if value, ok := input.(interface {
		TypeName() string
	}); ok {
		return value.TypeName()
	}
	return fmt.Sprintf("%T", input)
}

func tlSendLoggingMiddleware(next tg.Invoker) telegram.InvokeFunc {
	return func(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
		summary := tlStructureSummary(input)
		constructor := uint32(0)
		buf := &bin.Buffer{}
		if err := input.Encode(buf); err == nil && len(buf.Buf) >= 4 {
			constructor = binary.LittleEndian.Uint32(buf.Buf[:4])
		}

		log.Printf("TL send type=%s constructor=0x%08x result_type=%T",
			summary, constructor, output)
		err := next.Invoke(ctx, input, output)
		if err != nil {
			log.Printf("TL send result type=%s constructor=0x%08x error=%v",
				summary, constructor, err)
		} else {
			log.Printf("TL send result type=%s constructor=0x%08x ok result_type=%T",
				summary, constructor, output)
		}
		return err
	}
}

type tlWireLoggingTracer struct{}

func (tlWireLoggingTracer) OnMessage(message mtproto.WireMessage, body []byte) {
	typeIDs, names := tlWireBodySummary(body)
	log.Printf("TL wire send direction=%s conn=%d dc=%d types=%s constructors=%s msg_id=%d seq=%d length=%d",
		message.Direction,
		message.Conn.ID,
		message.Conn.DC,
		names,
		typeIDs,
		message.MessageID,
		message.SeqNo,
		len(body),
	)
}

func (tlWireLoggingTracer) OnEvent(event mtproto.WireEvent) {
	if event.Type != mtproto.WireRequest && event.Type != mtproto.WireRequestResend {
		return
	}
	log.Printf("TL wire event=%s conn=%d dc=%d type=%s constructor=0x%08x msg_id=%d seq=%d",
		event.Type,
		event.Conn.ID,
		event.Conn.DC,
		tlWireTypeName(event.TypeID),
		event.TypeID,
		event.MessageID,
		event.SeqNo,
	)
}

func tlWireBodySummary(body []byte) (constructors string, names string) {
	type wireType struct {
		id   uint32
		name string
	}
	seen := make(map[uint32]bool)
	var types []wireType

	var walk func([]byte)
	walk = func(payload []byte) {
		if len(payload) < 4 {
			return
		}
		id := binary.LittleEndian.Uint32(payload[:4])
		if !seen[id] {
			seen[id] = true
			types = append(types, wireType{id: id, name: tlWireTypeName(id)})
		}

		if id == proto.GZIPTypeID {
			gzip := proto.GZIP{}
			if err := gzip.Decode(&bin.Buffer{Buf: append([]byte(nil), payload...)}); err == nil {
				walk(gzip.Data)
			}
			return
		}
		if id == proto.MessageContainerTypeID {
			container := proto.MessageContainer{}
			if err := container.Decode(&bin.Buffer{Buf: append([]byte(nil), payload...)}); err == nil {
				for _, message := range container.Messages {
					walk(message.Body)
				}
			}
			return
		}

		switch id {
		case tg.InvokeWithoutUpdatesRequestTypeID:
			walk(payload[4:])
		case tg.InvokeWithLayerRequestTypeID:
			if len(payload) >= 8 {
				walk(payload[8:])
			}
		case tg.InvokeWithReCaptchaRequestTypeID:
			if offset, ok := tlWireStringOffset(payload, 4); ok {
				walk(payload[offset:])
			}
		}
	}

	walk(body)
	if len(types) == 0 {
		return "<truncated>", "<truncated>"
	}

	constructorParts := make([]string, 0, len(types))
	nameParts := make([]string, 0, len(types))
	for _, typ := range types {
		constructorParts = append(constructorParts, fmt.Sprintf("0x%08x", typ.id))
		nameParts = append(nameParts, typ.name)
	}
	return strings.Join(constructorParts, ","), strings.Join(nameParts, ",")
}

func tlWireStringOffset(payload []byte, offset int) (int, bool) {
	if offset >= len(payload) {
		return 0, false
	}
	lengthMarker := payload[offset]
	offset++
	var length int
	switch {
	case lengthMarker < 254:
		length = int(lengthMarker)
	case offset+3 <= len(payload):
		length = int(payload[offset]) |
			int(payload[offset+1])<<8 |
			int(payload[offset+2])<<16
		offset += 3
	default:
		return 0, false
	}
	offset += length
	if offset >= len(payload) {
		return 0, false
	}
	padding := (-(length + 1)) & 3
	if lengthMarker >= 254 {
		padding = (-length) & 3
	}
	offset += padding
	if offset > len(payload) {
		return 0, false
	}
	return offset, true
}

func tlWireTypeName(typeID uint32) string {
	if name := tg.TypesMap()[typeID]; name != "" {
		return name
	}
	if name := mt.TypesMap()[typeID]; name != "" {
		return name
	}
	return "<unknown>"
}

func newTelegramOptions(
	dc int,
	sessionPath string,
	params *tg.JSONObject,
	dialer func(context.Context, string, string) (net.Conn, error),
) telegram.Options {
	fileStorage := session.FileStorage{Path: sessionPath}
	device := createIOSDeviceConfig(params, "13.2 (36535)", "iPhone XR", "en-US", "15.3.1", "en")
	options := telegram.Options{
		SessionStorage:    &fileStorage,
		DC:                dc,
		CompressThreshold: 1000,
		DialTimeout:       30 * time.Second,
		Device:            device,
		Resolver:          dcs.Plain(dcs.PlainOptions{Dial: dialer}),
		ReconnectionBackoff: func() backoff.BackOff {
			return backoff.WithMaxRetries(backoff.NewConstantBackOff(time.Nanosecond), 100)
		},
	}
	if tlSendLoggingEnabled() {
		options.Middlewares = []telegram.Middleware{
			telegram.MiddlewareFunc(tlSendLoggingMiddleware),
		}
		options.WireTracer = tlWireLoggingTracer{}
		log.Printf("TL send logging enabled")
	}
	return options
}

func registerRoutes(server *gin.Engine) {
	api := server.Group("/api")

	server.GET("/ping", apiPing)

	api.POST("/session/telethon/export", apiExportTelethonSession)
	api.POST("/session/export", apiExportSession)
	api.POST("/session/export/min", apiExportSessionMin)
	api.POST("/client/export/min", apiExportSessionMin)
	api.POST("/client/proxy", apiSwitchClientProxy)
	api.GET("/client/close", apiCloseClient)
	api.GET("/client/closeAll", apiCloseAllClients)
	api.POST("/security/2fa/set", apiSetTwoFactorAuthPost)
	api.POST("/security/2fa/check", apiCheckTwoFactorAuthPost)
	api.POST("/security/2fa/recovery/confirm", apiConfirmPasswordEmail)
	api.GET("/auth/code", apiSubmitAuthCode)
	api.GET("/auth/email/code", apiSubmitEmailCode)
	api.GET("/auth/email/send", apiSendEmailCode)
	api.GET("/user/self", apiGetCurrentUser)
	api.POST("/auth/recaptcha", apiAuthWithRecaptcha)
	api.GET("/auth/code/resend", apiResendAuthCode)
	api.GET("/auth/code/send", apiSendAuthCode)
	api.POST("/auth/signup", apiAuthSignUp)
	api.GET("/clients/online", apiListOnlineClients)
	api.GET("/phone/dc", apiGetPhoneDC)
	api.POST("/client/ios/create", apiCreateIOSClient)
	api.POST("/client/android/create", apiCreateAndroidClient)
	api.POST("/client/web/create", apiCreateWebClient)
	api.POST("/apns/client/json", apiCreateApnsWithJSON)
	api.POST("/apns/client", apiCreateApnsNormal)

	api.GET("/apns/push-token", apiApnsGetPushToken)
	api.GET("/apns/json-cache", apiApnsGetJSONCache)
	api.GET("/apns/push", apiApnsGetPush)
	api.GET("/apns/close", apiApnsCloseClient)

}

func apiPing(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
	})
}

type exportedSessionBundle struct {
	DC      int
	UserID  int64
	Phone   string
	AuthKey []byte
	Session []byte
	JSON    []byte
}

// exportSessionBundle loads and validates the persisted session, then builds
// the Telethon SQLite session and module JSON for it.
func exportSessionBundle(c *gin.Context, sessionID string, clientSession *telegramClientSession) (*exportedSessionBundle, bool) {
	if clientSession.storage == nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "session has no storage"})
		return nil, false
	}

	loader := session.Loader{Storage: clientSession.storage}
	before, err := loader.Load(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "failed to load persisted session"})
		return nil, false
	}
	user, err := clientSession.client.Self(c.Request.Context())
	if err != nil {
		if writeTelegramRPCError(c, err) {
			return nil, false
		}
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "failed to verify session authorization"})
		return nil, false
	}
	data, err := loader.Load(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "failed to reload persisted session"})
		return nil, false
	}
	value, present := telegramSessions.Load(sessionID)
	if !present || value != clientSession || user == nil || data.DC != before.DC ||
		!bytes.Equal(data.AuthKey, before.AuthKey) || (data.UserID != 0 && data.UserID != user.ID) {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusConflict, "message": "session changed during export"})
		return nil, false
	}
	if len(data.AuthKey) != len(crypto.Key{}) || len(data.AuthKeyID) != 8 {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "persisted session has an invalid authorization key"})
		return nil, false
	}
	var key crypto.Key
	copy(key[:], data.AuthKey)
	keyID := key.ID()
	if !bytes.Equal(keyID[:], data.AuthKeyID) || key == (crypto.Key{}) {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "persisted session has an invalid authorization key"})
		return nil, false
	}
	host, port, err := telethonsession.Address(data)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": err.Error()})
		return nil, false
	}
	sessionBytes, err := telethonsession.Export(c.Request.Context(), data.DC, host, port, data.AuthKey)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusInternalServerError, "message": err.Error()})
		return nil, false
	}
	info := moduleInfoFromSession(clientSession, user, time.Now().Unix())
	jsonBytes, err := telethonsession.BuildModuleJSON(info, data.AuthKey)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusInternalServerError, "message": err.Error()})
		return nil, false
	}
	return &exportedSessionBundle{
		DC:      data.DC,
		UserID:  user.ID,
		Phone:   user.Phone,
		AuthKey: append([]byte(nil), data.AuthKey...),
		Session: sessionBytes,
		JSON:    jsonBytes,
	}, true
}

func apiExportTelethonSession(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	var request exportTelethonRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "invalid JSON request"})
		return
	}
	clientSession, ok := lookupTelegramSession(c, request.Session)
	if !ok {
		return
	}
	bundle, ok := exportSessionBundle(c, request.Session, clientSession)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"code":          http.StatusOK,
		"sessionBase64": base64.StdEncoding.EncodeToString(bundle.Session),
		"jsonBase64":    base64.StdEncoding.EncodeToString(bundle.JSON),
	})
}

// closeTelegramClientSession stops a telegram client regardless of whether it
// is driven by Run or Start.
func closeTelegramClientSession(session *telegramClientSession) error {
	if session.cancel != nil {
		session.cancel()
	}
	if session.drivenByRun {
		// Run-driven clients cannot be stopped with Close; cancelling the Run
		// context above stops them, so wait briefly for Run to finish.
		select {
		case <-session.client.Done():
		case <-time.After(5 * time.Second):
		}
		return nil
	}
	return session.client.Close()
}

// registerFutureAuthTokenBase64 encodes auth.authorization / auth.loggedOut
// future_auth_token (bytes) for JSON transport. Returns "" when absent.
func registerFutureAuthTokenBase64(token []byte) string {
	if len(token) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(token)
}

// apiSwitchClientProxy 中途切换某个会话的网络出口（代理 <-> 直连）。
//
// 代理/网络中断时客户端会持续重连，重连时读取这里更新后的出口，
// 因此切换不需要重建会话，auth key 与授权状态都不受影响。
func apiSwitchClientProxy(c *gin.Context) {
	var request switchClientProxyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "invalid JSON request"})
		return
	}
	clientSession, ok := lookupTelegramSession(c, request.Session)
	if !ok {
		return
	}

	current, present := registerNetworks.Load(request.Session)
	if !present {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusConflict,
			"session": request.Session,
			"message": "session has no switchable network; recreate the session",
		})
		return
	}

	next, err := registerBuildNetwork(request.Proxy)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": err.Error()})
		return
	}

	previous := current.Proxy()
	// 原地更新：建客户端时的 Dial 闭包捕获的是同一个对象。
	current.ApplyFrom(next)
	// 换出口等于给一次新的重连窗口
	registerResetConnState(request.Session)

	state, available := registerConnStatus(request.Session)
	response := gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"session":   request.Session,
		"previous":  previous,
		"proxy":     current.Proxy(),
		"applied":   true,
		"state":     state,
		"available": available,
	}
	// 探测新出口；失败不代表切换失败，客户端会后台重连。
	pingCtx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	if pingErr := clientSession.client.Ping(pingCtx); pingErr != nil {
		response["pingOk"] = false
		response["pingError"] = pingErr.Error()
	} else {
		response["pingOk"] = true
	}
	c.JSON(http.StatusOK, response)
}

func apiCloseClient(c *gin.Context) {
	sessionKey := (c.Query("session"))
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}

	registerNetworks.Delete(sessionKey)
	registerConnStates.Delete(sessionKey)
	value, ok := telegramSessions.LoadAndDelete(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}

	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}

	if err := closeTelegramClientSession(session); err != nil {
		if writeFloodWaitError(c, err, "") || writeRetryLimitError(c, err) || writeContextError(c, err, "") {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionKey,
		"phone":   session.getPhone(),
		"message": "telegram client closed",
	})
}

func apiCloseAllClients(c *gin.Context) {
	type closedClient struct {
		Session string `json:"session"`
		Phone   string `json:"phone,omitempty"`
		Error   string `json:"error,omitempty"`
	}
	clients := make([]closedClient, 0)
	closed := 0
	telegramSessions.Range(func(key, value interface{}) bool {
		sessionKey, _ := key.(string)
		session, ok := value.(*telegramClientSession)
		if !ok || session == nil || session.client == nil {
			telegramSessions.Delete(sessionKey)
			clients = append(clients, closedClient{Session: sessionKey, Error: "invalid telegram session"})
			return true
		}
		result := closedClient{Session: sessionKey, Phone: session.getPhone()}
		if err := closeTelegramClientSession(session); err != nil {
			result.Error = err.Error()
		} else {
			telegramSessions.CompareAndDelete(sessionKey, session)
			closed++
		}
		clients = append(clients, result)
		return true
	})

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"count":   len(clients),
		"closed":  closed,
		"clients": clients,
		"message": "all telegram clients closed",
	})
}

func lookupTelegramSession(c *gin.Context, sessionKey string) (*telegramClientSession, bool) {
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "session is required"})
		return nil, false
	}
	value, ok := telegramSessions.Load(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusNotFound, "message": "telegram session not found"})
		return nil, false
	}
	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusInternalServerError, "message": "invalid telegram session"})
		return nil, false
	}
	return session, true
}

func writeTwoFactorError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrPasswordNotProvided):
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "oldPassword is required"})
	case errors.Is(err, auth.ErrPasswordInvalid):
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusUnauthorized, "message": "invalid password"})
	case writeTelegramRPCError(c, err):
		return
	default:
		log.Print("2FA operation failed")
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "telegram 2FA request failed"})
	}
}

func apiSetTwoFactorAuthPost(c *gin.Context) {
	var request setTwoFactorRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "invalid JSON request"})
		return
	}
	session, ok := lookupTelegramSession(c, request.Session)
	if !ok {
		return
	}
	if request.NewPassword == "" {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "newPassword is required"})
		return
	}
	options := auth.UpdatePasswordOptions{Hint: request.Hint, Email: request.Email}
	if request.OldPassword != "" {
		options.Password = func(context.Context) (string, error) {
			return request.OldPassword, nil
		}
	}
	session.setLastAction("set_2fa")
	session.setAuthorized(false)
	if err := session.client.Auth().UpdatePassword(c.Request.Context(), request.NewPassword, options); err != nil {
		writeTwoFactorError(c, err)
		return
	}
	session.setAuthorized(true)
	response := gin.H{
		"status":       "success",
		"code":         http.StatusOK,
		"session":      request.Session,
		"emailApplied": request.Email != nil,
	}
	// 绑了新邮箱时 Telegram 会发验证码，此时邮箱处于待确认状态，
	// 把脱敏地址回给前端，方便提示“验证码已发到 x@y”。
	if request.Email != nil && *request.Email != "" {
		if password, err := session.client.API().AccountGetPassword(c.Request.Context()); err == nil && password != nil {
			if password.EmailUnconfirmedPattern != "" {
				response["emailUnconfirmedPattern"] = password.EmailUnconfirmedPattern
			}
			response["hasRecovery"] = password.HasRecovery
		}
	}
	c.JSON(http.StatusOK, response)
}

// apiConfirmPasswordEmail 确认新绑定的找回邮箱（account.confirmPasswordEmail）。
//
// 设置 2FA 时传了 email，Telegram 会发验证码，但邮箱要验证过才算生效；
// 这里提交验证码完成确认。
func apiConfirmPasswordEmail(c *gin.Context) {
	var request confirmPasswordEmailRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "invalid JSON request"})
		return
	}
	clientSession, ok := lookupTelegramSession(c, request.Session)
	if !ok {
		return
	}
	if request.Code == "" {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "code is required"})
		return
	}
	confirmed, err := clientSession.client.API().AccountConfirmPasswordEmail(c.Request.Context(), request.Code)
	if err != nil {
		if writeTelegramRPCError(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"session":   request.Session,
		"confirmed": confirmed,
	})
}

func apiCheckTwoFactorAuthPost(c *gin.Context) {
	var request checkTwoFactorRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "invalid JSON request"})
		return
	}
	session, ok := lookupTelegramSession(c, request.Session)
	if !ok {
		return
	}
	if request.Password == "" {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "password is required"})
		return
	}
	session.setLastAction("check_2fa")
	session.setAuthorized(false)
	authorization, err := session.client.Auth().Password(c.Request.Context(), request.Password)
	if err != nil {
		writeTwoFactorError(c, err)
		return
	}
	if authorization == nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "telegram returned an empty authorization"})
		return
	}
	session.setAuthorized(true)
	session.setPhoneCodeHash("")
	response := gin.H{
		"status":                "success",
		"code":                  http.StatusOK,
		"session":               request.Session,
		"authorized":            true,
		"type":                  authorization.TypeName(),
		"setupPasswordRequired": authorization.SetupPasswordRequired,
	}
	if token := registerFutureAuthTokenBase64(authorization.FutureAuthToken); token != "" {
		response["futureAuthToken"] = token
	}
	if user, ok := authorization.User.(*tg.User); ok && user != nil {
		response["userId"] = user.ID
		response["phone"] = user.Phone
		response["firstName"] = user.FirstName
		response["lastName"] = user.LastName
		response["username"] = user.Username
		response["user"] = user
	}
	c.JSON(http.StatusOK, response)
}

func apiSubmitAuthCode(c *gin.Context) {
	sessionKey := (c.Query("session"))
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}

	value, ok := telegramSessions.Load(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}

	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}
	phone, ok := setSessionPhoneFromQuery(c, session)
	if !ok {
		return
	}

	request, err := buildAuthSendCodeRequest(session, phone)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": err.Error(),
		})
		return
	}
	session.setLastAction("send_code")
	session.setAuthorized(false)
	sentCode, err := session.client.API().AuthSendCode(
		context.Background(),
		request,
	)
	if err != nil {
		if isSentCodePaymentRequired(err) {
			writeSentCodePaymentRequired(c, sessionKey)
			return
		}
		if writeFloodWaitError(c, err, "") || writeRetryLimitError(c, err) || writeTelegramRPCError(c, err) {
			return
		}
		if action, keyID, ok := parseRecaptchaCheckError(err); ok {
			recaptchaType := recaptchaCheckPrefix + action
			c.JSON(http.StatusOK, gin.H{
				"status":           "error",
				"code":             http.StatusOK,
				"action":           action,
				"key_id":           keyID,
				"type":             recaptchaType,
				"recaptcha_type":   recaptchaType,
				"recaptcha_key_id": keyID,
				"message":          err.Error(),
			})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}

	response := gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionKey,
		"phone":   phone,
		"type":    sentTypeToString(sentCode),
	}
	if sentCodeValue, ok := sentCode.(*tg.AuthSentCode); ok {
		session.setPhoneCodeHash(sentCodeValue.PhoneCodeHash)
		response["phone_code_hash"] = sentCodeValue.PhoneCodeHash
		response["timeout"] = sentCodeValue.Timeout
		rememberSentCode(session, sentCodeValue)
		if sentCodeValue.Type != nil {
			response["sent_type"] = sentTypeToString(sentCodeValue.GetType())
			if p := sentCodeEmailPattern(sentCodeValue.GetType()); p != "" {
				response["email_pattern"] = p
			}
		}
		if sentCodeValue.NextType != nil {
			response["next_type"] = sentTypeToString(sentCodeValue.NextType)
		}
	}
	if applySentCodePayment(c, sessionKey, sentCode, session, response) {
		return
	}
	c.JSON(http.StatusOK, response)
}

func apiSubmitEmailCode(c *gin.Context) {
	code := (c.Query("code"))
	sessionKey := (c.Query("session"))
	if code == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "code is required",
		})
		return
	}
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}

	value, ok := telegramSessions.Load(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}

	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}

	session.setLastAction("verify_email_code")
	result, err := session.client.API().AccountVerifyEmail(
		context.Background(),
		&tg.AccountVerifyEmailRequest{
			Purpose: &tg.EmailVerifyPurposeLoginSetup{
				PhoneNumber:   session.getPhone(),
				PhoneCodeHash: session.getPhoneCodeHash(),
			},
			Verification: &tg.EmailVerificationCode{
				Code: code,
			},
		},
	)

	if err != nil {
		if writeTelegramRPCError(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}

	response := gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionKey,
	}

	if result != nil {
		if verifiedLogin, ok := result.(*tg.AccountEmailVerifiedLogin); ok {
			response["email"] = verifiedLogin.Email
			if verifiedLogin.SentCode != nil {
				sentCode := verifiedLogin.SentCode
				response["type"] = sentTypeToString(sentCode)
				switch sentCodeValue := sentCode.(type) {
				case *tg.AuthSentCodeSuccess:

				case *tg.AuthSentCode:
					session.setPhoneCodeHash(sentCodeValue.PhoneCodeHash)
					response["phone_code_hash"] = sentCodeValue.PhoneCodeHash
					response["timeout"] = sentCodeValue.Timeout
					rememberSentCode(session, sentCodeValue)
					rememberSentCode(session, sentCodeValue)
					if sentCodeValue.Type != nil {
						response["sent_type"] = sentTypeToString(sentCodeValue.Type)
						if p := sentCodeEmailPattern(sentCodeValue.Type); p != "" {
							response["email_pattern"] = p
						}
					}
					if sentCodeValue.NextType != nil {
						response["next_type"] = sentCodeValue.NextType.TypeName()
					}
				case *tg.AuthSentCodePaymentRequired, *tg.AuthSentCodePaymentRequiredLegacy:
					// 邮箱已验证成功，但 Telegram 要求先购买 Premium 才发码。
					hash, storeProduct, extras, _ := sentCodePaymentInfo(sentCode)
					if hash != "" {
						session.setPhoneCodeHash(hash)
						response["phone_code_hash"] = hash
					}
					response["store_product"] = storeProduct
					for k, v := range extras {
						response[k] = v
					}
					response["payment_required"] = true
					response["message"] = "telegram requires Telegram Premium for this number before sending the login code (SMS fee)"
				}
			}
		}
	}
	c.JSON(http.StatusOK, response)
}

func apiSendEmailCode(c *gin.Context) {
	email := (c.Query("email"))
	sessionKey := (c.Query("session"))
	if email == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "email is required",
		})
		return
	}
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}

	value, ok := telegramSessions.Load(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}

	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}

	session.setLastAction("send_email_code")
	result, err := session.client.API().AccountSendVerifyEmailCode(
		context.Background(),
		&tg.AccountSendVerifyEmailCodeRequest{
			Purpose: &tg.EmailVerifyPurposeLoginSetup{
				PhoneNumber:   session.getPhone(),
				PhoneCodeHash: session.getPhoneCodeHash(),
			},
			Email: email,
		},
	)

	if err != nil {
		if writeTelegramRPCError(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"code":          http.StatusOK,
		"session":       sessionKey,
		"email":         email,
		"email_pattern": result.EmailPattern,
		"length":        result.Length,
	})
}

func apiGetCurrentUser(c *gin.Context) {
	sessionKey := c.Query("session")
	session, ok := lookupTelegramSession(c, sessionKey)
	if !ok {
		return
	}

	user, err := session.client.Self(c.Request.Context())
	if err != nil {
		if writeTelegramRPCError(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}
	if user == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": "telegram returned an empty user",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionKey,
		"user":    user,
	})
}

func apiAuthWithRecaptcha(c *gin.Context) {
	var request authWithRecaptchaRequest
	if err := c.ShouldBindJSON(&request); err != nil && err != io.EOF {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}

	sessionKey := (request.Session)
	if sessionKey == "" {
		sessionKey = (c.Query("session"))
	}
	token := (request.Token)
	if token == "" {
		token = (c.Query("token"))
	}
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}
	if token == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "token is required",
		})
		return
	}

	value, ok := telegramSessions.Load(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}

	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}
	phone := session.getPhone()
	if phone == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "phone is missing from telegram session",
		})
		return
	}

	query, err := buildAuthSendCodeRequest(session, phone)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": err.Error(),
		})
		return
	}
	requests := &tg.InvokeWithLayerRequest{
		Layer: session.layer,
		Query: &tg.InvokeWithReCaptchaRequest{
			Token: token,
			Query: query,
		},
	}

	session.setLastAction("recaptcha")
	session.setAuthorized(false)
	result := tg.AuthSentCodeBox{}
	if err := session.client.Invoke(
		context.Background(),
		requests,
		&result,
	); err != nil {
		if isSentCodePaymentRequired(err) {
			writeSentCodePaymentRequired(c, sessionKey)
			return
		}
		// sendCode 返回 SESSION_PASSWORD_NEEDED 说明这个手机号已经注册过、账号带 2FA，
		// 不是网关错误：告诉调用方转去 /security/2fa/check 输密码，别当 502 重试。
		if tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
			session.setLastAction("recaptcha_password_required")
			c.JSON(http.StatusOK, gin.H{
				"status":  "error",
				"code":    http.StatusUnauthorized,
				"type":    "password_required",
				"session": sessionKey,
				"phone":   phone,
				"message": "2FA password is required for this account; POST /api/security/2fa/check",
			})
			return
		}
		if writeFloodWaitError(c, err, "") || writeRetryLimitError(c, err) || writeContextError(c, err, "") {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}
	if result.SentCode == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": "telegram returned an empty sent code",
		})
		return
	}

	response := gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionKey,
		"phone":   phone,
		"type":    result.SentCode.TypeName(),
	}
	if sentCode, ok := result.SentCode.(*tg.AuthSentCode); ok {
		session.setPhoneCodeHash(sentCode.PhoneCodeHash)
		response["phone_code_hash"] = sentCode.PhoneCodeHash
		response["timeout"] = sentCode.Timeout
		rememberSentCode(session, sentCode)
		if sentCode.Type != nil {
			response["sent_type"] = sentTypeToString(sentCode.GetType())
			if p := sentCodeEmailPattern(sentCode.GetType()); p != "" {
				response["email_pattern"] = p
			}
		}
		if sentCode.NextType != nil {
			response["next_type"] = sentTypeToString(sentCode.NextType)
		}
	}
	if applySentCodePayment(c, sessionKey, result.SentCode, session, response) {
		return
	}
	c.JSON(http.StatusOK, response)
}

func apiResendAuthCode(c *gin.Context) {
	sessionKey := (c.Query("session"))
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}

	value, ok := telegramSessions.Load(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}

	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}
	phone := session.getPhone()
	if phone == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "phone is missing from telegram session",
		})
		return
	}
	phoneCodeHash := session.getPhoneCodeHash()
	if phoneCodeHash == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "phone_code_hash is missing from telegram session",
		})
		return
	}

	session.setLastAction("resend_code")
	session.setAuthorized(false)
	sentCode, err := session.client.API().AuthResendCode(
		context.Background(),
		&tg.AuthResendCodeRequest{
			PhoneNumber:   phone,
			PhoneCodeHash: phoneCodeHash,
		},
	)
	if err != nil {
		if isSentCodePaymentRequired(err) {
			writeSentCodePaymentRequired(c, sessionKey)
			return
		}
		if writeTelegramRPCError(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}
	response := gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionKey,
		"phone":   phone,
		"type":    sentTypeToString(sentCode),
	}
	if sentCodeValue, ok := sentCode.(*tg.AuthSentCode); ok {
		session.setPhoneCodeHash(sentCodeValue.PhoneCodeHash)
		response["phone_code_hash"] = sentCodeValue.PhoneCodeHash
		response["timeout"] = sentCodeValue.Timeout
		rememberSentCode(session, sentCodeValue)
		if sentCodeValue.Type != nil {
			response["sent_type"] = sentTypeToString(sentCodeValue.Type)
		}
		if sentCodeValue.NextType != nil {
			response["next_type"] = sentCodeValue.NextType.TypeName()
		}
	}
	if applySentCodePayment(c, sessionKey, sentCode, session, response) {
		return
	}
	c.JSON(http.StatusOK, response)
}

// apiSendAuthCode completes sign-in with a code; its legacy route name is retained.
func apiSendAuthCode(c *gin.Context) {
	sessionKey := c.Query("session")
	if sessionKey == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}
	code := c.Query("code")
	if code == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "code is required",
		})
		return
	}

	value, ok := telegramSessions.Load(sessionKey)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}
	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}

	phone := session.getPhone()
	phoneCodeHash := session.getPhoneCodeHash()
	if err := validateAuthSignInInput(phone, phoneCodeHash); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}
	session.setLastAction("sign_in")
	session.setAuthorized(false)
	authorization, err := session.client.Auth().SignIn(c.Request.Context(), phone, code, phoneCodeHash)
	if err != nil {
		var signupRequired *auth.SignUpRequired
		if errors.As(err, &signupRequired) {
			c.JSON(http.StatusOK, gin.H{
				"status":     "success",
				"code":       http.StatusOK,
				"session":    sessionKey,
				"authorized": true,
				"type":       "signup_required",
				"message":    "phone number is not registered; call /api/auth/signup with firstName/lastName to finish registration",
			})
			return
		}
		if errors.Is(err, auth.ErrPasswordAuthNeeded) {
			c.JSON(http.StatusOK, gin.H{
				"status":     "error",
				"code":       http.StatusUnauthorized,
				"session":    sessionKey,
				"authorized": false,
				"type":       "password_required",
				"message":    err.Error(),
			})
			return
		}
		if writeTelegramRPCError(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}
	if authorization == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": "telegram returned an empty authorization",
		})
		return
	}

	session.setAuthorized(true)
	session.setPhoneCodeHash("")
	response := gin.H{
		"status":                "success",
		"code":                  http.StatusOK,
		"session":               sessionKey,
		"authorized":            true,
		"type":                  authorization.TypeName(),
		"setupPasswordRequired": authorization.SetupPasswordRequired,
	}
	if token := registerFutureAuthTokenBase64(authorization.FutureAuthToken); token != "" {
		response["futureAuthToken"] = token
	}
	if user, ok := authorization.User.(*tg.User); ok && user != nil {
		response["userId"] = user.ID
		response["phone"] = user.Phone
		response["firstName"] = user.FirstName
		response["lastName"] = user.LastName
		response["username"] = user.Username
		response["user"] = user
	}
	c.JSON(http.StatusOK, response)
}

type authSignInAPI interface {
	AuthSignIn(context.Context, *tg.AuthSignInRequest) (tg.AuthAuthorizationClass, error)
}

func signInWithCode(ctx context.Context, api authSignInAPI, phone, phoneCodeHash, code string) (tg.AuthAuthorizationClass, error) {
	return api.AuthSignIn(ctx, &tg.AuthSignInRequest{
		PhoneNumber:   phone,
		PhoneCodeHash: phoneCodeHash,
		PhoneCode:     code,
	})
}

func validateAuthSignInInput(phone, phoneCodeHash string) error {
	switch {
	case phone == "":
		return fmt.Errorf("phone is missing from telegram session")
	case phoneCodeHash == "":
		return fmt.Errorf("phone_code_hash is missing from telegram session")
	default:
		return nil
	}
}

func apiAuthSignUp(c *gin.Context) {
	var request authSignUpRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}
	if request.Session == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}
	if strings.TrimSpace(request.FirstName) == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "firstName is required",
		})
		return
	}

	value, ok := telegramSessions.Load(request.Session)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "telegram session not found",
		})
		return
	}
	session, ok := value.(*telegramClientSession)
	if !ok || session == nil || session.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": "invalid telegram session",
		})
		return
	}
	phone := session.getPhone()
	phoneCodeHash := session.getPhoneCodeHash()
	if err := validateAuthSignInInput(phone, phoneCodeHash); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}

	session.setLastAction("sign_up")
	session.setAuthorized(false)
	authorization, err := session.client.Auth().SignUp(c.Request.Context(), auth.SignUp{
		PhoneNumber:   phone,
		PhoneCodeHash: phoneCodeHash,
		FirstName:     request.FirstName,
		LastName:      request.LastName,
	})
	if err != nil {
		if writeTelegramRPCError(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}
	if authorization == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": "telegram returned an empty authorization",
		})
		return
	}
	session.setAuthorized(true)
	session.setPhoneCodeHash("")
	response := gin.H{
		"status":                "success",
		"code":                  http.StatusOK,
		"session":               request.Session,
		"authorized":            true,
		"type":                  authorization.TypeName(),
		"setupPasswordRequired": authorization.SetupPasswordRequired,
	}
	if token := registerFutureAuthTokenBase64(authorization.FutureAuthToken); token != "" {
		response["futureAuthToken"] = token
	}
	c.JSON(http.StatusOK, response)
}

func apiListOnlineClients(c *gin.Context) {
	clients := make([]gin.H, 0)
	telegramSessions.Range(func(key, value interface{}) bool {
		session, ok := value.(*telegramClientSession)
		if !ok || session == nil || session.client == nil {
			return true
		}
		// storage 类型决定导出后凭证还在不在：file = 落盘可复用，memory = 客户端关了就没
		storageKind := session.storageKind()
		stateName, available := registerConnStatus(key.(string))
		step, sentType, nextType, payment := session.stepSnapshot()
		clients = append(clients, gin.H{
			"session":        key,
			"platform":       session.platform,
			"create":         session.create,
			"phone":          session.getPhone(),
			"last_action":    session.getLastAction(),
			"last_action_at": session.getLastActionAt(),
			"authorized":     session.isAuthorized(),
			// 以下为状态明细，便于前端直接展示，不用再逐项查
			"dc":               session.dc,
			"layer":            session.layer,
			"app_version":      session.app_version,
			"device_model":     session.device_model,
			"system_version":   session.system_version,
			"system_lang_code": session.system_lang_code,
			"lang_code":        session.lang_code,
			// 是否已发码在等验证码（只给布尔，不返回 hash 本身）
			"awaiting_code": session.hasPhoneCodeHash(),
			// 当前停在哪一步 + 验证码通道 + 付费明细，「继续注册」据此还原界面
			"last_step":        step,
			"sent_type":        sentType,
			"next_type":        nextType,
			"payment":          payment,
			"device_token_set": session.device_token != "",
			"logout_tokens":    len(session.logout_tokens),
			"storage":          storageKind,
			"proxy":            registerNetworkProxy(key.(string)),
			"state":            stateName,
			"available":        available,
		})
		return true
	})

	// sync.Map.Range 顺序随机，排序后再返回
	sort.Slice(clients, func(i, j int) bool {
		return lessRegisterClient(clients[i], clients[j])
	})

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"count":   len(clients),
		"clients": clients,
	})
}

// lessRegisterClient 按 手机号 → 平台 → session 排序。
// sync.Map.Range 的遍历顺序是随机的，不排序的话每次请求顺序都不同，前端轮询会看到行跳动。
func lessRegisterClient(a, b gin.H) bool {
	aPhone, _ := a["phone"].(string)
	bPhone, _ := b["phone"].(string)
	if aPhone != bPhone {
		return aPhone < bPhone
	}
	aPlatform, _ := a["platform"].(string)
	bPlatform, _ := b["platform"].(string)
	if aPlatform != bPlatform {
		return aPlatform < bPlatform
	}
	aSession, _ := a["session"].(string)
	bSession, _ := b["session"].(string)
	return aSession < bSession
}

func apiGetPhoneDC(c *gin.Context) {
	phone := (c.Query("phone"))
	if phone == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "phone is required",
		})
		return
	}

	dc := GetDCByPhone(phone)
	if dc == 0 {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"phone":   phone,
			"message": "unable to determine DC for phone",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"code":   http.StatusOK,
		"phone":  phone,
		"dc":     dc,
	})
}

func validateCreateIOSClientRequest(request createIOSClientRequest) error {
	switch {
	case request.DC <= 0:
		return fmt.Errorf("dc is required")
	//case request.DeviceToken == "":
	//	return fmt.Errorf("deviceToken is required")
	case request.Layer <= 0:
		return fmt.Errorf("layer is required")
	case request.AppVersion == "":
		return fmt.Errorf("appVersion is required")
	case request.DeviceModel == "":
		return fmt.Errorf("deviceModel is required")
	case request.SystemLangCode == "":
		return fmt.Errorf("systemLangCode is required")
	case request.SystemVersion == "":
		return fmt.Errorf("systemVersion is required")
	case request.LangCode == "":
		return fmt.Errorf("langCode is required")
	default:
		return nil
	}
}

func authKeyLoginError(c *gin.Context, code int, message string) {
	c.JSON(http.StatusOK, gin.H{"status": "error", "code": code, "message": message})
}

func writeAuthKeyLoginError(c *gin.Context, err error) {
	if writeContextError(c, err, "") {
		return
	}
	switch {
	case auth.IsUnauthorized(err), telegram.IsAuthLost(err):
		authKeyLoginError(c, http.StatusUnauthorized, "authkey is not authorized")
	case writeTelegramRPCError(c, err):
		return
	default:
		authKeyLoginError(c, http.StatusBadGateway, "Telegram authorization failed")
	}
}

func apiCreateIOSClient(c *gin.Context) {
	var request createIOSClientRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}
	if err := validateCreateIOSClientRequest(request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": err.Error()})
		return
	}
	logoutTokens, err := decodeLogoutTokens(request.LogoutTokens)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": err.Error()})
		return
	}

	if request.Session == "" {
		var err error
		request.Session, err = generateSessionID("ios")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"status":  "error",
				"code":    http.StatusInternalServerError,
				"message": err.Error(),
			})
			return
		}
	}

	sessionPath := request.SessionPath

	deviceTokenHex, deviceTokenBase64, err := normalizeDeviceToken(request.DeviceToken)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}
	request.DeviceToken = deviceTokenHex

	params := buildIOSDeviceParams(deviceTokenBase64, registerTzOffset(request.TzOffset))
	deviceConfig := createIOSDeviceConfig(
		&params,
		request.AppVersion,
		request.DeviceModel,
		request.SystemLangCode,
		request.SystemVersion,
		request.LangCode,
	)
	zapLogger, err := getTelegramDebugLogger()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": err.Error(),
		})
		return
	}
	options := telegram.Options{
		DC:                request.DC,
		CompressThreshold: 1000,
		DialTimeout:       30 * time.Second,
		Device:            deviceConfig,
		Layer:             request.Layer,
		Logger:            logzap.New(zapLogger),
		MaxRetries:        1,
		EnablePFS:         true,
		TempKeyTTL:        86400, // 可选，默认也是 24 小时
		ReconnectionBackoff: func() backoff.BackOff {
			return backoff.WithMaxRetries(backoff.NewConstantBackOff(time.Nanosecond), 100)
		},
	}
	if tlSendLoggingEnabled() {
		options.Middlewares = []telegram.Middleware{
			telegram.MiddlewareFunc(tlSendLoggingMiddleware),
		}
		options.WireTracer = tlWireLoggingTracer{}
		log.Printf("TL send logging enabled for session=%s", request.Session)
	}
	// 没传 sessionPath 时用内存 storage：导出口也要能读到 auth key，
	// 否则 session 一旦不落盘就导不出来。
	var storage session.Storage
	if sessionPath != "" {
		storage = &session.FileStorage{Path: sessionPath}
	} else {
		storage = &session.StorageMemory{}
	}
	options.SessionStorage = storage
	network, netErr := registerBuildNetwork(request.Proxy)
	if netErr != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": netErr.Error(),
		})
		return
	}
	options.Resolver = network.Resolver()
	registerNetworks.Store(request.Session, network)
	connState := registerRegisterConnState(request.Session)
	options.OnConnectionState = connState.Update
	options.ReconnectionBackoff = registerReconnectionBackoff
	client := telegram.NewClient(IOSAppId, IOSAppHash, options)

	if old, loaded := telegramSessions.Load(request.Session); loaded {
		oldSession := old.(*telegramClientSession)
		oldSession.cancel()
		_ = oldSession.client.Close()
		telegramSessions.Delete(request.Session)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan error, 1)
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		err := client.Run(ctx, func(ctx context.Context) error {
			if err := client.Ping(ctx); err != nil {
				return err
			}
			ready <- nil
			<-ctx.Done()
			return nil
		})
		select {
		case ready <- err:
		default:
		}
	}()

	select {
	case err := <-ready:
		if err != nil {
			cancel()
			_ = client.Close()
			<-runDone
			if writeFloodWaitError(c, err, "") || writeRetryLimitError(c, err) || writeContextError(c, err, "") {
				return
			}
			c.JSON(http.StatusOK, gin.H{
				"status":  "error",
				"code":    http.StatusBadGateway,
				"message": err.Error(),
			})
			return
		}
	case <-time.After(45 * time.Second):
		cancel()
		_ = client.Close()
		<-runDone
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusGatewayTimeout,
			"message": "timeout waiting for Telegram client connection",
		})
		return
	}

	telegramSessions.Store(request.Session, &telegramClientSession{
		client:           client,
		cancel:           cancel,
		drivenByRun:      true,
		storage:          storage,
		platform:         "ios",
		last_action:      "create",
		create:           int(time.Now().Unix()),
		dc:               request.DC,
		last_action_at:   time.Now().Unix(),
		phone:            request.Phone,
		device_token:     deviceTokenHex,
		logout_tokens:    logoutTokens,
		layer:            request.Layer,
		app_version:      request.AppVersion,
		device_model:     request.DeviceModel,
		system_lang_code: request.SystemLangCode,
		system_version:   request.SystemVersion,
		lang_code:        request.LangCode,
		device_params:    params,
	})
	resp, err := client.API().HelpGetNearestDC(ctx)
	if err != nil {
		if writeFloodWaitError(c, err, request.Session) {
			return
		}
	}
	fmt.Println(resp)

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"code":        http.StatusOK,
		"session":     request.Session,
		"sessionPath": sessionPath,
		"dc":          request.DC,
	})
}

func validateCreateAndroidClientRequest(request createAndroidClientRequest) error {
	switch {
	case request.DC <= 0:
		return fmt.Errorf("dc is required")
	case request.Layer <= 0:
		return fmt.Errorf("layer is required")
	case request.AppVersion == "":
		return fmt.Errorf("appVersion is required")
	case request.DeviceModel == "":
		return fmt.Errorf("deviceModel is required")
	case request.SystemLangCode == "":
		return fmt.Errorf("systemLangCode is required")
	case request.SystemVersion == "":
		return fmt.Errorf("systemVersion is required")
	case request.LangCode == "":
		return fmt.Errorf("langCode is required")
	default:
		return nil
	}
}

// apiExportSession returns the authkey plus the Telethon session and module JSON.
func apiExportSession(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	var request exportTelethonRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "invalid JSON request"})
		return
	}
	clientSession, ok := lookupTelegramSession(c, request.Session)
	if !ok {
		return
	}
	bundle, ok := exportSessionBundle(c, request.Session, clientSession)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"code":          http.StatusOK,
		"session":       request.Session,
		"dc":            bundle.DC,
		"userId":        bundle.UserID,
		"phone":         bundle.Phone,
		"authkey":       hex.EncodeToString(bundle.AuthKey),
		"sessionBase64": base64.StdEncoding.EncodeToString(bundle.Session),
		"jsonBase64":    base64.StdEncoding.EncodeToString(bundle.JSON),
	})
}

// apiExportSessionMin exports the minimal {dc, authkey, appid, apphash, phone}.
func apiExportSessionMin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request exportSessionMinRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "invalid JSON request"})
		return
	}
	clientSession, ok := lookupTelegramSession(c, request.Session)
	if !ok {
		return
	}
	if clientSession.storage == nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": "session has no storage"})
		return
	}
	loader := session.Loader{Storage: clientSession.storage}
	data, err := loader.Load(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadGateway, "message": "failed to load persisted session"})
		return
	}
	appID, appHash, err := appCredentialsForPlatform(clientSession.platform)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "code": http.StatusBadRequest, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"dc":      data.DC,
		"authkey": hex.EncodeToString(data.AuthKey),
		"appid":   appID,
		"apphash": appHash,
		"phone":   clientSession.getPhone(),
	})
}

// registerClientProfile 描述一类客户端的创建参数（凭证 / 平台 / 设备默认值 / 初始化参数）。
type registerClientProfile struct {
	AppID         int
	AppHash       string
	Platform      string
	SessionPrefix string
	// 可省略字段的默认值；留空表示仍然必填
	DefaultLayer          int
	DefaultAppVersion     string
	DefaultDeviceModel    string
	DefaultSystemVersion  string
	DefaultSystemLangCode string
	DefaultLangCode       string
	LangPack              string
	BuildParams           func(deviceToken string, tzOffset int, platform string) tg.JSONObject
}

func (p registerClientProfile) deviceConfig(params *tg.JSONObject, request createAndroidClientRequest) telegram.DeviceConfig {
	langPack := p.LangPack
	if langPack == "" {
		langPack = "android"
	}
	return telegram.DeviceConfig{
		DeviceModel:    request.DeviceModel,
		SystemVersion:  request.SystemVersion,
		AppVersion:     request.AppVersion,
		SystemLangCode: request.SystemLangCode,
		LangPack:       langPack,
		LangCode:       request.LangCode,
		Params:         params,
	}
}

func buildAndroidClientParams(deviceToken string, tzOffset int, _ string) tg.JSONObject {
	return buildAndroidDeviceParams(deviceToken, tzOffset, "org.telegram.messenger")
}

// buildWebClientParams web 端只带时区，没有 device_token/包名等字段。
func buildWebClientParams(_ string, tzOffset int, _ string) tg.JSONObject {
	return tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "tz_offset", Value: &tg.JSONNumber{Value: float64(tzOffset)}},
	}}
}

var (
	androidClientProfile = registerClientProfile{
		AppID: AndroidAppId, AppHash: AndroidAppHash,
		Platform: "android", SessionPrefix: "android",
		LangPack: "android", BuildParams: buildAndroidClientParams,
	}
	webClientProfile = registerClientProfile{
		AppID: WebAppId, AppHash: WebAppHash,
		Platform: "web", SessionPrefix: "web",
		DefaultLayer: tg.Layer, DefaultAppVersion: webDefaultAppVersion,
		DefaultDeviceModel: webDefaultDeviceModel, DefaultSystemVersion: webDefaultSystemVer,
		DefaultSystemLangCode: "en-US", DefaultLangCode: "en",
		LangPack: "webk", BuildParams: buildWebClientParams,
	}
)

// registerCreateClient 是各类客户端（Android / Telegram X / Web）共用的创建流程。
func registerCreateClient(c *gin.Context, profile registerClientProfile) {
	var request createAndroidClientRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}
	// 可省略字段按 profile 的默认值补齐（206 这类低 layer 会被服务端按旧客户端对待）。
	if request.Layer <= 0 {
		request.Layer = profile.DefaultLayer
	}
	if request.AppVersion == "" {
		request.AppVersion = profile.DefaultAppVersion
	}
	if request.DeviceModel == "" {
		request.DeviceModel = profile.DefaultDeviceModel
	}
	if request.SystemVersion == "" {
		request.SystemVersion = profile.DefaultSystemVersion
	}
	if request.SystemLangCode == "" {
		request.SystemLangCode = profile.DefaultSystemLangCode
	}
	if request.LangCode == "" {
		request.LangCode = profile.DefaultLangCode
	}
	if err := validateCreateAndroidClientRequest(request); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}
	logoutTokens, err := decodeLogoutTokens(request.LogoutTokens)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}

	if request.Session == "" {
		var err error
		request.Session, err = generateSessionID(profile.SessionPrefix)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"status":  "error",
				"code":    http.StatusInternalServerError,
				"message": err.Error(),
			})
			return
		}
	}

	sessionPath := request.SessionPath
	deviceToken := normalizeAndroidDeviceToken()
	params := profile.BuildParams(deviceToken, registerTzOffset(request.TzOffset), profile.Platform)
	deviceConfig := profile.deviceConfig(&params, request)
	zapLogger, err := getTelegramDebugLogger()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusInternalServerError,
			"message": err.Error(),
		})
		return
	}
	options := telegram.Options{
		DC:                request.DC,
		CompressThreshold: 1000,
		DialTimeout:       30 * time.Second,
		Device:            deviceConfig,
		Layer:             request.Layer,
		Logger:            logzap.New(zapLogger),
		MaxRetries:        1,
		EnablePFS:         true,
		TempKeyTTL:        86400,
		ReconnectionBackoff: func() backoff.BackOff {
			return backoff.WithMaxRetries(backoff.NewConstantBackOff(time.Nanosecond), 100)
		},
	}
	if tlSendLoggingEnabled() {
		options.Middlewares = []telegram.Middleware{
			telegram.MiddlewareFunc(tlSendLoggingMiddleware),
		}
		options.WireTracer = tlWireLoggingTracer{}
		log.Printf("TL send logging enabled for session=%s", request.Session)
	}
	// 没传 sessionPath 时用内存 storage：导出口也要能读到 auth key，
	// 否则 session 一旦不落盘就导不出来。
	var storage session.Storage
	if sessionPath != "" {
		storage = &session.FileStorage{Path: sessionPath}
	} else {
		storage = &session.StorageMemory{}
	}
	options.SessionStorage = storage
	network, netErr := registerBuildNetwork(request.Proxy)
	if netErr != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": netErr.Error(),
		})
		return
	}
	options.Resolver = network.Resolver()
	registerNetworks.Store(request.Session, network)
	connState := registerRegisterConnState(request.Session)
	options.OnConnectionState = connState.Update
	options.ReconnectionBackoff = registerReconnectionBackoff
	client := telegram.NewClient(profile.AppID, profile.AppHash, options)

	if old, loaded := telegramSessions.Load(request.Session); loaded {
		oldSession := old.(*telegramClientSession)
		oldSession.cancel()
		_ = oldSession.client.Close()
		telegramSessions.Delete(request.Session)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan error, 1)
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		err := client.Run(ctx, func(ctx context.Context) error {
			if err := client.Ping(ctx); err != nil {
				return err
			}
			ready <- nil
			<-ctx.Done()
			return nil
		})
		select {
		case ready <- err:
		default:
		}
	}()

	select {
	case err := <-ready:
		if err != nil {
			cancel()
			_ = client.Close()
			<-runDone
			if writeFloodWaitError(c, err, "") || writeRetryLimitError(c, err) || writeContextError(c, err, "") {
				return
			}
			c.JSON(http.StatusOK, gin.H{
				"status":  "error",
				"code":    http.StatusBadGateway,
				"message": err.Error(),
			})
			return
		}
	case <-time.After(45 * time.Second):
		cancel()
		_ = client.Close()
		<-runDone
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusGatewayTimeout,
			"message": "timeout waiting for Telegram client connection",
		})
		return
	}

	telegramSessions.Store(request.Session, &telegramClientSession{
		client:           client,
		cancel:           cancel,
		drivenByRun:      true,
		storage:          storage,
		platform:         profile.Platform,
		last_action:      "create",
		create:           int(time.Now().Unix()),
		dc:               request.DC,
		last_action_at:   time.Now().Unix(),
		phone:            request.Phone,
		device_token:     deviceToken,
		logout_tokens:    logoutTokens,
		layer:            request.Layer,
		app_version:      request.AppVersion,
		device_model:     request.DeviceModel,
		system_lang_code: request.SystemLangCode,
		system_version:   request.SystemVersion,
		lang_code:        request.LangCode,
		device_params:    params,
	})
	resp, err := client.API().HelpGetNearestDC(ctx)
	if err != nil {
		if writeFloodWaitError(c, err, request.Session) {
			return
		}
	}
	fmt.Println(resp)

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"code":        http.StatusOK,
		"session":     request.Session,
		"sessionPath": sessionPath,
		"dc":          request.DC,
		"platform":    profile.Platform,
		"layer":       request.Layer,
		"appVersion":  request.AppVersion,
	})
}

// apiCreateAndroidClient 官方 Android 客户端（api_id 4）。
func apiCreateAndroidClient(c *gin.Context) {
	registerCreateClient(c, androidClientProfile)
}

// apiCreateWebClient Telegram Web 客户端（api_id 2496）。
func apiCreateWebClient(c *gin.Context) {
	registerCreateClient(c, webClientProfile)
}

func apiCreateApnsWithJSON(c *gin.Context) {
	var request apnsCreateRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.Session == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session and json are required",
		})
		return
	}
	jsonData, err := normalizeApnsJSON(request.JSON)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": err.Error(),
		})
		return
	}

	client := apns.NewApnsClient()
	client.SetProxy(request.Proxy)
	if code, err := client.LoadPushCertConnectJson(jsonData); err != nil {
		client.Close()
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    code,
			"message": err.Error(),
		})
		return
	}

	storeApnsSession(request.Session, client, jsonData)
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
	})
}

func apiCreateApnsNormal(c *gin.Context) {
	var request apnsCreateRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.Session == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}

	client := apns.NewApnsClient()
	client.SetProxy(request.Proxy)
	if code, err := client.Connect(); err != nil {
		//client.Close()
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    code,
			"message": err.Error(),
		})
		return
	}
	storeApnsSession(request.Session, client, client.GetPushCertJSON())
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
	})
}

func apiApnsGetPushToken(c *gin.Context) {
	session := c.Query("session")
	appName := c.Query("appName")
	item, ok := getApnsSession(session)
	if !ok || item.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "APNS session not found",
		})
		return
	}

	token, err := item.client.GetAppToken(appName)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"message": err.Error(),
		})
		return
	}
	//开启推送用 不必理会
	item.client.SetFilter(strings.Fields(appName))
	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"code":   http.StatusOK,
		"token":  base64.StdEncoding.EncodeToString(token),
	})
}

func apiApnsGetJSONCache(c *gin.Context) {
	session := c.Query("session")
	item, ok := getApnsSession(session)
	if !ok || len(item.jsonData) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"status":  http.StatusNotFound,
			"code":    http.StatusNotFound,
			"message": "APNS JSON cache not found",
		})
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", item.jsonData)
}

// apiApnsGetPush returns the last notification received by an APNS client.
func apiApnsGetPush(c *gin.Context) {
	session := c.Query("session")
	item, ok := getApnsSession(session)
	if !ok || item.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "APNS session not found",
		})
		return
	}
	record := item.client.LastPush()
	response := gin.H{
		"status":   "success",
		"code":     http.StatusOK,
		"session":  session,
		"received": record != nil,
	}
	if record != nil {
		response["receivedAt"] = record.ReceivedAt
		response["valid"] = record.Error == "" && record.Parsed != nil
		if len(record.Payload) > 0 {
			response["payload"] = string(record.Payload)
		}
		if record.Parsed != nil {
			response["push"] = record.Parsed
		}
		if record.Error != "" {
			response["error"] = record.Error
		}
	}
	c.JSON(http.StatusOK, response)
}

func apiApnsCloseClient(c *gin.Context) {
	session := c.Query("session")
	if session == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "session is required",
		})
		return
	}

	item, ok := deleteApnsSession(session)
	if !ok || item == nil || item.client == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusNotFound,
			"message": "APNS session not found",
		})
		return
	}

	item.client.Close()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": session,
		"message": "APNS client closed",
	})
}

const (
	defaultRegisterPort = 8080
	defaultHelpToolPort = 8081
)

type serviceConfig struct {
	RegisterPort int `json:"register_port"`
	HelpToolPort int `json:"help_tool_port"`
}

// loadServiceConfig reads service_config.json from the working directory and
// falls back to the default ports when the file or a field is missing or invalid.
func loadServiceConfig() serviceConfig {
	cfg := serviceConfig{RegisterPort: defaultRegisterPort, HelpToolPort: defaultHelpToolPort}
	data, err := os.ReadFile("service_config.json")
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return serviceConfig{RegisterPort: defaultRegisterPort, HelpToolPort: defaultHelpToolPort}
	}
	if cfg.RegisterPort <= 0 {
		cfg.RegisterPort = defaultRegisterPort
	}
	if cfg.HelpToolPort <= 0 {
		cfg.HelpToolPort = defaultHelpToolPort
	}
	return cfg
}

func main() {
	server := gin.New()
	//server.Use(func(c *gin.Context) {
	//	if c.Request.URL.Path == "/api/security/2fa/set" || c.Request.URL.Path == "/api/security/2fa/check" {
	//		c.Request.URL.RawQuery = ""
	//		c.Request.RequestURI = c.Request.URL.EscapedPath()
	//	}
	//	c.Next()
	//}, gin.Logger(), gin.Recovery())
	registerRoutes(server)
	addr := fmt.Sprintf("127.0.0.1:%d", loadServiceConfig().RegisterPort)
	log.Printf("register service listening on %s", addr)
	if err := server.Run(addr); err != nil {
		panic(fmt.Errorf("start HTTP server: %w", err))
	}
}
