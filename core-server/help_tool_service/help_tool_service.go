package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/cenkalti/backoff/v4"
	"github.com/gin-gonic/gin"
	"github.com/gotd/td/core-server/internal/tgcommon"
	"github.com/gotd/td/core-server/telethonsession"
	"github.com/gotd/td/crypto"
	"github.com/gotd/td/session"
	"github.com/gotd/td/session/tdesktop"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/nyaruka/phonenumbers"
)

const (
	helpToolIOSAppID     = 8
	helpToolIOSAppHash   = "7245de8e747a0d6fbe11f7cc14fcc0bb"
	helpToolAndroidAppID = 4

	helpToolAndroidAppHash                = "014b35b6184100b085b0d0572f9b5103"
	helpToolAndroidCertificateFingerprint = "49C1522548EBACD46CE322B6FD47F6092BB745D0F88082145CAF35E14DCC38E1"

	helpToolDesktopAppID   = 2040
	helpToolDesktopAppHash = "b18441a1ff607e10a989891a5462e627"
)

const (
	helpToolPlatformIOS     = "ios"
	helpToolPlatformAndroid = "android"
	helpToolPlatformDesktop = "desktop"
)

const (
	helpToolLoginTypeAuthKey  = "authkey"
	helpToolLoginTypeQR       = "qr"
	helpToolLoginTypeTData    = "tdata"
	helpToolLoginTypeTelethon = "telethon"
	helpToolLoginTypePasskey  = "passkey"
)

type helpToolIOSAuthKeyLoginRequest struct {
	Session        string `json:"session"`
	SessionPath    string `json:"sessionPath"`
	Phone          string `json:"phone"`
	DC             int    `json:"dc"`
	DeviceToken    string `json:"deviceToken"`
	Layer          int    `json:"layer"`
	AppVersion     string `json:"appVersion"`
	DeviceModel    string `json:"deviceModel"`
	SystemLangCode string `json:"systemLangCode"`
	SystemVersion  string `json:"systemVersion"`
	LangCode       string `json:"langCode"`
	Proxy          string `json:"proxy"`
	AuthKey        string `json:"authkey"`
	TzOffset       *int   `json:"tz_offset,omitempty"`
}

type helpToolAndroidAuthKeyLoginRequest struct {
	Session        string `json:"session"`
	SessionPath    string `json:"sessionPath"`
	Phone          string `json:"phone"`
	DC             int    `json:"dc"`
	Layer          int    `json:"layer"`
	AppVersion     string `json:"appVersion"`
	DeviceModel    string `json:"deviceModel"`
	SystemLangCode string `json:"systemLangCode"`
	SystemVersion  string `json:"systemVersion"`
	LangCode       string `json:"langCode"`
	Proxy          string `json:"proxy"`
	AuthKey        string `json:"authkey"`
	TzOffset       *int   `json:"tz_offset,omitempty"`
}

type helpToolTelethonExportRequest struct {
	AuthKey      string `json:"authkey"`
	DC           int    `json:"dc"`
	TemplatePath string `json:"templatePath"`
}

type helpToolClientTelethonExportRequest struct {
	Session string `json:"session"`
}

type helpToolTelethonLoginRequest struct {
	Session        string `json:"session"`
	SessionBase64  string `json:"sessionBase64"`
	SessionString  string `json:"sessionString"`
	Platform       string `json:"platform"`
	AppVersion     string `json:"appVersion"`
	Layer          int    `json:"layer"`
	Proxy          string `json:"proxy"`
	Phone          string `json:"phone"`
	AppID          int    `json:"appId,omitempty"`
	AppHash        string `json:"appHash,omitempty"`
	TzOffset       *int   `json:"tz_offset,omitempty"`
	Device         string `json:"device,omitempty"`
	DeviceModel    string `json:"deviceModel,omitempty"`
	SystemVersion  string `json:"systemVersion,omitempty"`
	SystemLangCode string `json:"systemLangCode,omitempty"`
	LangCode       string `json:"langCode,omitempty"`
}

type helpToolPlatformResolveRequest struct {
	AppID   int    `json:"appId"`
	AppHash string `json:"appHash"`
}

type helpToolSetTwoFactorRequest struct {
	Session     string  `json:"session"`
	NewPassword string  `json:"newPassword"`
	OldPassword string  `json:"oldPassword"`
	Hint        string  `json:"hint"`
	Email       *string `json:"email,omitempty"`
}

type helpToolCheckTwoFactorRequest struct {
	Session  string `json:"session"`
	Password string `json:"password"`
}

type helpToolVerifyTwoFactorRequest struct {
	Session  string `json:"session"`
	Password string `json:"password"`
}

type helpToolTwoFactorStatusRequest struct {
	Session string `json:"session"`
}

type helpToolResetTwoFactorRequest struct {
	Session string `json:"session"`
}

type helpToolCancelTwoFactorResetRequest struct {
	Session string `json:"session"`
}

type helpToolTwoFactorRecoveryRequest struct {
	Session string `json:"session"`
}

type helpToolTwoFactorRecoveryCheckRequest struct {
	Session string `json:"session"`
	Code    string `json:"code"`
}

type helpToolTwoFactorRecoveryCompleteRequest struct {
	Session     string  `json:"session"`
	Code        string  `json:"code"`
	NewPassword string  `json:"newPassword"`
	Hint        string  `json:"hint"`
	Email       *string `json:"email,omitempty"`
}

type helpToolTwoFactorRecoveryEmailRequest struct {
	Session  string `json:"session"`
	Password string `json:"password"`
}

type helpToolTwoFactorRecoveryConfirmRequest struct {
	Session string `json:"session"`
	Code    string `json:"code"`
}

type helpToolLogoutRequest struct {
	Session string `json:"session"`
}

type helpToolInitPasskeyRegistrationRequest struct {
	Session string `json:"session"`
}

type helpToolRegisterPasskeyRequest struct {
	Session    string                            `json:"session"`
	Credential helpToolPasskeyCredentialResponse `json:"credential"`
}

type helpToolPasskeyCredentialResponse struct {
	ID       string                               `json:"id"`
	RawID    string                               `json:"rawId"`
	Response helpToolPasskeyAuthenticatorResponse `json:"response"`
}

type helpToolPasskeyAuthenticatorResponse struct {
	ClientDataJSON    string `json:"clientDataJSON"`
	AttestationObject string `json:"attestationObject"`
}

type helpToolGetPasskeysRequest struct {
	Session string `json:"session"`
}

type helpToolDeletePasskeyRequest struct {
	Session string `json:"session"`
	ID      string `json:"id"`
}

type helpToolPasskeyResponse struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Date            int    `json:"date"`
	SoftwareEmojiID string `json:"softwareEmojiId,omitempty"`
	LastUsageDate   *int   `json:"lastUsageDate,omitempty"`
}

type helpToolPasskeyLoginInitRequest struct {
	Session        string `json:"session"`
	Platform       string `json:"platform"`
	AppVersion     string `json:"appVersion"`
	Layer          int    `json:"layer"`
	DC             int    `json:"dc,omitempty"`
	Proxy          string `json:"proxy,omitempty"`
	DeviceModel    string `json:"deviceModel,omitempty"`
	SystemVersion  string `json:"systemVersion,omitempty"`
	DeviceToken    string `json:"deviceToken,omitempty"`
	SystemLangCode string `json:"systemLangCode,omitempty"`
	LangCode       string `json:"langCode,omitempty"`
	TzOffset       *int   `json:"tz_offset,omitempty"`
}

type helpToolMinAuthKeyLoginRequest struct {
	DC             int    `json:"dc"`
	AuthKey        string `json:"authkey"`
	AppID          int    `json:"appid"`
	AppHash        string `json:"apphash"`
	Phone          string `json:"phone,omitempty"`
	AppVersion     string `json:"appVersion"`
	DeviceModel    string `json:"deviceModel,omitempty"`
	SystemVersion  string `json:"systemVersion,omitempty"`
	DeviceToken    string `json:"deviceToken,omitempty"`
	SystemLangCode string `json:"systemLangCode,omitempty"`
	LangCode       string `json:"langCode,omitempty"`
	Session        string `json:"session,omitempty"`
	Layer          int    `json:"layer,omitempty"`
	Proxy          string `json:"proxy,omitempty"`
	TzOffset       *int   `json:"tz_offset,omitempty"`
}

type helpToolPasskeyLoginResponse struct {
	ClientDataJSON    string `json:"clientDataJSON"`
	AuthenticatorData string `json:"authenticatorData"`
	Signature         string `json:"signature"`
	UserHandle        string `json:"userHandle"`
}

type helpToolPasskeyLoginCredential struct {
	ID       string                       `json:"id"`
	RawID    string                       `json:"rawId"`
	Response helpToolPasskeyLoginResponse `json:"response"`
}

type helpToolPasskeyLoginFinishRequest struct {
	Session       string                         `json:"session"`
	Credential    helpToolPasskeyLoginCredential `json:"credential"`
	FromDCID      int                            `json:"fromDcId,omitempty"`
	FromAuthKeyID int64                          `json:"fromAuthKeyId,omitempty"`
}

type helpToolPasskeyLoginCancelRequest struct {
	Session string `json:"session"`
}

type helpToolGetAuthorizationsRequest struct {
	Session string `json:"session"`
}

type helpToolAcceptQRLoginRequest struct {
	Session string `json:"session"`
	Token   string `json:"token"`
}

type helpToolResetAuthorizationRequest struct {
	Session string `json:"session"`
	Hash    string `json:"hash"`
}

type helpToolChangeAuthorizationSettingsRequest struct {
	Session                   string `json:"session"`
	Hash                      string `json:"hash"`
	Confirmed                 *bool  `json:"confirmed,omitempty"`
	EncryptedRequestsDisabled *bool  `json:"encryptedRequestsDisabled,omitempty"`
	CallRequestsDisabled      *bool  `json:"callRequestsDisabled,omitempty"`
}

type helpToolTDataExportRequest struct {
	DC        int    `json:"dc"`
	UserID    uint64 `json:"userId"`
	AuthKey   string `json:"authkey"`
	TDataPath string `json:"tdataPath"`
	Passcode  string `json:"passcode,omitempty"`
	Proxy     string `json:"proxy,omitempty"`
	Format    string `json:"format,omitempty"`
}

type helpToolTDataMultiAccount struct {
	DC      int    `json:"dc"`
	UserID  uint64 `json:"userId"`
	AuthKey string `json:"authkey"`
}

type helpToolTDataMultiExportRequest struct {
	Accounts []helpToolTDataMultiAccount `json:"accounts"`
	Passcode string                      `json:"passcode,omitempty"`
	Format   string                      `json:"format,omitempty"`
}

type helpToolClientTDataExportRequest struct {
	Session  string `json:"session"`
	Passcode string `json:"passcode,omitempty"`
	Format   string `json:"format,omitempty"`
}

type helpToolAuthorizationResponse struct {
	Hash                      string `json:"hash"`
	Current                   bool   `json:"current"`
	OfficialApp               bool   `json:"officialApp"`
	PasswordPending           bool   `json:"passwordPending"`
	EncryptedRequestsDisabled bool   `json:"encryptedRequestsDisabled"`
	CallRequestsDisabled      bool   `json:"callRequestsDisabled"`
	Unconfirmed               bool   `json:"unconfirmed"`
	DeviceModel               string `json:"deviceModel"`
	Platform                  string `json:"platform"`
	SystemVersion             string `json:"systemVersion"`
	APIID                     int    `json:"apiId"`
	AppName                   string `json:"appName"`
	AppVersion                string `json:"appVersion"`
	DateCreated               int    `json:"dateCreated"`
	DateActive                int    `json:"dateActive"`
	IP                        string `json:"ip"`
	Country                   string `json:"country"`
	Region                    string `json:"region"`
}

type helpToolGetAccountTTLRequest struct {
	Session string `json:"session"`
}

type helpToolSelfRequest struct {
	Session string `json:"session"`
}

type helpToolUserByPhoneRequest struct {
	Session string `json:"session"`
	// Phone 需要国际格式（可带 +，服务端会规整为 +<digits>）。
	Phone string `json:"phone"`
}

type helpToolSpamBotSendRequest struct {
	Session string `json:"session"`
	// Message 为空时默认发送 /start。
	Message string `json:"message"`
}

type helpToolSpamBotMessagesRequest struct {
	Session  string `json:"session"`
	Limit    int    `json:"limit"`
	OffsetID int    `json:"offsetId"`
}

// helpToolSpamBotCallbackRequest 点击 bot 消息里的 inline 回调按钮。
// Data 是 /spambot/messages 返回的 base64；DataText 是纯文本快捷方式（二选一）。
type helpToolSpamBotCallbackRequest struct {
	Session  string `json:"session"`
	MsgID    int    `json:"msgId"`
	Data     string `json:"data"`
	DataText string `json:"dataText"`
}

type helpToolSwitchProxyRequest struct {
	Session string `json:"session"`
	// Proxy 为空字符串表示改为直连。
	Proxy string `json:"proxy"`
}

type helpToolContactsRequest struct {
	Session string `json:"session"`
	// Hash 用于分页/缓存校验，首次传 0。
	Hash int64 `json:"hash,omitempty"`
}

type helpToolDialogsRequest struct {
	Session string `json:"session"`
}

type helpToolGroupMembersRequest struct {
	Session string `json:"session"`
	// GroupID 取自 /api/groups 返回的 groups[].id
	GroupID int64 `json:"groupId"`
	// Filter：recent（默认）/ admins / bots / search / contacts / banned / kicked
	Filter string `json:"filter,omitempty"`
	// Query：filter=search 时必填，其它过滤器可选
	Query  string `json:"query,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type helpToolSetAccountTTLRequest struct {
	Session string `json:"session"`
	Days    *int64 `json:"days"`
}

type helpToolDesktopQRStartRequest struct {
	Session     string `json:"session"`
	SessionPath string `json:"sessionPath"`
	DC          int    `json:"dc"`
	Proxy       string `json:"proxy"`
	Layer       int    `json:"layer"`
	AppVersion  string `json:"appVersion"`
	TzOffset    *int   `json:"tz_offset,omitempty"`
}

type helpToolDesktopQRSessionRequest struct {
	Session string `json:"session"`
}

type helpToolDesktopQRPasswordRequest struct {
	Session  string `json:"session"`
	Password string `json:"password"`
}

type helpToolTDataLoginRequest struct {
	Session     string  `json:"session"`
	TDataPath   string  `json:"tdataPath"`
	Path        string  `json:"path,omitempty"`
	Passcode    string  `json:"passcode,omitempty"`
	Proxy       string  `json:"proxy,omitempty"`
	AppVersion  string  `json:"appVersion,omitempty"`
	Layer       int     `json:"layer,omitempty"`
	AccountIDx  *uint32 `json:"accountIdx,omitempty"`
	SessionPath string  `json:"sessionPath,omitempty"`
	AppID       int     `json:"appId,omitempty"`
	AppHash     string  `json:"appHash,omitempty"`
	TzOffset    *int    `json:"tz_offset,omitempty"`
}

type helpToolTDataAccountsRequest struct {
	TDataPath string   `json:"tdataPath"`
	Path      string   `json:"path,omitempty"`
	Passcode  []string `json:"passcode,omitempty"`
}

type helpToolTDataAuthKeyLoginRequest struct {
	Session    string `json:"session"`
	Phone      string `json:"phone"`
	DC         int    `json:"dc"`
	Layer      int    `json:"layer"`
	AppVersion string `json:"appVersion"`
	Proxy      string `json:"proxy"`
	AuthKey    string `json:"authkey"`
	TzOffset   *int   `json:"tz_offset,omitempty"`
}

type helpToolClientSession struct {
	client        *telegram.Client
	cancel        context.CancelFunc
	phoneMu       sync.RWMutex
	phone         string
	sessionPath   string
	storage       session.Storage
	platform      string
	loginType     string
	device        telegram.DeviceConfig
	appVersion    string
	systemVersion string
	authKeyID     string
	activeOps     sync.WaitGroup
}

func (s *helpToolClientSession) getPhone() string {
	s.phoneMu.RLock()
	defer s.phoneMu.RUnlock()
	return s.phone
}

func (s *helpToolClientSession) setPhone(phone string) {
	s.phoneMu.Lock()
	defer s.phoneMu.Unlock()
	s.phone = phone
}

type helpToolDesktopQRSession struct {
	id              string
	sessionPath     string
	storage         session.Storage
	client          *telegram.Client
	lifetime        context.Context
	cancel          context.CancelFunc
	loggedIn        qrlogin.LoggedIn
	device          telegram.DeviceConfig
	appVersion      string
	systemVersion   string
	workerDone      chan struct{}
	clientSession   *helpToolClientSession
	activeOps       sync.WaitGroup
	state           string
	qrURL           string
	qrExpiresAt     int64
	errorCode       int
	errorType       string
	errorMessage    string
	futureAuthToken string
}

type helpToolPasskeyLoginSession struct {
	id         string
	client     *telegram.Client
	lifetime   context.Context
	cancel     context.CancelFunc
	dc         int
	platform   string
	appVersion string
	layer      int
	device     telegram.DeviceConfig
	storage    session.Storage
	activeOps  sync.WaitGroup
}

var (
	helpToolSessionMu     sync.Mutex
	helpToolLoginActive   = make(map[string]struct{})
	helpToolClosing       = make(map[string]struct{})
	helpToolClients       = make(map[string]*helpToolClientSession)
	helpToolDesktopQRs    = make(map[string]*helpToolDesktopQRSession)
	helpToolPasskeyLogins = make(map[string]*helpToolPasskeyLoginSession)
)

func apiHelpToolLoginIOSWithAuthKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolIOSAuthKeyLoginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := validateHelpToolIOSRequest(request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	_, tokenBase64, err := normalizeHelpToolDeviceToken(request.DeviceToken)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	params := helpToolIOSDeviceParams(tokenBase64, helpToolTzOffset(request.TzOffset))
	device := telegram.DeviceConfig{
		DeviceModel:    request.DeviceModel,
		SystemVersion:  request.SystemVersion,
		AppVersion:     request.AppVersion,
		SystemLangCode: request.SystemLangCode,
		LangPack:       "ios",
		LangCode:       request.LangCode,
		Params:         &params,
	}
	appID, appHash, ok := helpToolLoginCredentials(helpToolPlatformIOS, helpToolLoginTypeAuthKey)
	if !ok {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "unsupported login credentials")
		return
	}
	helpToolLoginWithAuthKey(c, request.Session, request.Proxy, request.AuthKey, request.DC,
		request.Layer, appID, appHash, device, request.Phone, helpToolPlatformIOS, helpToolLoginTypeAuthKey)
}

func apiHelpToolLoginAndroidWithAuthKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolAndroidAuthKeyLoginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := validateHelpToolAndroidRequest(request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	deviceToken := fmt.Sprintf("__FIREBASE_GENERATING_SINCE_%d__", time.Now().Unix())
	params := helpToolAndroidDeviceParams(deviceToken, helpToolTzOffset(request.TzOffset))
	device := telegram.DeviceConfig{
		DeviceModel:    request.DeviceModel,
		SystemVersion:  request.SystemVersion,
		AppVersion:     request.AppVersion,
		SystemLangCode: request.SystemLangCode,
		LangPack:       "android",
		LangCode:       request.LangCode,
		Params:         &params,
	}
	appID, appHash, ok := helpToolLoginCredentials(helpToolPlatformAndroid, helpToolLoginTypeAuthKey)
	if !ok {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "unsupported login credentials")
		return
	}
	helpToolLoginWithAuthKey(c, request.Session, request.Proxy, request.AuthKey, request.DC,
		request.Layer, appID, appHash, device, request.Phone, helpToolPlatformAndroid, helpToolLoginTypeAuthKey)
}

func CreateDeviceTDesktopWindows(tdesktopAppVersion string, tzOffset int) telegram.DeviceConfig {
	return telegram.DeviceConfig{
		DeviceModel:    "Desktop",
		SystemVersion:  "Windows 10",
		AppVersion:     tdesktopAppVersion + " x64",
		SystemLangCode: "en-US",
		LangPack:       "tdesktop",
		LangCode:       "en",
		Params: &tg.JSONObject{
			Value: []tg.JSONObjectValue{
				{Key: "tz_offset", Value: &tg.JSONNumber{Value: float64(tzOffset)}},
			},
		},
	}
}

// helpToolTelethonDeviceConfig builds a device config for Telethon session login.
func helpToolTelethonDeviceConfig(platform, appVersion string, tzOffset int) telegram.DeviceConfig {
	switch platform {
	case helpToolPlatformIOS:
		params := helpToolIOSDeviceParams("", tzOffset)
		return telegram.DeviceConfig{
			DeviceModel:    "iPhone XR",
			SystemVersion:  "15.3.1",
			AppVersion:     appVersion,
			SystemLangCode: "en-US",
			LangPack:       "ios",
			LangCode:       "en",
			Params:         &params,
		}
	case helpToolPlatformAndroid:
		params := helpToolAndroidDeviceParams(fmt.Sprintf("__FIREBASE_GENERATING_SINCE_%d__", time.Now().Unix()), tzOffset)
		return telegram.DeviceConfig{
			DeviceModel:    "Android",
			SystemVersion:  "Android 14",
			AppVersion:     appVersion,
			SystemLangCode: "en-US",
			LangPack:       "android",
			LangCode:       "en",
			Params:         &params,
		}
	default:
		return CreateDeviceTDesktopWindows(appVersion, tzOffset)
	}
}

// helpToolDeviceConfig builds a per-platform device config from explicit fields.
func helpToolDeviceConfig(platform, appVersion, deviceModel, systemVersion, deviceToken, systemLangCode, langCode string, tzOffset int) (telegram.DeviceConfig, error) {
	switch platform {
	case helpToolPlatformIOS:
		_, tokenBase64, err := normalizeHelpToolDeviceToken(deviceToken)
		if err != nil {
			return telegram.DeviceConfig{}, err
		}
		params := helpToolIOSDeviceParams(tokenBase64, tzOffset)
		return telegram.DeviceConfig{
			DeviceModel:    helpToolDefaultString(deviceModel, "iPhone 15 Pro"),
			SystemVersion:  helpToolDefaultString(systemVersion, "17.4.1"),
			AppVersion:     appVersion,
			SystemLangCode: helpToolDefaultString(systemLangCode, "en-US"),
			LangPack:       "ios",
			LangCode:       helpToolDefaultString(langCode, "en"),
			Params:         &params,
		}, nil
	case helpToolPlatformAndroid:
		token := fmt.Sprintf("__FIREBASE_GENERATING_SINCE_%d__", time.Now().Unix())
		params := helpToolAndroidDeviceParams(token, tzOffset)
		return telegram.DeviceConfig{
			DeviceModel:    helpToolDefaultString(deviceModel, "Samsung Galaxy S23"),
			SystemVersion:  helpToolDefaultString(systemVersion, "Android 14"),
			AppVersion:     appVersion,
			SystemLangCode: helpToolDefaultString(systemLangCode, "en-US"),
			LangPack:       "android",
			LangCode:       helpToolDefaultString(langCode, "en"),
			Params:         &params,
		}, nil
	case helpToolPlatformDesktop:
		return CreateDeviceTDesktopWindows(appVersion, tzOffset), nil
	default:
		return telegram.DeviceConfig{}, errors.New("platform must be ios, android or desktop")
	}
}

// helpToolPasskeyDeviceConfig builds a per-platform device config for passkey login.
func helpToolPasskeyDeviceConfig(request helpToolPasskeyLoginInitRequest) (telegram.DeviceConfig, error) {
	return helpToolDeviceConfig(request.Platform, request.AppVersion, request.DeviceModel,
		request.SystemVersion, request.DeviceToken, request.SystemLangCode, request.LangCode,
		helpToolTzOffset(request.TzOffset))
}

// helpToolDefaultString returns value, or fallback when value is empty.
func helpToolDefaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// helpToolTDataFormat maps a request format string to a tdesktop key data format.
func helpToolTDataFormat(value string) (tdesktop.KeyDataFormat, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "modern", "kd2", "7.3":
		return tdesktop.KeyDataModern, nil
	case "legacy":
		return tdesktop.KeyDataLegacy, nil
	default:
		return tdesktop.KeyDataModern, errors.New("format must be modern or legacy")
	}
}

var DesktopConfig = telegram.DeviceConfig{
	DeviceModel: "Desktop",
	// Operating system version.
	SystemVersion: "Windows 10",
	// Application version.
	AppVersion:     "6.9.3 x64",
	SystemLangCode: "en-US",
	// Language pack to use.
	LangPack: "tdesktop",
	// Code for the language used on the client, ISO 639-1 standard.
	LangCode: "en",
	Params: &tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "tz_offset", Value: &tg.JSONNumber{Value: 28800}},
	}},
}

func apiHelpToolDesktopQRStart(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolDesktopQRStartRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}

	if request.AppVersion == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "appVersion is required")
		return
	}
	if request.Layer == 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "layer is required")
		return
	}
	var storage session.Storage
	sessionPath := strings.TrimSpace(request.SessionPath)
	if sessionPath != "" {
		validPath, err := validateHelpToolDesktopQRSessionPath(sessionPath)
		if err != nil {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
			return
		}
		sessionPath = validPath
		storage = &session.FileStorage{Path: sessionPath}
	} else {
		storage = &session.StorageMemory{}
	}
	if request.DC != 0 && !helpToolIsProductionDC(request.DC) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported production dc")
		return
	}

	dispatcher := tg.NewUpdateDispatcher()
	loggedIn := qrlogin.OnLoginToken(&dispatcher)
	device := CreateDeviceTDesktopWindows(request.AppVersion, helpToolTzOffset(request.TzOffset))
	options := telegram.Options{
		DC:             request.DC,
		SessionStorage: storage,
		UpdateHandler:  dispatcher,
		Device:         device,
		Resolver:       telegram.TDesktopResolver(),
		DialTimeout:    30 * time.Second,
		Layer:          request.Layer,
	}
	network, netErr := helpToolBuildNetwork(request.Proxy)
	if netErr != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, netErr.Error())
		return
	}
	options.Resolver = network.Resolver()
	helpToolNetworks.Store(request.Session, network)
	appID, appHash, ok := helpToolLoginCredentials(helpToolPlatformDesktop, helpToolLoginTypeQR)
	if !ok {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "unsupported login credentials")
		return
	}
	connState := helpToolRegisterConnState(request.Session)
	options.OnConnectionState = connState.Update
	options.ReconnectionBackoff = helpToolReconnectionBackoff
	client := telegram.NewClient(appID, appHash, options)
	lifetime, cancel := context.WithCancel(context.Background())
	entry := &helpToolDesktopQRSession{
		id:            request.Session,
		sessionPath:   sessionPath,
		storage:       storage,
		client:        client,
		lifetime:      lifetime,
		cancel:        cancel,
		loggedIn:      loggedIn,
		device:        device,
		appVersion:    request.AppVersion,
		systemVersion: device.SystemVersion,
		workerDone:    make(chan struct{}),
		state:         "starting",
	}

	helpToolSessionMu.Lock()
	if _, active := helpToolLoginActive[request.Session]; active {
		helpToolSessionMu.Unlock()
		cancel()
		_ = client.Close()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session login already in progress")
		return
	}
	if _, closing := helpToolClosing[request.Session]; closing {
		helpToolSessionMu.Unlock()
		cancel()
		_ = client.Close()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is closing")
		return
	}
	if _, exists := helpToolClients[request.Session]; exists {
		helpToolSessionMu.Unlock()
		cancel()
		_ = client.Close()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session already exists")
		return
	}
	if _, exists := helpToolDesktopQRs[request.Session]; exists {
		helpToolSessionMu.Unlock()
		cancel()
		_ = client.Close()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session already exists")
		return
	}
	if sessionPath != "" && helpToolDesktopQRPathInUseLocked(sessionPath) {
		helpToolSessionMu.Unlock()
		cancel()
		_ = client.Close()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "sessionPath is already in use")
		return
	}
	helpToolLoginActive[request.Session] = struct{}{}
	helpToolDesktopQRs[request.Session] = entry
	helpToolSessionMu.Unlock()

	go runHelpToolDesktopQRLogin(entry)
	c.JSON(http.StatusAccepted, gin.H{
		"status": "success", "code": http.StatusAccepted,
		"session": request.Session, "state": "starting",
	})
}

func apiHelpToolDesktopQRStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolDesktopQRSessionRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireDesktopQRSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	writeHelpToolDesktopQRStatus(c, entry)
}

func apiHelpToolDesktopQRPassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolDesktopQRPasswordRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Password == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "password is required")
		return
	}
	entry, ok := helpToolAcquireDesktopQRSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	helpToolSessionMu.Lock()
	if entry.state != "awaiting_2fa" {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "session is not awaiting 2FA")
		return
	}
	entry.state = "checking_2fa"
	helpToolSessionMu.Unlock()

	authorization, err := entry.client.Auth().Password(c.Request.Context(), request.Password)
	if err != nil {
		helpToolSessionMu.Lock()
		if helpToolDesktopQRs[entry.id] == entry && entry.state == "checking_2fa" {
			entry.state = "awaiting_2fa"
		}
		helpToolSessionMu.Unlock()
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if authorization == nil {
		helpToolSessionMu.Lock()
		if helpToolDesktopQRs[entry.id] == entry && entry.state == "checking_2fa" {
			entry.state = "awaiting_2fa"
		}
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "Telegram returned an empty authorization")
		return
	}
	phone := helpToolAuthorizationPhone(authorization)
	if phone == "" {
		if user, err := entry.client.Self(c.Request.Context()); err == nil && user != nil {
			phone = user.Phone
		}
	}
	if !helpToolPublishDesktopQRAuthorization(entry, phone, helpToolFutureAuthTokenBase64(authorization.FutureAuthToken)) {
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is closing")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status": "success", "code": http.StatusOK,
		"session": entry.id, "state": "authorized", "authorized": true,
		"phone": phone,
	})
}

func apiHelpToolDesktopQRCancel(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolDesktopQRSessionRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	if !helpToolCloseDesktopQRSession(c, request.Session, "desktop QR login canceled") {
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "desktop QR login session not found")
	}
}

func validateHelpToolDesktopQRSessionPath(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("sessionPath must be an absolute path")
	}
	path = filepath.Clean(path)
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || !parent.IsDir() {
		return "", errors.New("sessionPath parent directory must exist")
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return "", errors.New("sessionPath must name a file")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", errors.New("sessionPath cannot be accessed")
	}
	return path, nil
}

func helpToolIsProductionDC(dc int) bool {
	for _, option := range dcs.Prod().Options {
		if option.ID == dc && !option.MediaOnly && !option.CDN {
			return true
		}
	}
	return false
}

func helpToolDesktopQRPathInUseLocked(path string) bool {
	for _, entry := range helpToolDesktopQRs {
		if helpToolSameDesktopQRPath(entry.sessionPath, path) {
			return true
		}
	}
	for _, entry := range helpToolClients {
		if entry.sessionPath != "" && helpToolSameDesktopQRPath(entry.sessionPath, path) {
			return true
		}
	}
	return false
}

func helpToolSameDesktopQRPath(left, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func runHelpToolDesktopQRLogin(entry *helpToolDesktopQRSession) {
	defer close(entry.workerDone)
	startup, cancelStartup := context.WithTimeout(entry.lifetime, 45*time.Second)
	defer cancelStartup()
	if err := entry.client.Start(startup, telegram.WithLifetime(entry.lifetime)); err != nil {
		helpToolFailDesktopQRLogin(entry, err)
		return
	}
	go watchHelpToolDesktopQRClient(entry)

	status, err := entry.client.Auth().Status(entry.lifetime)
	if err != nil {
		helpToolFailDesktopQRLogin(entry, err)
		return
	}
	if status.Authorized {
		phone := ""
		if user, err := entry.client.Self(entry.lifetime); err == nil && user != nil {
			phone = user.Phone
		}
		helpToolPublishDesktopQRAuthorization(entry, phone, "")
		return
	}

	authorization, err := entry.client.QR().Auth(entry.lifetime, entry.loggedIn, func(_ context.Context, token qrlogin.Token) error {
		helpToolSessionMu.Lock()
		defer helpToolSessionMu.Unlock()
		if helpToolDesktopQRs[entry.id] != entry || entry.state == "closing" {
			return context.Canceled
		}
		entry.state = "awaiting_scan"
		entry.qrURL = token.URL()
		entry.qrExpiresAt = token.Expires().Unix()
		return nil
	})
	if err != nil {
		if tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
			helpToolSessionMu.Lock()
			if helpToolDesktopQRs[entry.id] == entry && entry.state != "closing" {
				entry.state = "awaiting_2fa"
				entry.qrURL = ""
				entry.qrExpiresAt = 0
			}
			helpToolSessionMu.Unlock()
			return
		}
		helpToolFailDesktopQRLogin(entry, err)
		return
	}
	if authorization == nil {
		helpToolFailDesktopQRLogin(entry, errors.New("Telegram returned an empty authorization"))
		return
	}
	phone := helpToolAuthorizationPhone(authorization)
	if phone == "" {
		if user, err := entry.client.Self(entry.lifetime); err == nil && user != nil {
			phone = user.Phone
		}
	}
	futureAuthToken := helpToolFutureAuthTokenBase64(authorization.FutureAuthToken)
	helpToolPublishDesktopQRAuthorization(entry, phone, futureAuthToken)
}

func watchHelpToolDesktopQRClient(entry *helpToolDesktopQRSession) {
	<-entry.client.Done()
	err := entry.client.Wait(context.Background())
	helpToolSessionMu.Lock()
	defer helpToolSessionMu.Unlock()
	if helpToolDesktopQRs[entry.id] != entry {
		return
	}
	if _, closing := helpToolClosing[entry.id]; closing {
		return
	}
	if entry.state == "authorized" {
		entry.state = "stopped"
		delete(helpToolClients, entry.id)
		return
	}
	if entry.state != "failed" && entry.state != "stopped" {
		helpToolSetDesktopQRFailureLocked(entry, err)
	}
}

func helpToolFailDesktopQRLogin(entry *helpToolDesktopQRSession, err error) {
	helpToolSessionMu.Lock()
	if helpToolDesktopQRs[entry.id] != entry || entry.state == "closing" {
		helpToolSessionMu.Unlock()
		return
	}
	helpToolSetDesktopQRFailureLocked(entry, err)
	helpToolSessionMu.Unlock()
	entry.cancel()
	_ = entry.client.Close()
}

func helpToolSetDesktopQRFailureLocked(entry *helpToolDesktopQRSession, err error) {
	entry.state = "failed"
	entry.qrURL = ""
	entry.qrExpiresAt = 0
	entry.errorCode = http.StatusBadGateway
	entry.errorType = ""
	entry.errorMessage = "Telegram QR authorization failed"
	if errors.Is(err, context.DeadlineExceeded) {
		entry.errorCode = http.StatusGatewayTimeout
		entry.errorMessage = "Telegram QR authorization timed out"
	}
	var rpcErr *tgerr.Error
	if errors.As(err, &rpcErr) && rpcErr != nil {
		entry.errorType = rpcErr.Type
		entry.errorCode = rpcErr.Code
		if entry.errorCode < http.StatusBadRequest || entry.errorCode >= http.StatusInternalServerError {
			entry.errorCode = http.StatusBadGateway
		}
	}
}

// helpToolStorageAuthKeyID returns the hex-encoded auth key ID stored in storage.
func helpToolStorageAuthKeyID(storage session.Storage) string {
	if storage == nil {
		return ""
	}
	loader := session.Loader{Storage: storage}
	data, err := loader.Load(context.Background())
	if err != nil {
		return ""
	}
	return hex.EncodeToString(data.AuthKeyID)
}

// helpToolGetDCByPhone 根据手机号的国家码推断 Telegram DC（映射表由两个服务共用）。
func helpToolGetDCByPhone(phone string) int {
	return tgcommon.GetDCByPhone(phone)
}

// helpToolFutureAuthTokenBase64 encodes auth.authorization / auth.loggedOut
// future_auth_token (bytes) for JSON transport. Returns "" when absent.
func helpToolFutureAuthTokenBase64(token []byte) string {
	if len(token) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(token)
}

// helpToolAuthorizationPhone extracts the authorized user's phone from the result.
func helpToolAuthorizationPhone(authorization tg.AuthAuthorizationClass) string {
	auth, ok := authorization.(*tg.AuthAuthorization)
	if !ok || auth == nil {
		return ""
	}
	user, ok := auth.GetUser().(*tg.User)
	if !ok || user == nil {
		return ""
	}
	return user.Phone
}

func helpToolPublishDesktopQRAuthorization(entry *helpToolDesktopQRSession, phone, futureAuthToken string) bool {
	authKeyID := helpToolStorageAuthKeyID(entry.storage)
	helpToolSessionMu.Lock()
	defer helpToolSessionMu.Unlock()
	if helpToolDesktopQRs[entry.id] != entry || entry.state == "closing" ||
		entry.state == "failed" || entry.state == "stopped" {
		return false
	}
	entry.futureAuthToken = futureAuthToken
	clientEntry := &helpToolClientSession{
		client:        entry.client,
		cancel:        entry.cancel,
		phone:         phone,
		sessionPath:   entry.sessionPath,
		storage:       entry.storage,
		platform:      helpToolPlatformDesktop,
		loginType:     helpToolLoginTypeQR,
		device:        entry.device,
		appVersion:    entry.appVersion,
		systemVersion: entry.systemVersion,
		authKeyID:     authKeyID,
	}
	entry.clientSession = clientEntry
	entry.state = "authorized"
	entry.qrURL = ""
	entry.qrExpiresAt = 0
	entry.errorCode = 0
	entry.errorType = ""
	entry.errorMessage = ""
	helpToolClients[entry.id] = clientEntry
	delete(helpToolLoginActive, entry.id)
	go helpToolRefreshDesktopQRPhone(entry)
	return true
}

// helpToolRefreshDesktopQRPhone fetches the authorized user's phone and updates
// the published client (authorization has already succeeded at this point).
func helpToolRefreshDesktopQRPhone(entry *helpToolDesktopQRSession) {
	ctx, cancel := context.WithTimeout(entry.lifetime, 15*time.Second)
	defer cancel()
	user, err := entry.client.Self(ctx)
	if err != nil || user == nil || user.Phone == "" {
		return
	}
	helpToolSessionMu.Lock()
	if entry.clientSession != nil {
		entry.clientSession.setPhone(user.Phone)
	}
	if client := helpToolClients[entry.id]; client != nil {
		client.setPhone(user.Phone)
	}
	helpToolSessionMu.Unlock()
}

func helpToolAcquireDesktopQRSession(c *gin.Context, sessionID string) (*helpToolDesktopQRSession, bool) {
	if sessionID == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return nil, false
	}
	helpToolSessionMu.Lock()
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is closing")
		return nil, false
	}
	entry, ok := helpToolDesktopQRs[sessionID]
	if !ok {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "desktop QR login session not found")
		return nil, false
	}
	entry.activeOps.Add(1)
	helpToolSessionMu.Unlock()
	return entry, true
}

func writeHelpToolDesktopQRStatus(c *gin.Context, entry *helpToolDesktopQRSession) {
	helpToolSessionMu.Lock()
	response := gin.H{
		"status": "success", "code": http.StatusOK,
		"session": entry.id, "state": entry.state,
		"authorized": entry.state == "authorized",
	}
	if entry.clientSession != nil && entry.clientSession.getPhone() != "" {
		response["phone"] = entry.clientSession.getPhone()
	}
	if entry.qrURL != "" {
		response["qrUrl"] = entry.qrURL
		response["expiresAt"] = entry.qrExpiresAt
	}
	if entry.errorMessage != "" {
		response["status"] = "error"
		response["code"] = entry.errorCode
		response["message"] = entry.errorMessage
		if entry.errorType != "" {
			response["rpc_type"] = entry.errorType
		}
	}
	if entry.state == "authorized" && entry.futureAuthToken != "" {
		response["futureAuthToken"] = entry.futureAuthToken
	}
	helpToolSessionMu.Unlock()
	c.JSON(http.StatusOK, response)
}

func helpToolCloseDesktopQRSession(c *gin.Context, sessionID, message string) bool {
	helpToolSessionMu.Lock()
	entry, ok := helpToolDesktopQRs[sessionID]
	if !ok {
		helpToolSessionMu.Unlock()
		return false
	}
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is already closing")
		return true
	}
	helpToolClosing[sessionID] = struct{}{}
	entry.state = "closing"
	delete(helpToolClients, sessionID)
	helpToolSessionMu.Unlock()

	entry.cancel()
	err := entry.client.Close()
	entry.activeOps.Wait()
	if entry.clientSession != nil {
		entry.clientSession.activeOps.Wait()
	}
	<-entry.workerDone

	helpToolSessionMu.Lock()
	delete(helpToolDesktopQRs, sessionID)
	delete(helpToolLoginActive, sessionID)
	delete(helpToolClosing, sessionID)
	helpToolSessionMu.Unlock()
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram client close failed")
		return true
	}
	c.JSON(http.StatusOK, gin.H{
		"status": "success", "code": http.StatusOK,
		"session": sessionID, "state": "closed", "message": message,
	})
	return true
}

func validateHelpToolIOSRequest(request helpToolIOSAuthKeyLoginRequest) error {
	switch {
	case request.DC <= 0:
		return errors.New("dc is required")
	case request.Layer <= 0:
		return errors.New("layer is required")
	case request.AppVersion == "":
		return errors.New("appVersion is required")
	case request.DeviceModel == "":
		return errors.New("deviceModel is required")
	case request.SystemLangCode == "":
		return errors.New("systemLangCode is required")
	case request.SystemVersion == "":
		return errors.New("systemVersion is required")
	case request.LangCode == "":
		return errors.New("langCode is required")
	default:
		return nil
	}
}

func validateHelpToolAndroidRequest(request helpToolAndroidAuthKeyLoginRequest) error {
	switch {
	case request.DC <= 0:
		return errors.New("dc is required")
	case request.Layer <= 0:
		return errors.New("layer is required")
	case request.AppVersion == "":
		return errors.New("appVersion is required")
	case request.DeviceModel == "":
		return errors.New("deviceModel is required")
	case request.SystemLangCode == "":
		return errors.New("systemLangCode is required")
	case request.SystemVersion == "":
		return errors.New("systemVersion is required")
	case request.LangCode == "":
		return errors.New("langCode is required")
	default:
		return nil
	}
}

func normalizeHelpToolDeviceToken(value string) (string, string, error) {
	if value == "" {
		return "", "", nil
	}
	if len(value) == 64 {
		raw, err := hex.DecodeString(value)
		if err == nil && len(raw) == 32 {
			return strings.ToLower(hex.EncodeToString(raw)), base64.StdEncoding.EncodeToString(raw), nil
		}
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err == nil && len(raw) == 32 {
		return strings.ToLower(hex.EncodeToString(raw)), base64.StdEncoding.EncodeToString(raw), nil
	}
	return "", "", errors.New("device token must be a 32-byte APNS token in hex or Base64")
}

func helpToolIOSDeviceParams(deviceToken string, tzOffset int) tg.JSONObject {
	return tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "tz_offset", Value: &tg.JSONNumber{Value: float64(tzOffset)}},
		{Key: "device_token", Value: &tg.JSONString{Value: deviceToken}},
		{Key: "device_token_environment", Value: &tg.JSONString{Value: "production"}},
		{Key: "device_token_type", Value: &tg.JSONString{Value: "apns"}},
		{Key: "bundleId", Value: &tg.JSONString{Value: "ph.telegra.Telegraph"}},
	}}
}

func helpToolAndroidDeviceParams(deviceToken string, tzOffset int) tg.JSONObject {
	return tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "tz_offset", Value: &tg.JSONNumber{Value: float64(tzOffset)}},
		{Key: "device_token", Value: &tg.JSONString{Value: deviceToken}},
		{Key: "data", Value: &tg.JSONString{Value: helpToolAndroidCertificateFingerprint}},
		{Key: "perf_cat", Value: &tg.JSONNumber{Value: 2}},
		{Key: "installer", Value: &tg.JSONString{Value: "com.android.vending"}},
		{Key: "package_id", Value: &tg.JSONString{Value: "org.telegram.messenger"}},
	}}
}

// helpToolDefaultTzOffset is used when the request does not specify tz_offset.
const helpToolDefaultTzOffset = 28800

// helpToolTzOffset returns the request tz_offset or the default.
func helpToolTzOffset(value *int) int {
	if value != nil {
		return *value
	}
	return helpToolDefaultTzOffset
}

// helpToolLoginCredentials returns the app credentials for a platform and login
// method. The returned ok is false for unsupported combinations.
func helpToolLoginCredentials(platform, loginType string) (appID int, appHash string, ok bool) {
	switch loginType {
	case helpToolLoginTypeAuthKey, helpToolLoginTypeTelethon, helpToolLoginTypePasskey:
		switch platform {
		case helpToolPlatformIOS:
			return helpToolIOSAppID, helpToolIOSAppHash, true
		case helpToolPlatformAndroid:
			return helpToolAndroidAppID, helpToolAndroidAppHash, true
		case helpToolPlatformDesktop:
			return helpToolDesktopAppID, helpToolDesktopAppHash, true
		}
	case helpToolLoginTypeQR, helpToolLoginTypeTData:
		if platform == helpToolPlatformDesktop {
			return helpToolDesktopAppID, helpToolDesktopAppHash, true
		}
	}
	return 0, "", false
}

// helpToolPlatformForAppID maps an app ID to the matching platform.
func helpToolPlatformForAppID(appID int) (string, bool) {
	switch appID {
	case helpToolIOSAppID:
		return helpToolPlatformIOS, true
	case helpToolAndroidAppID:
		return helpToolPlatformAndroid, true
	case helpToolDesktopAppID:
		return helpToolPlatformDesktop, true
	}
	return "", false
}

func helpToolLoginWithAuthKey(c *gin.Context, sessionID, proxyURL, encodedKey string,
	dc, layer, appID int, appHash string, device telegram.DeviceConfig, phone, platform, loginType string,
) {
	validDC := false
	for _, option := range dcs.Prod().Options {
		if option.ID == dc && !option.MediaOnly && !option.CDN {
			validDC = true
			break
		}
	}
	if !validDC {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported production dc")
		return
	}

	var key crypto.Key
	decoded, err := hex.DecodeString(encodedKey)
	if err != nil || len(decoded) != len(key) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "authkey must be a 256-byte hexadecimal key")
		return
	}
	copy(key[:], decoded)
	if key.Zero() {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "authkey must not be all zeroes")
		return
	}
	if sessionID == "" {
		randomBytes := make([]byte, 12)
		if _, err := rand.Read(randomBytes); err != nil {
			helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to generate session")
			return
		}
		sessionID = "ios-" + hex.EncodeToString(randomBytes)
	}
	helpToolSessionMu.Lock()
	_, loginActive := helpToolLoginActive[sessionID]
	_, closing := helpToolClosing[sessionID]
	_, clientExists := helpToolClients[sessionID]
	_, qrSessionExists := helpToolDesktopQRs[sessionID]
	if loginActive || closing || clientExists || qrSessionExists {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session login already in progress")
		return
	}
	helpToolLoginActive[sessionID] = struct{}{}
	helpToolSessionMu.Unlock()
	defer func() {
		helpToolSessionMu.Lock()
		delete(helpToolLoginActive, sessionID)
		helpToolSessionMu.Unlock()
	}()

	storage := &session.StorageMemory{}
	keyID := key.ID()
	loader := session.Loader{Storage: storage}
	if err := loader.Save(c.Request.Context(), &session.Data{DC: dc, AuthKey: key[:], AuthKeyID: keyID[:]}); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to initialize session")
		return
	}
	options := telegram.Options{
		DC: dc, Layer: layer, Device: device, SessionStorage: storage,
		CompressThreshold: 1000, DialTimeout: 30 * time.Second, MaxRetries: 1,
		EnablePFS: true, TempKeyTTL: 86400,
	}
	// 与 tdata / QR / passkey / telethon 保持一致：用可切换的 network 对象，
	// 这样 /client/proxy 能热切换出口，/clients/online 也能上报 state / available。
	// 以前这里用闭包把 dialer 写死，导致 authkey 会话切不了代理、state 永远是 unknown。
	network, netErr := helpToolBuildNetwork(proxyURL)
	if netErr != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid proxy")
		return
	}
	options.Resolver = network.Resolver()
	helpToolNetworks.Store(sessionID, network)
	connState := helpToolRegisterConnState(sessionID)
	options.OnConnectionState = connState.Update
	options.ReconnectionBackoff = helpToolReconnectionBackoff

	client := telegram.NewClient(appID, appHash, options)
	lifetime, cancelLifetime := context.WithCancel(context.Background())
	published := false
	defer func() {
		if !published {
			cancelLifetime()
			helpToolNetworks.Delete(sessionID)
			if err := client.Close(); err != nil {
				log.Print("failed to close help-tool auth-key client")
			}
		}
	}()
	startup, cancelStartup := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancelStartup()
	if err := client.Start(startup, telegram.WithLifetime(lifetime)); err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	user, err := client.Self(startup)
	if err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if user == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
		return
	}
	data, err := loader.Load(startup)
	if err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if data.DC != dc || subtle.ConstantTimeCompare(data.AuthKey, key[:]) != 1 {
		helpToolAuthKeyLoginError(c, http.StatusUnauthorized, "authkey was not retained by Telegram")
		return
	}
	if err := startup.Err(); err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if phone == "" {
		phone = user.Phone
	}
	entry := &helpToolClientSession{
		client:        client,
		cancel:        cancelLifetime,
		phone:         phone,
		storage:       storage,
		platform:      platform,
		loginType:     loginType,
		device:        device,
		appVersion:    device.AppVersion,
		systemVersion: device.SystemVersion,
		authKeyID:     hex.EncodeToString(keyID[:]),
	}
	helpToolSessionMu.Lock()
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session is closing")
		return
	}
	helpToolClients[sessionID] = entry
	delete(helpToolLoginActive, sessionID)
	published = true
	helpToolSessionMu.Unlock()
	go func() {
		<-client.Done()
		cancelLifetime()
		helpToolSessionMu.Lock()
		if helpToolClients[sessionID] == entry {
			delete(helpToolClients, sessionID)
		}
		helpToolSessionMu.Unlock()
	}()
	c.JSON(http.StatusOK, gin.H{
		"status": "success", "code": http.StatusOK, "session": sessionID,
		"dc": dc, "userId": user.ID, "phone": user.Phone,
		"firstName": user.FirstName, "lastName": user.LastName, "username": user.Username,
		"authorized": true,
	})
}

// apiHelpToolSwitchProxy 中途切换某个会话的网络出口（代理 <-> 直连）。
//
// 代理/网络挂掉时，客户端会不断重连；重连时会读取这里更新后的出口，
// 所以切换后无需重建会话，已授权的 auth key 也不受影响。
// helpToolURLPattern 抓正文里的链接（http/https，遇到空白/引号/括号停）。
var helpToolURLPattern = regexp.MustCompile(`https?://[^\s<>"'\(\)]+`)

// helpToolUTF16Slice 按 UTF-16 code unit 偏移切 UTF-8 字符串。
// Telegram 的实体 offset/length 都是 UTF-16 计数，Go 的字符串是 UTF-8，
// 直接按字节切会错位（正文里有 emoji 时尤其明显）。
func helpToolUTF16Slice(s string, offset, length int) string {
	if offset < 0 || length <= 0 {
		return ""
	}
	start, end := -1, -1
	units := 0
	for i, r := range s {
		if start < 0 && units >= offset {
			start = i
		}
		if start >= 0 && units >= offset+length {
			end = i
			break
		}
		if r > 0xFFFF {
			units += 2
		} else {
			units++
		}
	}
	if start < 0 {
		return ""
	}
	if end < 0 {
		end = len(s)
	}
	return s[start:end]
}

// helpToolMessageURLs 取出消息里的链接：实体（含藏在文字后面的 TextURL）+ 正文正则。
// @SpamBot 的人机验证链接就是这样下发的，前端拿它做「打开验证页」。
func helpToolMessageURLs(message *tg.Message) []string {
	if message == nil {
		return nil
	}
	seen := make(map[string]struct{}, 2)
	out := make([]string, 0, 2)
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	for _, item := range message.Entities {
		switch entity := item.(type) {
		case *tg.MessageEntityTextURL:
			add(entity.URL)
		case *tg.MessageEntityURL:
			add(helpToolUTF16Slice(message.Message, entity.Offset, entity.Length))
		}
	}
	for _, u := range helpToolURLPattern.FindAllString(message.Message, -1) {
		add(u)
	}
	return out
}

// helpToolInlineButtons 把消息上的 inline 键盘拍平成按钮列表。
//
// 新版 TL（本仓库的 layer）里是 ReplyInlineMarkup → Rows[].Buttons[]，
// 每个 KeyboardInlineButton 只有 Text + Type，回调数据在 InlineButtonTypeCallback.Data 里。
// data 用 base64 返回（原始字节，可能是二进制），同时给 dataText 方便前端直接展示/回传。
func helpToolInlineButtons(markup tg.ReplyMarkupClass) []gin.H {
	// 回复键盘（底部的文字按钮）：点一下等于把按钮文字发出去
	if keyboard, ok := markup.(*tg.ReplyKeyboardMarkup); ok && keyboard != nil {
		if len(keyboard.Rows) == 0 {
			return nil
		}
		out := make([]gin.H, 0, len(keyboard.Rows))
		for ri, row := range keyboard.Rows {
			for ci, btn := range row.Buttons {
				out = append(out, gin.H{
					"row":      ri,
					"col":      ci,
					"text":     btn.Text,
					"kind":     "text",
					"dataText": btn.Text,
				})
			}
		}
		return out
	}

	inline, ok := markup.(*tg.ReplyInlineMarkup)
	if !ok || inline == nil || len(inline.Rows) == 0 {
		return nil
	}
	out := make([]gin.H, 0, len(inline.Rows))
	for ri, row := range inline.Rows {
		for ci, btn := range row.Buttons {
			item := gin.H{
				"row":  ri,
				"col":  ci,
				"text": btn.Text,
			}
			switch typed := btn.Type.(type) {
			case *tg.InlineButtonTypeCallback:
				item["kind"] = "callback"
				item["data"] = base64.StdEncoding.EncodeToString(typed.Data)
				item["dataText"] = string(typed.Data)
				if typed.RequiresPassword {
					item["requiresPassword"] = true
				}
			case *tg.InlineButtonTypeURL:
				item["kind"] = "url"
				item["url"] = typed.URL
			default:
				item["kind"] = "other"
			}
			out = append(out, item)
		}
	}
	return out
}

// helpToolSpamBotStatus 从 @SpamBot 的回复文本推断账号状态（启发式，仅作参考）。
func helpToolSpamBotStatus(text string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "no limits are currently applied"),
		strings.Contains(lower, "your account is now free"),
		strings.Contains(lower, "you're free as a bird"):
		return "free"
	case strings.Contains(lower, "appeal has been successfully submitted"),
		strings.Contains(lower, "supervisors will check"),
		strings.Contains(lower, "complaint has been registered"),
		strings.Contains(lower, "already submitted"):
		// 申诉已提交，等审核（不是解封，但也不是还有限制）
		return "appealed"
	case strings.Contains(lower, "your account was blocked"),
		strings.Contains(lower, "blocked for violations"),
		strings.Contains(lower, "violations of the telegram terms of service"),
		strings.Contains(lower, "your account was banned"):
		// 被封禁（比 limited 更严重）：SpamBot 原文形如
		// "Your account was blocked for violations of the Telegram Terms of Service
		//  based on user reports confirmed by our moderators."
		return "blocked"
	case strings.Contains(lower, "your account is now limited"),
		strings.Contains(lower, "your account was limited"),
		strings.Contains(lower, "your account was reported"),
		strings.Contains(lower, "i'm very sorry that you"):
		return "limited"
	}
	return "unknown"
}

// helpToolResolveSpamBot 解析 @SpamBot 为 InputPeerUser。
func helpToolResolveSpamBot(ctx context.Context, api *tg.Client) (*tg.InputPeerUser, *tg.User, error) {
	resolved, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: "spambot"})
	if err != nil {
		return nil, nil, err
	}
	for _, item := range resolved.Users {
		user, ok := item.(*tg.User)
		if !ok || user == nil {
			continue
		}
		if strings.EqualFold(user.Username, "spambot") {
			return &tg.InputPeerUser{UserID: user.ID, AccessHash: user.AccessHash}, user, nil
		}
	}
	return nil, nil, errors.New("@SpamBot not found")
}

// apiHelpToolSpamBotSend 给 @SpamBot 发消息（默认 /start），用于触发它返回账号状态。
func apiHelpToolSpamBotSend(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolSpamBotSendRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	peer, bot, err := helpToolResolveSpamBot(c.Request.Context(), entry.client.API())
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to resolve @SpamBot")
		return
	}

	text := strings.TrimSpace(request.Message)
	if text == "" {
		text = "/start"
	}
	sendOnce := func() (tg.UpdatesClass, error) {
		randomID, err := entry.client.RandInt64()
		if err != nil {
			return nil, err
		}
		return entry.client.API().MessagesSendMessage(c.Request.Context(), &tg.MessagesSendMessageRequest{
			Peer:     peer,
			Message:  text,
			RandomID: randomID,
		})
	}
	updates, err := sendOnce()
	if err != nil && tgerr.Is(err, "YOU_BLOCKED_USER") {
		// 账号把 @SpamBot 拉黑过：先 contacts.unblock 解除屏蔽再重发一次，
		// 不需要新增 HTTP 接口。
		if _, unblockErr := entry.client.API().ContactsUnblock(c.Request.Context(), &tg.ContactsUnblockRequest{
			ID: peer,
		}); unblockErr == nil {
			updates, err = sendOnce()
		}
	}
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to send message to @SpamBot")
		return
	}

	response := gin.H{
		"status":      "success",
		"code":        http.StatusOK,
		"session":     request.Session,
		"botId":       bot.ID,
		"botUsername": bot.Username,
		"text":        text,
		"sent":        true,
	}
	// 尽量从 updates 里取 message id，取不到也不影响发送结果
	if list, ok := updates.(*tg.Updates); ok {
		for _, item := range list.Updates {
			switch value := item.(type) {
			case *tg.UpdateMessageID:
				response["messageId"] = value.ID
			case *tg.UpdateNewMessage:
				if message, ok := value.Message.(*tg.Message); ok {
					response["messageId"] = message.ID
				}
			}
		}
	}
	c.JSON(http.StatusOK, response)
}

// apiHelpToolSpamBotMessages 读取与 @SpamBot 的最近消息。
func apiHelpToolSpamBotMessages(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolSpamBotMessagesRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	limit := request.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	peer, bot, err := helpToolResolveSpamBot(c.Request.Context(), entry.client.API())
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to resolve @SpamBot")
		return
	}

	history, err := entry.client.API().MessagesGetHistory(c.Request.Context(), &tg.MessagesGetHistoryRequest{
		Peer:     peer,
		Limit:    limit,
		OffsetID: request.OffsetID,
	})
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to get @SpamBot history")
		return
	}

	var raw []tg.MessageClass
	switch value := history.(type) {
	case *tg.MessagesMessages:
		raw = value.Messages
	case *tg.MessagesMessagesSlice:
		raw = value.Messages
	case *tg.MessagesChannelMessages:
		raw = value.Messages
	}

	// history 按新到旧返回，第一条 incoming 就是最新的 bot 回复
	messages := make([]gin.H, 0, len(raw))
	latest := ""
	latestSet := false
	for _, item := range raw {
		message, ok := item.(*tg.Message)
		if !ok || message == nil {
			continue
		}
		entry := gin.H{
			"id":   message.ID,
			"date": message.Date,
			"out":  message.Out,
			"text": message.Message,
		}
		// bot 回复常带 inline 键盘（申诉按钮就在这里面）
		if buttons := helpToolInlineButtons(message.ReplyMarkup); len(buttons) > 0 {
			entry["buttons"] = buttons
		}
		// 正文/实体里的链接（人机验证的 telegram.org/captcha 就在这里）
		if urls := helpToolMessageURLs(message); len(urls) > 0 {
			entry["urls"] = urls
		}
		messages = append(messages, entry)
		if !message.Out && !latestSet && message.Message != "" {
			latest = message.Message
			latestSet = true
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"code":        http.StatusOK,
		"session":     request.Session,
		"botId":       bot.ID,
		"botUsername": bot.Username,
		"count":       len(messages),
		"latestText":  latest,
		"spamStatus":  helpToolSpamBotStatus(latest),
		"messages":    messages,
	})
}

// apiHelpToolSpamBotCallback 点击 @SpamBot 消息上的 inline 按钮。
//
// 申诉（"This account is innocent"）就是这种按钮：它是 callback query，
// 不是发文本，所以必须走 messages.getBotCallbackAnswer。
func apiHelpToolSpamBotCallback(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolSpamBotCallbackRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.MsgID <= 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "msgId is required")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	var data []byte
	switch {
	case strings.TrimSpace(request.DataText) != "":
		data = []byte(request.DataText)
	case strings.TrimSpace(request.Data) != "":
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(request.Data))
		if err != nil {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, "data is not valid base64")
			return
		}
		data = decoded
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "data or dataText is required")
		return
	}

	peer, _, err := helpToolResolveSpamBot(c.Request.Context(), entry.client.API())
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to resolve @SpamBot")
		return
	}

	req := &tg.MessagesGetBotCallbackAnswerRequest{
		Peer:  peer,
		MsgID: request.MsgID,
	}
	req.SetData(data)

	answer, err := entry.client.API().MessagesGetBotCallbackAnswer(c.Request.Context(), req)
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to send bot callback")
		return
	}

	response := gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"msgId":   request.MsgID,
	}
	if answer != nil {
		response["answer"] = answer.Message
		response["alert"] = answer.Alert
		if answer.HasURL && answer.URL != "" {
			response["url"] = answer.URL
		}
	}
	c.JSON(http.StatusOK, response)
}

func apiHelpToolSwitchProxy(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolSwitchProxyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	current, present := helpToolNetworks.Load(request.Session)
	if !present {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusConflict,
			"session": request.Session,
			"message": "session has no switchable network; recreate the session",
		})
		return
	}

	next, err := helpToolBuildNetwork(request.Proxy)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}

	previous := current.Proxy()
	// 原地更新：client 的 Dial 闭包捕获的是同一个对象，替换 map 里的指针不会生效。
	current.ApplyFrom(next)
	// 换出口等于给一次新的重连窗口
	helpToolResetConnState(request.Session)

	state, available := helpToolConnStatus(request.Session)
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

	// 探测新出口：ping 会走当前（可能是刚断掉的）连接；失败不代表切换失败，
	// 客户端会在后台用新出口重连。
	pingCtx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	if pingErr := entry.client.Ping(pingCtx); pingErr != nil {
		response["pingOk"] = false
		response["pingError"] = pingErr.Error()
	} else {
		response["pingOk"] = true
		// 新出口已通，直接把状态收回到 ready（旧连接没断时不会再发 ready 事件）
		helpToolMarkConnReady(request.Session)
		response["state"], response["available"] = helpToolConnStatus(request.Session)
	}
	c.JSON(http.StatusOK, response)
}

func apiHelpToolCloseClient(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	sessionID := c.Query("session")
	if sessionID == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	if helpToolCloseDesktopQRSession(c, sessionID, "desktop client closed") {
		return
	}

	helpToolSessionMu.Lock()
	if _, loginActive := helpToolLoginActive[sessionID]; loginActive {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session login is in progress")
		return
	}
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is already closing")
		return
	}
	entry, ok := helpToolClients[sessionID]
	if !ok {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "telegram session not found")
		return
	}
	delete(helpToolClients, sessionID)
	helpToolClosing[sessionID] = struct{}{}
	helpToolSessionMu.Unlock()

	entry.cancel()
	err := entry.client.Close()
	entry.activeOps.Wait()
	helpToolNetworks.Delete(sessionID)
	helpToolConnStates.Delete(sessionID)

	helpToolSessionMu.Lock()
	delete(helpToolClosing, sessionID)
	helpToolSessionMu.Unlock()
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram client close failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionID,
		"phone":   entry.getPhone(),
		"message": "telegram client closed",
	})
}

// apiHelpToolLogoutPost 登出当前会话（auth.logOut），auth key 随即在 Telegram 侧失效。
//
// 与 /client/close 的区别：close 只断开本地客户端，服务端授权仍在；logout 会真正注销这条授权，
// 该账号的「已登录设备」列表里也会消失。登出成功后客户端从内存摘除并关闭。
// auth.loggedOut 可能带 future_auth_token（用于后续登录），原样透出。
// 注意：即使 logout 请求本身失败（如网络/FLOOD_WAIT），本地客户端也会被摘除关闭，需要重新登录。
func apiHelpToolLogoutPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolLogoutRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	sessionID := strings.TrimSpace(request.Session)
	if sessionID == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}

	helpToolSessionMu.Lock()
	if _, loginActive := helpToolLoginActive[sessionID]; loginActive {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session login is in progress")
		return
	}
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is already closing")
		return
	}
	entry, ok := helpToolClients[sessionID]
	if !ok {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "telegram session not found")
		return
	}
	delete(helpToolClients, sessionID)
	helpToolClosing[sessionID] = struct{}{}
	helpToolSessionMu.Unlock()

	loggedOut, logoutErr := entry.client.API().AuthLogOut(c.Request.Context())

	entry.cancel()
	closeErr := entry.client.Close()
	entry.activeOps.Wait()

	helpToolSessionMu.Lock()
	delete(helpToolClosing, sessionID)
	helpToolSessionMu.Unlock()

	if logoutErr != nil {
		writeHelpToolAuthKeyLoginError(c, logoutErr)
		return
	}
	if closeErr != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram client close failed")
		return
	}

	payload := gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"session":   sessionID,
		"phone":     entry.getPhone(),
		"loggedOut": loggedOut != nil,
	}
	if loggedOut != nil {
		if token := helpToolFutureAuthTokenBase64(loggedOut.FutureAuthToken); token != "" {
			payload["futureAuthToken"] = token
		}
	}
	c.JSON(http.StatusOK, payload)
}

// apiHelpToolGetPhoneDC 根据手机号推断该号码归属的 Telegram DC。
//
// 纯本地映射（国家码表），不联网、不建客户端，可用于登录前决定 dc 参数。
func apiHelpToolGetPhoneDC(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	phone := strings.TrimSpace(c.Query("phone"))
	if phone == "" {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"phone":   phone,
			"message": "phone is required",
		})
		return
	}
	dc := helpToolGetDCByPhone(phone)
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

// helpToolPhoneTypeName 把 libphonenumber 的数字枚举转成可读名称。
func helpToolPhoneTypeName(kind phonenumbers.PhoneNumberType) string {
	switch kind {
	case phonenumbers.FIXED_LINE:
		return "FIXED_LINE"
	case phonenumbers.MOBILE:
		return "MOBILE"
	case phonenumbers.FIXED_LINE_OR_MOBILE:
		return "FIXED_LINE_OR_MOBILE"
	case phonenumbers.TOLL_FREE:
		return "TOLL_FREE"
	case phonenumbers.PREMIUM_RATE:
		return "PREMIUM_RATE"
	case phonenumbers.SHARED_COST:
		return "SHARED_COST"
	case phonenumbers.VOIP:
		return "VOIP"
	case phonenumbers.PERSONAL_NUMBER:
		return "PERSONAL_NUMBER"
	case phonenumbers.PAGER:
		return "PAGER"
	case phonenumbers.UAN:
		return "UAN"
	case phonenumbers.VOICEMAIL:
		return "VOICEMAIL"
	default:
		return "UNKNOWN"
	}
}

// apiHelpToolGetPhoneType 基于 libphonenumber 返回号码类型与归属信息。
func apiHelpToolGetPhoneType(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	phone := strings.TrimSpace(c.Query("phone"))
	if phone == "" {
		c.JSON(http.StatusOK, gin.H{
			"status": "error", "code": http.StatusBadRequest,
			"phone": phone, "message": "phone is required",
		})
		return
	}

	number, err := phonenumbers.Parse(phone, "")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"status": "error", "code": http.StatusBadRequest,
			"phone": phone, "message": err.Error(),
		})
		return
	}

	valid := phonenumbers.IsValidNumber(number)
	kind := phonenumbers.GetNumberType(number)
	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"code":          http.StatusOK,
		"phone":         phone,
		"valid":         valid,
		"possible":      phonenumbers.IsPossibleNumber(number),
		"type":          helpToolPhoneTypeName(kind),
		"countryCode":   number.GetCountryCode(),
		"region":        phonenumbers.GetRegionCodeForNumber(number),
		"e164":          phonenumbers.Format(number, phonenumbers.E164),
		"national":      phonenumbers.Format(number, phonenumbers.NATIONAL),
		"international": phonenumbers.Format(number, phonenumbers.INTERNATIONAL),
	})
}

func apiHelpToolListClients(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	helpToolSessionMu.Lock()
	clients := make([]gin.H, 0, len(helpToolClients))
	for sessionID, entry := range helpToolClients {
		if entry == nil {
			continue
		}
		stateName, available := helpToolConnStatus(sessionID)
		clients = append(clients, gin.H{
			"session":     sessionID,
			"platform":    entry.platform,
			"login_type":  entry.loginType,
			"phone":       entry.getPhone(),
			"sessionPath": entry.sessionPath,
			"proxy":       helpToolNetworkProxy(sessionID),
			"state":       stateName,
			"available":   available,
		})
	}
	helpToolSessionMu.Unlock()

	// map 遍历顺序随机，排序后再返回：否则调用方每轮询一次就拿一次不同顺序
	sort.Slice(clients, func(i, j int) bool {
		return lessHelpToolClient(clients[i], clients[j])
	})

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"count":   len(clients),
		"clients": clients,
	})
}

// lessHelpToolClient 按 手机号 → 平台 → session 排序，保证列表顺序稳定。
func lessHelpToolClient(a, b gin.H) bool {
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

func apiHelpToolGetSelf(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolSelfRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	user, err := entry.client.Self(c.Request.Context())
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram self request failed")
		return
	}
	if user == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"session":   request.Session,
		"userId":    user.ID,
		"phone":     user.Phone,
		"firstName": user.FirstName,
		"lastName":  user.LastName,
		"username":  user.Username,
		"user":      user,
	})
}

// helpToolNormalizePhone 规整成 contacts.resolvePhone 要求的 +<digits> 形式。
func helpToolNormalizePhone(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var digits strings.Builder
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() == 0 {
		return ""
	}
	return "+" + digits.String()
}

// apiHelpToolGetUserByPhone 通过手机号查 Telegram 用户（contacts.resolvePhone）。
func apiHelpToolGetUserByPhone(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolUserByPhoneRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	phone := helpToolNormalizePhone(request.Phone)
	if phone == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "phone is required")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	resolved, err := entry.client.API().ContactsResolvePhone(c.Request.Context(), phone)
	if err != nil {
		// 号码没注册时 Telegram 返回 PHONE_NOT_OCCUPIED
		if tgerr.Is(err, "PHONE_NOT_OCCUPIED") {
			c.JSON(http.StatusOK, gin.H{
				"status":  "success",
				"code":    http.StatusOK,
				"session": request.Session,
				"phone":   phone,
				"found":   false,
				"message": "phone is not registered on telegram",
			})
			return
		}
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram resolvePhone request failed")
		return
	}

	var userID int64
	if peer, ok := resolved.Peer.(*tg.PeerUser); ok {
		userID = peer.UserID
	}
	var user *tg.User
	for _, item := range resolved.Users {
		candidate, ok := item.(*tg.User)
		if !ok || candidate == nil {
			continue
		}
		if candidate.ID == userID || user == nil {
			user = candidate
			if candidate.ID == userID {
				break
			}
		}
	}
	if user == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"code":    http.StatusOK,
			"session": request.Session,
			"phone":   phone,
			"found":   false,
			"message": "no user returned by telegram",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"code":        http.StatusOK,
		"session":     request.Session,
		"phone":       phone,
		"found":       true,
		"userId":      user.ID,
		"firstName":   user.FirstName,
		"lastName":    user.LastName,
		"username":    user.Username,
		"phoneNumber": user.Phone,
		"bot":         user.Bot,
		"verified":    user.Verified,
		"premium":     user.Premium,
		"deleted":     user.Deleted,
		"user":        user,
	})
}

// apiHelpToolGetContacts 拉取账号的联系人列表（contacts.getContacts）。
//
// hash 传 0 表示全量；返回里的 hash 可用于下次增量校验。
var errHelpToolUnexpectedContacts = errors.New("unexpected contacts response")

// helpToolFetchContacts 拉取联系人列表；hash=0 表示全量。
func helpToolFetchContacts(ctx context.Context, api *tg.Client, hash int64) ([]gin.H, bool, error) {
	result, err := api.ContactsGetContacts(ctx, hash)
	if err != nil {
		return nil, false, err
	}
	switch value := result.(type) {
	case *tg.ContactsContactsNotModified:
		return []gin.H{}, true, nil
	case *tg.ContactsContacts:
		users := make(map[int64]*tg.User, len(value.Users))
		for _, item := range value.Users {
			if user, ok := item.(*tg.User); ok && user != nil {
				users[user.ID] = user
			}
		}
		list := make([]gin.H, 0, len(value.Contacts))
		for _, contact := range value.Contacts {
			row := gin.H{
				"userId": contact.UserID,
				"mutual": contact.Mutual,
			}
			if user, ok := users[contact.UserID]; ok {
				row["firstName"] = user.FirstName
				row["lastName"] = user.LastName
				row["username"] = user.Username
				row["phone"] = user.Phone
				row["bot"] = user.Bot
				row["deleted"] = user.Deleted
				row["verified"] = user.Verified
			}
			list = append(list, row)
		}
		return list, false, nil
	default:
		return nil, false, errHelpToolUnexpectedContacts
	}
}

func writeHelpToolContactsResponse(c *gin.Context, sessionID string, list []gin.H, notModified bool) {
	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"code":        http.StatusOK,
		"session":     sessionID,
		"notModified": notModified,
		"count":       len(list),
		"contacts":    list,
	})
}

func apiHelpToolGetContacts(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolContactsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	list, notModified, err := helpToolFetchContacts(c.Request.Context(), entry.client.API(), request.Hash)
	if err != nil {
		if errors.Is(err, errHelpToolUnexpectedContacts) {
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "unexpected contacts response")
			return
		}
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram contacts request failed")
		return
	}
	writeHelpToolContactsResponse(c, request.Session, list, notModified)
}

// apiHelpToolGetAllContacts 全量拉取联系人（等价于 /api/contacts 传 hash=0，响应结构相同）。
func apiHelpToolGetAllContacts(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolContactsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	list, notModified, err := helpToolFetchContacts(c.Request.Context(), entry.client.API(), 0)
	if err != nil {
		if errors.Is(err, errHelpToolUnexpectedContacts) {
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "unexpected contacts response")
			return
		}
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram contacts request failed")
		return
	}
	writeHelpToolContactsResponse(c, request.Session, list, notModified)
}

const (
	helpToolDialogsPageLimit = 100
	helpToolDialogsMaxPages  = 500
)

func helpToolDialogPeerKey(peer tg.PeerClass) (string, bool) {
	switch p := peer.(type) {
	case *tg.PeerUser:
		return fmt.Sprintf("user:%d", p.UserID), true
	case *tg.PeerChat:
		return fmt.Sprintf("chat:%d", p.ChatID), true
	case *tg.PeerChannel:
		return fmt.Sprintf("channel:%d", p.ChannelID), true
	}
	return "", false
}

func helpToolChatGroupRow(c *tg.Chat) gin.H {
	return gin.H{
		"id":                c.ID,
		"type":              "group",
		"title":             c.Title,
		"username":          "",
		"creator":           c.Creator,
		"left":              c.Left,
		"deactivated":       c.Deactivated,
		"verified":          false,
		"scam":              false,
		"fake":              false,
		"gigagroup":         false,
		"participantsCount": c.ParticipantsCount,
		"date":              c.Date,
	}
}

func helpToolChannelRow(ch *tg.Channel, kind string) gin.H {
	return gin.H{
		"id":                ch.ID,
		"type":              kind,
		"title":             ch.Title,
		"username":          ch.Username,
		"creator":           ch.Creator,
		"left":              ch.Left,
		"deactivated":       false,
		"verified":          ch.Verified,
		"scam":              ch.Scam,
		"fake":              ch.Fake,
		"gigagroup":         ch.Gigagroup,
		"participantsCount": ch.ParticipantsCount,
		"date":              ch.Date,
	}
}

func helpToolInputPeerForDialog(peer tg.PeerClass, chats map[int64]*tg.Chat, channels map[int64]*tg.Channel, users map[int64]*tg.User) tg.InputPeerClass {
	switch p := peer.(type) {
	case *tg.PeerUser:
		if u, ok := users[p.UserID]; ok && u != nil {
			return &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
		}
	case *tg.PeerChat:
		return &tg.InputPeerChat{ChatID: p.ChatID}
	case *tg.PeerChannel:
		if ch, ok := channels[p.ChannelID]; ok && ch != nil {
			return &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}
		}
	}
	return nil
}

// helpToolListDialogSets 分页拉取全部会话，按类型拆成群组（普通群 + 超级群）与频道（广播频道）。
func helpToolListDialogSets(ctx context.Context, api *tg.Client) (groups []gin.H, channels []gin.H, err error) {
	seen := make(map[string]struct{})
	offsetDate, offsetID := 0, 0
	var offsetPeer tg.InputPeerClass = &tg.InputPeerEmpty{}
	prevCursor := ""

	for page := 0; page < helpToolDialogsMaxPages; page++ {
		result, callErr := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			OffsetDate: offsetDate,
			OffsetID:   offsetID,
			OffsetPeer: offsetPeer,
			Limit:      helpToolDialogsPageLimit,
			Hash:       0,
		})
		if callErr != nil {
			return nil, nil, callErr
		}

		var (
			dialogs  []tg.DialogClass
			chats    []tg.ChatClass
			users    []tg.UserClass
			messages []tg.MessageClass
			full     bool
			total    = -1
		)
		switch v := result.(type) {
		case *tg.MessagesDialogs:
			dialogs, chats, users, messages = v.Dialogs, v.Chats, v.Users, v.Messages
			full = true
		case *tg.MessagesDialogsSlice:
			dialogs, chats, users, messages = v.Dialogs, v.Chats, v.Users, v.Messages
			total = v.Count
		case *tg.MessagesDialogsNotModified:
			return groups, channels, nil
		default:
			return nil, nil, fmt.Errorf("unexpected dialogs response %T", result)
		}
		if len(dialogs) == 0 {
			break
		}

		chatByID := make(map[int64]*tg.Chat)
		channelByID := make(map[int64]*tg.Channel)
		for _, item := range chats {
			switch c := item.(type) {
			case *tg.Chat:
				if c != nil {
					chatByID[c.ID] = c
				}
			case *tg.Channel:
				if c != nil {
					channelByID[c.ID] = c
				}
			}
		}
		userByID := make(map[int64]*tg.User)
		for _, item := range users {
			if u, ok := item.(*tg.User); ok && u != nil {
				userByID[u.ID] = u
			}
		}
		msgDate := make(map[int]int, len(messages))
		for _, item := range messages {
			if m, ok := item.(*tg.Message); ok && m != nil {
				msgDate[m.ID] = m.Date
			}
		}

		var lastDialog *tg.Dialog
		newCount := 0
		for _, item := range dialogs {
			d, ok := item.(*tg.Dialog)
			if !ok || d == nil {
				continue
			}
			lastDialog = d
			key, ok := helpToolDialogPeerKey(d.Peer)
			if !ok {
				continue
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			newCount++

			switch p := d.Peer.(type) {
			case *tg.PeerChat:
				if c, ok := chatByID[p.ChatID]; ok {
					groups = append(groups, helpToolChatGroupRow(c))
				}
			case *tg.PeerChannel:
				if ch, ok := channelByID[p.ChannelID]; ok {
					switch {
					case ch.Megagroup:
						groups = append(groups, helpToolChannelRow(ch, "supergroup"))
					case ch.Broadcast:
						channels = append(channels, helpToolChannelRow(ch, "channel"))
					}
				}
			}
		}

		if full || lastDialog == nil || newCount == 0 {
			break
		}
		if total > 0 && len(seen) >= total {
			break
		}

		nextDate := msgDate[lastDialog.TopMessage]
		nextID := lastDialog.TopMessage
		nextPeer := helpToolInputPeerForDialog(lastDialog.Peer, chatByID, channelByID, userByID)
		if nextPeer == nil {
			break
		}
		peerKey, _ := helpToolDialogPeerKey(lastDialog.Peer)
		cursor := fmt.Sprintf("%d|%d|%s", nextDate, nextID, peerKey)
		if cursor == prevCursor {
			break
		}
		prevCursor = cursor
		offsetDate, offsetID, offsetPeer = nextDate, nextID, nextPeer
	}
	return groups, channels, nil
}

func apiHelpToolGetDialogList(c *gin.Context, wantGroups bool) {
	c.Header("Cache-Control", "no-store")
	var request helpToolDialogsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	groups, channels, err := helpToolListDialogSets(c.Request.Context(), entry.client.API())
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram dialogs request failed")
		return
	}
	response := gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
	}
	if wantGroups {
		response["count"] = len(groups)
		response["groups"] = groups
	} else {
		response["count"] = len(channels)
		response["channels"] = channels
	}
	c.JSON(http.StatusOK, response)
}

// apiHelpToolGetGroups 获取全部群组（普通群 + 超级群）。
func apiHelpToolGetGroups(c *gin.Context) {
	apiHelpToolGetDialogList(c, true)
}

// apiHelpToolGetChannels 获取全部频道（广播频道）。
func apiHelpToolGetChannels(c *gin.Context) {
	apiHelpToolGetDialogList(c, false)
}

const (
	helpToolGroupMembersDefaultLimit = 200
	helpToolGroupMembersMaxLimit     = 200
)

var (
	errHelpToolGroupNotFound        = errors.New("group not found in dialogs")
	errHelpToolNotGroup             = errors.New("target is not a group")
	errHelpToolChatMembersForbidden = errors.New("group member list is not accessible")
	errHelpToolUnexpectedMembers    = errors.New("unexpected group members response")
	errHelpToolInvalidMembersFilter = errors.New("invalid group members filter")
)

// helpToolResolveGroupTarget 在会话列表中定位群组，返回普通群（Chat）或超级群（Channel）对象。
// 超级群需要 accessHash 才能调用 channels.getParticipants，而 accessHash 只存在于 dialogs 的 chats 里。
func helpToolResolveGroupTarget(ctx context.Context, api *tg.Client, groupID int64) (*tg.Chat, *tg.Channel, error) {
	if groupID == 0 {
		return nil, nil, errHelpToolGroupNotFound
	}
	seen := make(map[string]struct{})
	offsetDate, offsetID := 0, 0
	var offsetPeer tg.InputPeerClass = &tg.InputPeerEmpty{}
	prevCursor := ""

	for page := 0; page < helpToolDialogsMaxPages; page++ {
		result, err := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			OffsetDate: offsetDate,
			OffsetID:   offsetID,
			OffsetPeer: offsetPeer,
			Limit:      helpToolDialogsPageLimit,
			Hash:       0,
		})
		if err != nil {
			return nil, nil, err
		}

		var (
			dialogs  []tg.DialogClass
			chats    []tg.ChatClass
			users    []tg.UserClass
			messages []tg.MessageClass
			full     bool
			total    = -1
			lastDlg  *tg.Dialog
			newCount = 0
		)
		switch v := result.(type) {
		case *tg.MessagesDialogs:
			dialogs, chats, users, messages = v.Dialogs, v.Chats, v.Users, v.Messages
			full = true
		case *tg.MessagesDialogsSlice:
			dialogs, chats, users, messages = v.Dialogs, v.Chats, v.Users, v.Messages
			total = v.Count
		case *tg.MessagesDialogsNotModified:
			return nil, nil, errHelpToolGroupNotFound
		default:
			return nil, nil, fmt.Errorf("unexpected dialogs response %T", result)
		}
		if len(dialogs) == 0 {
			break
		}

		chatByID := make(map[int64]*tg.Chat)
		channelByID := make(map[int64]*tg.Channel)
		for _, item := range chats {
			switch c := item.(type) {
			case *tg.Chat:
				if c != nil {
					chatByID[c.ID] = c
				}
			case *tg.Channel:
				if c != nil {
					channelByID[c.ID] = c
				}
			}
		}
		userByID := make(map[int64]*tg.User)
		for _, item := range users {
			if u, ok := item.(*tg.User); ok && u != nil {
				userByID[u.ID] = u
			}
		}
		msgDate := make(map[int]int, len(messages))
		for _, item := range messages {
			if m, ok := item.(*tg.Message); ok && m != nil {
				msgDate[m.ID] = m.Date
			}
		}

		for _, item := range dialogs {
			d, ok := item.(*tg.Dialog)
			if !ok || d == nil {
				continue
			}
			lastDlg = d
			key, ok := helpToolDialogPeerKey(d.Peer)
			if !ok {
				continue
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			newCount++

			switch p := d.Peer.(type) {
			case *tg.PeerChat:
				if p.ChatID == groupID {
					if ch, ok := chatByID[p.ChatID]; ok {
						return ch, nil, nil
					}
					return nil, nil, errHelpToolGroupNotFound
				}
			case *tg.PeerChannel:
				if p.ChannelID == groupID {
					if ch, ok := channelByID[p.ChannelID]; ok {
						if ch.Megagroup {
							return nil, ch, nil
						}
						return nil, nil, errHelpToolNotGroup
					}
					return nil, nil, errHelpToolGroupNotFound
				}
			}
		}

		if full || lastDlg == nil || newCount == 0 {
			break
		}
		if total > 0 && len(seen) >= total {
			break
		}

		nextDate := msgDate[lastDlg.TopMessage]
		nextID := lastDlg.TopMessage
		nextPeer := helpToolInputPeerForDialog(lastDlg.Peer, chatByID, channelByID, userByID)
		if nextPeer == nil {
			break
		}
		peerKey, _ := helpToolDialogPeerKey(lastDlg.Peer)
		cursor := fmt.Sprintf("%d|%d|%s", nextDate, nextID, peerKey)
		if cursor == prevCursor {
			break
		}
		prevCursor = cursor
		offsetDate, offsetID, offsetPeer = nextDate, nextID, nextPeer
	}
	return nil, nil, errHelpToolGroupNotFound
}

func helpToolPeerUserID(peer tg.PeerClass) (int64, bool) {
	if p, ok := peer.(*tg.PeerUser); ok && p != nil {
		return p.UserID, true
	}
	return 0, false
}

func helpToolMemberUserFields(row gin.H, users map[int64]*tg.User, userID int64) {
	user, ok := users[userID]
	if !ok || user == nil {
		return
	}
	row["firstName"] = user.FirstName
	row["lastName"] = user.LastName
	row["username"] = user.Username
	row["phone"] = user.Phone
	row["bot"] = user.Bot
	row["deleted"] = user.Deleted
	row["verified"] = user.Verified
}

// helpToolChatMemberRow 映射普通群（ChatParticipant*）成员。
func helpToolChatMemberRow(participant tg.ChatParticipantClass, users map[int64]*tg.User) (gin.H, bool) {
	if participant == nil {
		return nil, false
	}
	userID := participant.GetUserID()
	if userID == 0 {
		return nil, false
	}
	row := gin.H{"userId": userID}
	if rank, ok := participant.GetRank(); ok && rank != "" {
		row["rank"] = rank
	}
	switch p := participant.(type) {
	case *tg.ChatParticipant:
		row["role"] = "member"
		if p.InviterID != 0 {
			row["inviterId"] = p.InviterID
		}
		if p.Date != 0 {
			row["joinedDate"] = p.Date
		}
	case *tg.ChatParticipantAdmin:
		row["role"] = "admin"
		if p.InviterID != 0 {
			row["inviterId"] = p.InviterID
		}
		if p.Date != 0 {
			row["joinedDate"] = p.Date
		}
	case *tg.ChatParticipantCreator:
		row["role"] = "owner"
	default:
		row["role"] = "member"
	}
	helpToolMemberUserFields(row, users, userID)
	return row, true
}

// helpToolChannelMemberRow 映射超级群/频道（ChannelParticipant*）成员。
func helpToolChannelMemberRow(participant tg.ChannelParticipantClass, users map[int64]*tg.User) (gin.H, bool) {
	if participant == nil {
		return nil, false
	}
	var (
		userID int64
		row    gin.H
	)
	rankFrom := func(v interface{ GetRank() (string, bool) }) {
		if rank, ok := v.GetRank(); ok && rank != "" {
			row["rank"] = rank
		}
	}
	switch p := participant.(type) {
	case *tg.ChannelParticipant:
		userID = p.UserID
		row = gin.H{"role": "member"}
		if p.Date != 0 {
			row["joinedDate"] = p.Date
		}
		rankFrom(p)
	case *tg.ChannelParticipantSelf:
		userID = p.UserID
		row = gin.H{"role": "member"}
		if p.InviterID != 0 {
			row["inviterId"] = p.InviterID
		}
		if p.Date != 0 {
			row["joinedDate"] = p.Date
		}
		if p.ViaRequest {
			row["viaRequest"] = true
		}
		rankFrom(p)
	case *tg.ChannelParticipantCreator:
		userID = p.UserID
		row = gin.H{"role": "owner"}
		rankFrom(p)
	case *tg.ChannelParticipantAdmin:
		userID = p.UserID
		row = gin.H{"role": "admin"}
		if inviterID, ok := p.GetInviterID(); ok && inviterID != 0 {
			row["inviterId"] = inviterID
		}
		if p.PromotedBy != 0 {
			row["promotedBy"] = p.PromotedBy
		}
		if p.Date != 0 {
			row["joinedDate"] = p.Date
		}
		if p.CanEdit {
			row["canEdit"] = true
		}
		if p.Self {
			row["self"] = true
		}
		rankFrom(p)
	case *tg.ChannelParticipantBanned:
		uid, ok := helpToolPeerUserID(p.Peer)
		if !ok {
			return nil, false
		}
		userID = uid
		role := "banned"
		if p.Left {
			role = "left"
		}
		row = gin.H{"role": role, "left": p.Left}
		if p.KickedBy != 0 {
			row["kickedBy"] = p.KickedBy
		}
		if p.Date != 0 {
			row["joinedDate"] = p.Date
		}
		rankFrom(p)
	case *tg.ChannelParticipantLeft:
		uid, ok := helpToolPeerUserID(p.Peer)
		if !ok {
			return nil, false
		}
		userID = uid
		row = gin.H{"role": "left", "left": true}
	default:
		return nil, false
	}
	if userID == 0 {
		return nil, false
	}
	row["userId"] = userID
	helpToolMemberUserFields(row, users, userID)
	return row, true
}

func helpToolChannelParticipantsFilter(filter, query string) (tg.ChannelParticipantsFilterClass, error) {
	switch filter {
	case "recent":
		return &tg.ChannelParticipantsRecent{}, nil
	case "admins":
		return &tg.ChannelParticipantsAdmins{}, nil
	case "bots":
		return &tg.ChannelParticipantsBots{}, nil
	case "search":
		if strings.TrimSpace(query) == "" {
			return nil, fmt.Errorf("%w: query is required when filter is search", errHelpToolInvalidMembersFilter)
		}
		return &tg.ChannelParticipantsSearch{Q: query}, nil
	case "contacts":
		return &tg.ChannelParticipantsContacts{Q: query}, nil
	case "banned":
		return &tg.ChannelParticipantsBanned{Q: query}, nil
	case "kicked":
		return &tg.ChannelParticipantsKicked{Q: query}, nil
	default:
		return nil, fmt.Errorf("%w: unsupported filter %q", errHelpToolInvalidMembersFilter, filter)
	}
}

func helpToolFilterChatMemberRows(rows []gin.H, filter, query string) ([]gin.H, error) {
	switch filter {
	case "recent":
		return rows, nil
	case "admins":
		filtered := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			role, _ := row["role"].(string)
			if role == "owner" || role == "admin" {
				filtered = append(filtered, row)
			}
		}
		return filtered, nil
	case "search":
		q := strings.ToLower(strings.TrimSpace(query))
		if q == "" {
			return nil, fmt.Errorf("%w: query is required when filter is search", errHelpToolInvalidMembersFilter)
		}
		filtered := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			firstName, _ := row["firstName"].(string)
			lastName, _ := row["lastName"].(string)
			username, _ := row["username"].(string)
			if strings.Contains(strings.ToLower(firstName), q) ||
				strings.Contains(strings.ToLower(lastName), q) ||
				strings.Contains(strings.ToLower(username), q) {
				filtered = append(filtered, row)
			}
		}
		return filtered, nil
	default:
		return nil, fmt.Errorf("%w: filter %q is only supported for supergroups", errHelpToolInvalidMembersFilter, filter)
	}
}

func helpToolSliceRows(rows []gin.H, offset, limit int) []gin.H {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(rows) {
		return []gin.H{}
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end]
}

func helpToolFetchGroupMembers(
	ctx context.Context, api *tg.Client, chat *tg.Chat, channel *tg.Channel,
	filter, query string, offset, limit int,
) (kind string, members []gin.H, count, total int, err error) {
	if chat != nil {
		kind = "group"
		full, callErr := api.MessagesGetFullChat(ctx, chat.ID)
		if callErr != nil {
			return kind, nil, 0, 0, callErr
		}
		if full == nil {
			return kind, nil, 0, 0, errHelpToolUnexpectedMembers
		}
		chatFull, ok := full.FullChat.(*tg.ChatFull)
		if !ok || chatFull == nil {
			return kind, nil, 0, 0, errHelpToolUnexpectedMembers
		}
		users := make(map[int64]*tg.User, len(full.Users))
		for _, item := range full.Users {
			if u, ok := item.(*tg.User); ok && u != nil {
				users[u.ID] = u
			}
		}
		participants, ok := chatFull.Participants.(*tg.ChatParticipants)
		if !ok {
			if _, forbidden := chatFull.Participants.(*tg.ChatParticipantsForbidden); forbidden {
				return kind, nil, 0, 0, errHelpToolChatMembersForbidden
			}
			return kind, nil, 0, 0, errHelpToolUnexpectedMembers
		}
		rows := make([]gin.H, 0, len(participants.Participants))
		for _, item := range participants.Participants {
			if row, ok := helpToolChatMemberRow(item, users); ok {
				rows = append(rows, row)
			}
		}
		rows, err = helpToolFilterChatMemberRows(rows, filter, query)
		if err != nil {
			return kind, nil, 0, 0, err
		}
		total = len(rows)
		members = helpToolSliceRows(rows, offset, limit)
		return kind, members, len(members), total, nil
	}

	kind = "supergroup"
	filterObj, err := helpToolChannelParticipantsFilter(filter, query)
	if err != nil {
		return kind, nil, 0, 0, err
	}
	result, callErr := api.ChannelsGetParticipants(ctx, &tg.ChannelsGetParticipantsRequest{
		Channel: &tg.InputChannel{ChannelID: channel.ID, AccessHash: channel.AccessHash},
		Filter:  filterObj,
		Offset:  offset,
		Limit:   limit,
		Hash:    0,
	})
	if callErr != nil {
		return kind, nil, 0, 0, callErr
	}
	value, ok := result.(*tg.ChannelsChannelParticipants)
	if !ok || value == nil {
		return kind, nil, 0, 0, errHelpToolUnexpectedMembers
	}
	users := make(map[int64]*tg.User, len(value.Users))
	for _, item := range value.Users {
		if u, ok := item.(*tg.User); ok && u != nil {
			users[u.ID] = u
		}
	}
	members = make([]gin.H, 0, len(value.Participants))
	for _, item := range value.Participants {
		if row, ok := helpToolChannelMemberRow(item, users); ok {
			members = append(members, row)
		}
	}
	return kind, members, len(members), value.Count, nil
}

// apiHelpToolGetGroupMembers 读取群成员：普通群走 messages.getFullChat，超级群走 channels.getParticipants（支持分页与过滤器）。
func apiHelpToolGetGroupMembers(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolGroupMembersRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.GroupID == 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session and groupId are required")
		return
	}
	filter := strings.ToLower(strings.TrimSpace(request.Filter))
	if filter == "" {
		filter = "recent"
	}
	offset := request.Offset
	if offset < 0 {
		offset = 0
	}
	limit := request.Limit
	if limit <= 0 {
		limit = helpToolGroupMembersDefaultLimit
	}
	if limit > helpToolGroupMembersMaxLimit {
		limit = helpToolGroupMembersMaxLimit
	}

	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	chat, channel, err := helpToolResolveGroupTarget(c.Request.Context(), entry.client.API(), request.GroupID)
	if err != nil {
		switch {
		case errors.Is(err, errHelpToolNotGroup):
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, "target is not a group")
		case errors.Is(err, errHelpToolGroupNotFound):
			helpToolAuthKeyLoginError(c, http.StatusNotFound, "group not found in dialogs")
		default:
			if writeHelpToolTelegramRPCError(c, err) {
				return
			}
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram dialogs request failed")
		}
		return
	}

	kind, members, count, total, err := helpToolFetchGroupMembers(
		c.Request.Context(), entry.client.API(), chat, channel, filter, request.Query, offset, limit,
	)
	if err != nil {
		switch {
		case errors.Is(err, errHelpToolChatMembersForbidden):
			helpToolAuthKeyLoginError(c, http.StatusForbidden, "group member list is not accessible")
		case errors.Is(err, errHelpToolUnexpectedMembers):
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "unexpected group members response")
		case errors.Is(err, errHelpToolInvalidMembersFilter):
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		default:
			if writeHelpToolTelegramRPCError(c, err) {
				return
			}
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram group members request failed")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"groupId": request.GroupID,
		"type":    kind,
		"filter":  filter,
		"offset":  offset,
		"limit":   limit,
		"count":   count,
		"total":   total,
		"members": members,
	})
}

// apiHelpToolExportClientMin exports a minimal JSON: dc, authkey, appid, apphash, phone.
func apiHelpToolExportClientMin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolClientTelethonExportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	if entry.storage == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "client has no session storage")
		return
	}
	loader := session.Loader{Storage: entry.storage}
	data, err := loader.Load(c.Request.Context())
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to load persisted session")
		return
	}
	appID, appHash, ok := helpToolLoginCredentials(entry.platform, entry.loginType)
	if !ok {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported client platform/login type")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"dc":      data.DC,
		"authkey": hex.EncodeToString(data.AuthKey),
		"appid":   appID,
		"apphash": appHash,
		"phone":   entry.getPhone(),
	})
}

// apiHelpToolExportClientTData generates a Telegram Desktop tdata folder from a
// logged-in desktop client.
func apiHelpToolExportClientTData(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolClientTDataExportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if entry.platform != helpToolPlatformDesktop {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "client platform must be desktop")
		return
	}
	if entry.storage == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "client has no session storage")
		return
	}
	loader := session.Loader{Storage: entry.storage}
	data, err := loader.Load(c.Request.Context())
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to load persisted session")
		return
	}
	user, err := entry.client.Self(c.Request.Context())
	if err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if user == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
		return
	}
	userID := uint64(user.ID)
	tdataPath := "tdata"
	var passcode []byte
	if request.Passcode != "" {
		passcode = []byte(request.Passcode)
	}
	keyDataFormat, err := helpToolTDataFormat(request.Format)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := tdesktop.CreateTDataWithFormat(tdataPath, data.DC, userID, data.AuthKey, passcode, keyDataFormat); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to generate tdata: %v", err))
		return
	}
	zipBytes, err := tdesktop.ExportTDataZipWithFormat(data.DC, userID, data.AuthKey, passcode, keyDataFormat)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to generate tdata zip: %v", err))
		return
	}
	absPath, _ := filepath.Abs(tdataPath)
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"session":   request.Session,
		"dc":        data.DC,
		"userId":    userID,
		"tdataPath": absPath,
		"format":    "zip",
		"size":      len(zipBytes),
		"zipBase64": base64.StdEncoding.EncodeToString(zipBytes),
		"zipHex":    hex.EncodeToString(zipBytes),
		"message":   "tdata exported successfully",
	})
}

func helpToolAcquireClientSession(c *gin.Context, sessionID string) (*helpToolClientSession, bool) {
	if sessionID == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return nil, false
	}
	helpToolSessionMu.Lock()
	if _, active := helpToolLoginActive[sessionID]; active {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session login is in progress")
		return nil, false
	}
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is closing")
		return nil, false
	}
	entry, ok := helpToolClients[sessionID]
	if !ok {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "telegram session not found")
		return nil, false
	}
	entry.activeOps.Add(1)
	helpToolSessionMu.Unlock()
	return entry, true
}

func apiHelpToolSetTwoFactorAuthPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolSetTwoFactorRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if request.NewPassword == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "newPassword is required")
		return
	}
	options := auth.UpdatePasswordOptions{Hint: request.Hint, Email: request.Email}
	if request.OldPassword != "" {
		options.Password = func(context.Context) (string, error) {
			return request.OldPassword, nil
		}
	}
	if err := entry.client.Auth().UpdatePassword(c.Request.Context(), request.NewPassword, options); err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"code":         http.StatusOK,
		"session":      request.Session,
		"emailApplied": request.Email != nil,
	})
}

func apiHelpToolCheckTwoFactorAuthPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolCheckTwoFactorRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if request.Password == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "password is required")
		return
	}
	authorization, err := entry.client.Auth().Password(c.Request.Context(), request.Password)
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if authorization == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty authorization")
		return
	}
	payload := gin.H{
		"status":                "success",
		"code":                  http.StatusOK,
		"session":               request.Session,
		"authorized":            true,
		"type":                  authorization.TypeName(),
		"setupPasswordRequired": authorization.SetupPasswordRequired,
	}
	if token := helpToolFutureAuthTokenBase64(authorization.FutureAuthToken); token != "" {
		payload["futureAuthToken"] = token
	}
	c.JSON(http.StatusOK, payload)
}

// apiHelpToolVerifyTwoFactorAuthPost 校验当前账号的 2FA 密码是否正确。
//
// 与 /security/2fa/check 的区别：check 走 auth.Password，会真的完成一次登录授权；
// 这里改用 account.getPasswordSettings，它只接受 SRP 证明、密码正确才返回设置，
// 密码错误返回 PASSWORD_HASH_INVALID，不会新建授权。结果用 correct 布尔量表达。
func apiHelpToolVerifyTwoFactorAuthPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolVerifyTwoFactorRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if request.Password == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "password is required")
		return
	}

	password, err := entry.client.API().AccountGetPassword(c.Request.Context())
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if password == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty password state")
		return
	}
	if !password.HasPassword || password.CurrentAlgo == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":      "success",
			"code":        http.StatusOK,
			"session":     request.Session,
			"hasPassword": false,
			"correct":     false,
			"message":     "two-factor password is not set",
		})
		return
	}

	hash, err := auth.PasswordHash(
		[]byte(request.Password),
		password.SRPID, password.SRPB, password.SecureRandom,
		password.CurrentAlgo,
	)
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}

	settings, err := entry.client.API().AccountGetPasswordSettings(c.Request.Context(), hash)
	if err != nil {
		if tgerr.Is(err, "PASSWORD_HASH_INVALID") {
			c.JSON(http.StatusOK, gin.H{
				"status":      "success",
				"code":        http.StatusOK,
				"session":     request.Session,
				"hasPassword": true,
				"correct":     false,
				"hint":        password.Hint,
			})
			return
		}
		writeHelpToolTwoFactorError(c, err)
		return
	}

	recoveryEmail := ""
	if settings != nil {
		recoveryEmail = settings.Email
	}
	c.JSON(http.StatusOK, gin.H{
		"status":           "success",
		"code":             http.StatusOK,
		"session":          request.Session,
		"hasPassword":      true,
		"correct":          true,
		"hint":             password.Hint,
		"hasRecoveryEmail": recoveryEmail != "",
	})
}

// apiHelpToolTwoFactorStatusPost 判断账号是否开启了 2FA。
//
// 只调用 account.getPassword 读账号的密码状态，不做 SRP 校验、不建授权，
// 因此不需要也不能传密码。hasPassword 同时要求下发了 SRP 参数（CurrentAlgo），
// 避免个别账号 has_password 置位但参数缺失时误判。
func apiHelpToolTwoFactorStatusPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTwoFactorStatusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	password, err := entry.client.API().AccountGetPassword(c.Request.Context())
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if password == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty password state")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":                  "success",
		"code":                    http.StatusOK,
		"session":                 request.Session,
		"hasPassword":             password.HasPassword && password.CurrentAlgo != nil,
		"hint":                    password.Hint,
		"hasRecovery":             password.HasRecovery,
		"hasSecureValues":         password.HasSecureValues,
		"emailUnconfirmedPattern": password.EmailUnconfirmedPattern,
		"pendingResetDate":        password.PendingResetDate,
	})
}

func apiHelpToolResetTwoFactorAuthPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolResetTwoFactorRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	result, err := entry.client.API().AccountResetPassword(c.Request.Context())
	if err != nil {
		writeHelpToolAccountResetError(c, err)
		return
	}
	writeHelpToolAccountResetResult(c, result)
}

// apiHelpToolCancelTwoFactorResetPost 取消一件等待中的 2FA 密码重置申请。
//
// 对应 account.declinePasswordReset：取消后 Telegram 侧 7 天倒计时消失，
// 官方客户端/网页的「将于某日重置密码」提示也不再展示，账号回到正常的 2FA 状态。
// 注意取消本身不带代价，但取消后再申请重置，可能进入 account.resetPasswordFailedWait
// 的冷静期（retry_date），所以不要反复申请-取消。
func apiHelpToolCancelTwoFactorResetPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolCancelTwoFactorResetRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	canceled, err := entry.client.API().AccountDeclinePasswordReset(c.Request.Context())
	if err != nil {
		writeHelpToolAccountResetError(c, err)
		return
	}
	message := "pending password reset canceled"
	if !canceled {
		message = "no pending password reset to cancel"
	}
	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"code":     http.StatusOK,
		"session":  request.Session,
		"canceled": canceled,
		"message":  message,
	})
}

// apiHelpToolTwoFactorRecoveryRequestPost 走「忘记密码」通道：请求把找回验证码发到
// 账号绑定的找回邮箱。前提是账号设置过找回邮箱（/security/2fa/status 的 hasRecovery），
// 否则 Telegram 返回 PASSWORD_RECOVERY_NA。
func apiHelpToolTwoFactorRecoveryRequestPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTwoFactorRecoveryRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	recovery, err := entry.client.Auth().RequestPasswordRecovery(c.Request.Context())
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if recovery == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty recovery info")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"code":         http.StatusOK,
		"session":      request.Session,
		"emailPattern": recovery.EmailPattern,
		"message":      "recovery code sent to the account recovery email",
	})
}

// apiHelpToolTwoFactorRecoveryCheckPost 只校验找回验证码是否有效，不清密码也不建授权。
func apiHelpToolTwoFactorRecoveryCheckPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTwoFactorRecoveryCheckRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if request.Code == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "code is required")
		return
	}

	valid, err := entry.client.Auth().CheckRecoveryPassword(c.Request.Context(), request.Code)
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"valid":   valid,
	})
}

// apiHelpToolTwoFactorRecoveryCompletePost 用找回验证码真正重置 2FA 密码。
// newPassword 留空表示直接清掉 2FA（账号变回无密码），传了则同时把密码改成它。
// 注意这一步是终态操作：验证码会作废，账号 2FA 状态立即改变。
func apiHelpToolTwoFactorRecoveryCompletePost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTwoFactorRecoveryCompleteRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if request.Code == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "code is required")
		return
	}

	authorization, err := entry.client.Auth().RecoverPassword(c.Request.Context(), auth.RecoverPasswordOptions{
		Code:        request.Code,
		NewPassword: request.NewPassword,
		Hint:        request.Hint,
		Email:       request.Email,
	})
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if authorization == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty authorization")
		return
	}
	payload := gin.H{
		"status":                "success",
		"code":                  http.StatusOK,
		"session":               request.Session,
		"reset_completed":       true,
		"hasPassword":           request.NewPassword != "",
		"type":                  authorization.TypeName(),
		"setupPasswordRequired": authorization.SetupPasswordRequired,
	}
	if token := helpToolFutureAuthTokenBase64(authorization.FutureAuthToken); token != "" {
		payload["futureAuthToken"] = token
	}
	c.JSON(http.StatusOK, payload)
}

// apiHelpToolTwoFactorRecoveryEmailPost 读取当前绑定的找回邮箱。
//
// 邮箱只存在密码记录的 account.passwordSettings 里，必须带密码做 SRP 证明才拿得到，
// 所以这里要求 password。新绑定的邮箱在验证前只会出现在 emailUnconfirmedPattern。
func apiHelpToolTwoFactorRecoveryEmailPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTwoFactorRecoveryEmailRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if request.Password == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "password is required")
		return
	}

	password, err := entry.client.API().AccountGetPassword(c.Request.Context())
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if password == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty password state")
		return
	}
	if !password.HasPassword || password.CurrentAlgo == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":      "success",
			"code":        http.StatusOK,
			"session":     request.Session,
			"hasPassword": false,
			"hasRecovery": false,
			"email":       "",
			"message":     "two-factor password is not set",
		})
		return
	}

	hash, err := auth.PasswordHash(
		[]byte(request.Password),
		password.SRPID, password.SRPB, password.SecureRandom,
		password.CurrentAlgo,
	)
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	settings, err := entry.client.API().AccountGetPasswordSettings(c.Request.Context(), hash)
	if err != nil {
		if tgerr.Is(err, "PASSWORD_HASH_INVALID") {
			helpToolAuthKeyLoginError(c, http.StatusUnauthorized, "invalid password")
			return
		}
		writeHelpToolTwoFactorError(c, err)
		return
	}

	email := ""
	if settings != nil {
		email = settings.Email
	}
	c.JSON(http.StatusOK, gin.H{
		"status":                  "success",
		"code":                    http.StatusOK,
		"session":                 request.Session,
		"hasPassword":             true,
		"hasRecovery":             email != "" || password.HasRecovery,
		"email":                   email,
		"emailUnconfirmedPattern": password.EmailUnconfirmedPattern,
	})
}

// apiHelpToolTwoFactorRecoveryConfirmPost 确认新绑定的找回邮箱（account.confirmPasswordEmail）。
//
// 绑定/更换找回邮箱后 Telegram 会往新邮箱发一封带验证码的信，验证该码后邮箱才算生效：
// 之后 emailUnconfirmedPattern 清空、hasRecovery 变 true、email 有值。
// Telegram 侧错误：CODE_INVALID（码不对）、EMAIL_HASH_EXPIRED（邮件过期，需重新绑定）。
func apiHelpToolTwoFactorRecoveryConfirmPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTwoFactorRecoveryConfirmRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if request.Code == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "code is required")
		return
	}

	confirmed, err := entry.client.API().AccountConfirmPasswordEmail(c.Request.Context(), request.Code)
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"session":   request.Session,
		"confirmed": confirmed,
	})
}

func apiHelpToolInitPasskeyRegistrationPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolInitPasskeyRegistrationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	options, err := entry.client.API().AccountInitPasskeyRegistration(c.Request.Context())

	if err != nil {
		writeHelpToolPasskeyError(c, err)
		return
	}
	var registrationOptions struct {
		PublicKey json.RawMessage `json:"publicKey"`
	}
	if options == nil ||
		json.Unmarshal([]byte(options.Options.Data), &registrationOptions) != nil ||
		len(registrationOptions.PublicKey) == 0 ||
		string(registrationOptions.PublicKey) == "null" {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned invalid passkey registration options")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"options": json.RawMessage(options.Options.Data),
	})
}

func apiHelpToolRegisterPasskeyPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolRegisterPasskeyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	credential := request.Credential
	if credential.ID == "" || credential.RawID == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "credential id and rawId are required")
		return
	}
	clientData, err := decodeHelpToolPasskeyBase64URL(credential.Response.ClientDataJSON)
	if err != nil || len(clientData) == 0 || !utf8.Valid(clientData) || !json.Valid(clientData) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "response.clientDataJSON must be base64url-encoded JSON")
		return
	}
	attestation, err := decodeHelpToolPasskeyBase64URL(credential.Response.AttestationObject)
	if err != nil || len(attestation) == 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "response.attestationObject must be non-empty base64url data")
		return
	}

	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	passkey, err := entry.client.API().AccountRegisterPasskey(c.Request.Context(), tg.InputPasskeyCredentialPublicKey{
		ID:    credential.ID,
		RawID: credential.RawID,
		Response: &tg.InputPasskeyResponseRegister{
			ClientData:      tg.DataJSON{Data: string(clientData)},
			AttestationData: attestation,
		},
	})
	if err != nil {
		writeHelpToolPasskeyError(c, err)
		return
	}
	if passkey == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty passkey")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"passkey": helpToolPasskeyToResponse(*passkey),
	})
}

func apiHelpToolGetPasskeysPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolGetPasskeysRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	result, err := entry.client.API().AccountGetPasskeys(c.Request.Context())
	if err != nil {
		writeHelpToolPasskeyError(c, err)
		return
	}
	if result == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty passkeys response")
		return
	}
	passkeys := make([]helpToolPasskeyResponse, 0, len(result.Passkeys))
	for _, passkey := range result.Passkeys {
		passkeys = append(passkeys, helpToolPasskeyToResponse(passkey))
	}
	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"code":     http.StatusOK,
		"session":  request.Session,
		"passkeys": passkeys,
	})
}

func apiHelpToolDeletePasskeyPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolDeletePasskeyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	if request.ID == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "id is required")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	deleted, err := entry.client.API().AccountDeletePasskey(c.Request.Context(), request.ID)
	if err != nil {
		writeHelpToolPasskeyError(c, err)
		return
	}
	if !deleted {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"session": request.Session,
			"id":      request.ID,
			"deleted": false,
			"message": "Telegram did not confirm passkey deletion",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"id":      request.ID,
		"deleted": true,
	})
}

func apiHelpToolPasskeyLoginInit(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolPasskeyLoginInitRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	switch request.Platform {
	case helpToolPlatformIOS, helpToolPlatformAndroid, helpToolPlatformDesktop:
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "platform must be ios, android or desktop")
		return
	}
	if request.AppVersion == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "appVersion is required")
		return
	}
	if request.Layer <= 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "layer is required")
		return
	}
	appID, appHash, ok := helpToolLoginCredentials(request.Platform, helpToolLoginTypePasskey)
	if !ok {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported platform")
		return
	}
	device, err := helpToolPasskeyDeviceConfig(request)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}

	sessionID := strings.TrimSpace(request.Session)
	if sessionID == "" {
		randomBytes := make([]byte, 12)
		if _, err := rand.Read(randomBytes); err != nil {
			helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to generate session")
			return
		}
		sessionID = "passkey-" + hex.EncodeToString(randomBytes)
	}

	dc := request.DC
	if dc == 0 {
		dc = 2
	}

	storage := &session.StorageMemory{}
	options := telegram.Options{
		DC:             dc,
		Layer:          request.Layer,
		Device:         device,
		SessionStorage: storage,
		DialTimeout:    30 * time.Second,
		MaxRetries:     1,
	}
	network, netErr := helpToolBuildNetwork(request.Proxy)
	if netErr != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, netErr.Error())
		return
	}
	options.Resolver = network.Resolver()
	helpToolNetworks.Store(request.Session, network)

	connState := helpToolRegisterConnState(request.Session)
	options.OnConnectionState = connState.Update
	options.ReconnectionBackoff = helpToolReconnectionBackoff
	client := telegram.NewClient(appID, appHash, options)
	lifetime, cancel := context.WithCancel(context.Background())
	published := false
	defer func() {
		if !published {
			cancel()
			if err := client.Close(); err != nil {
				log.Print("failed to close passkey login client")
			}
		}
	}()

	startup, cancelStartup := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancelStartup()
	if err := client.Start(startup, telegram.WithLifetime(lifetime)); err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	passkeyOptions, err := client.API().AuthInitPasskeyLogin(startup, &tg.AuthInitPasskeyLoginRequest{
		APIID:   appID,
		APIHash: appHash,
	})
	if err != nil {
		writeHelpToolPasskeyError(c, err)
		return
	}
	if passkeyOptions == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned empty passkey login options")
		return
	}

	entry := &helpToolPasskeyLoginSession{
		id:         sessionID,
		client:     client,
		lifetime:   lifetime,
		cancel:     cancel,
		dc:         dc,
		platform:   request.Platform,
		appVersion: request.AppVersion,
		layer:      request.Layer,
		device:     device,
		storage:    storage,
	}
	helpToolSessionMu.Lock()
	if _, exists := helpToolPasskeyLogins[sessionID]; exists {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "passkey login session already exists")
		return
	}
	helpToolPasskeyLogins[sessionID] = entry
	helpToolSessionMu.Unlock()
	published = true

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": sessionID,
		"dc":      dc,
		"options": json.RawMessage(passkeyOptions.Options.Data),
	})
}

// helpToolCleanupPasskeyLogin removes an in-progress passkey login and closes its client.
// It must not be called while holding helpToolSessionMu.
func helpToolCleanupPasskeyLogin(sessionID string, entry *helpToolPasskeyLoginSession) {
	if entry == nil {
		return
	}
	helpToolSessionMu.Lock()
	if helpToolPasskeyLogins[sessionID] == entry {
		delete(helpToolPasskeyLogins, sessionID)
	}
	helpToolSessionMu.Unlock()
	entry.cancel()
	_ = entry.client.Close()
}

func apiHelpToolPasskeyLoginFinish(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolPasskeyLoginFinishRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	clientData, err := decodeHelpToolPasskeyBase64URL(request.Credential.Response.ClientDataJSON)
	if err != nil || len(clientData) == 0 || !utf8.Valid(clientData) || !json.Valid(clientData) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "response.clientDataJSON must be base64url-encoded JSON")
		return
	}
	authenticatorData, err := decodeHelpToolPasskeyBase64URL(request.Credential.Response.AuthenticatorData)
	if err != nil || len(authenticatorData) == 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "response.authenticatorData must be non-empty base64url data")
		return
	}
	signature, err := decodeHelpToolPasskeyBase64URL(request.Credential.Response.Signature)
	if err != nil || len(signature) == 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "response.signature must be non-empty base64url data")
		return
	}

	helpToolSessionMu.Lock()
	entry, ok := helpToolPasskeyLogins[request.Session]
	if ok {
		entry.activeOps.Add(1)
	}
	helpToolSessionMu.Unlock()
	if !ok || entry == nil {
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "passkey login session not found")
		return
	}
	defer entry.activeOps.Done()

	finishRequest := &tg.AuthFinishPasskeyLoginRequest{
		Credential: tg.InputPasskeyCredentialPublicKey{
			ID:    request.Credential.ID,
			RawID: request.Credential.RawID,
			Response: &tg.InputPasskeyResponseLogin{
				ClientData:        tg.DataJSON{Data: string(clientData)},
				AuthenticatorData: authenticatorData,
				Signature:         signature,
				UserHandle:        request.Credential.Response.UserHandle,
			},
		},
	}
	if request.FromDCID != 0 {
		finishRequest.SetFromDCID(request.FromDCID)
	}
	if request.FromAuthKeyID != 0 {
		finishRequest.SetFromAuthKeyID(request.FromAuthKeyID)
	}
	if _, err := entry.client.API().AuthFinishPasskeyLogin(c.Request.Context(), finishRequest); err != nil {
		if tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
			// Keep the login session alive: the caller still has to submit the
			// 2FA password via /api/auth/passkey/login/password.
			c.JSON(http.StatusOK, gin.H{
				"status":  "error",
				"code":    http.StatusUnauthorized,
				"type":    "password_required",
				"session": request.Session,
				"message": "2FA password is required; POST /api/auth/passkey/login/password",
			})
			return
		}
		helpToolCleanupPasskeyLogin(request.Session, entry)
		writeHelpToolPasskeyError(c, err)
		return
	}
	user, err := entry.client.Self(c.Request.Context())
	if err != nil {
		helpToolCleanupPasskeyLogin(request.Session, entry)
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if user == nil {
		helpToolCleanupPasskeyLogin(request.Session, entry)
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
		return
	}

	clientEntry := &helpToolClientSession{
		client:        entry.client,
		cancel:        entry.cancel,
		phone:         user.Phone,
		storage:       entry.storage,
		platform:      entry.platform,
		loginType:     helpToolLoginTypePasskey,
		device:        entry.device,
		appVersion:    entry.appVersion,
		systemVersion: entry.device.SystemVersion,
		authKeyID:     helpToolStorageAuthKeyID(entry.storage),
	}
	helpToolSessionMu.Lock()
	delete(helpToolPasskeyLogins, request.Session)
	helpToolClients[request.Session] = clientEntry
	helpToolSessionMu.Unlock()
	go func() {
		<-entry.client.Done()
		entry.cancel()
		helpToolSessionMu.Lock()
		if helpToolClients[request.Session] == clientEntry {
			delete(helpToolClients, request.Session)
		}
		helpToolSessionMu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status": "success", "code": http.StatusOK, "session": request.Session,
		"dc": entry.dc, "platform": entry.platform,
		"userId": user.ID, "phone": user.Phone,
		"firstName": user.FirstName, "lastName": user.LastName, "username": user.Username,
		"authorized": true,
	})
}

func apiHelpToolPasskeyLoginPassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolCheckTwoFactorRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Password == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "password is required")
		return
	}

	helpToolSessionMu.Lock()
	entry, ok := helpToolPasskeyLogins[request.Session]
	if ok {
		entry.activeOps.Add(1)
	}
	helpToolSessionMu.Unlock()
	if !ok || entry == nil {
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "passkey login session not found")
		return
	}
	defer entry.activeOps.Done()

	password, err := entry.client.API().AccountGetPassword(c.Request.Context())
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	hash, err := auth.PasswordHash([]byte(request.Password), password.SRPID, password.SRPB, password.SecureRandom, password.CurrentAlgo)
	if err != nil {
		writeHelpToolTwoFactorError(c, err)
		return
	}
	authorization, err := entry.client.API().AuthCheckPassword(c.Request.Context(), hash)
	if err != nil {
		helpToolCleanupPasskeyLogin(request.Session, entry)
		writeHelpToolTwoFactorError(c, err)
		return
	}
	if authorization == nil {
		helpToolCleanupPasskeyLogin(request.Session, entry)
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty authorization")
		return
	}
	futureAuthToken := ""
	if authorized, ok := authorization.(*tg.AuthAuthorization); ok && authorized != nil {
		futureAuthToken = helpToolFutureAuthTokenBase64(authorized.FutureAuthToken)
	}
	user, err := entry.client.Self(c.Request.Context())
	if err != nil {
		helpToolCleanupPasskeyLogin(request.Session, entry)
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if user == nil {
		helpToolCleanupPasskeyLogin(request.Session, entry)
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
		return
	}

	clientEntry := &helpToolClientSession{
		client:        entry.client,
		cancel:        entry.cancel,
		phone:         user.Phone,
		storage:       entry.storage,
		platform:      entry.platform,
		loginType:     helpToolLoginTypePasskey,
		device:        entry.device,
		appVersion:    entry.appVersion,
		systemVersion: entry.device.SystemVersion,
		authKeyID:     helpToolStorageAuthKeyID(entry.storage),
	}
	helpToolSessionMu.Lock()
	delete(helpToolPasskeyLogins, request.Session)
	helpToolClients[request.Session] = clientEntry
	helpToolSessionMu.Unlock()
	go func() {
		<-entry.client.Done()
		entry.cancel()
		helpToolSessionMu.Lock()
		if helpToolClients[request.Session] == clientEntry {
			delete(helpToolClients, request.Session)
		}
		helpToolSessionMu.Unlock()
	}()

	payload := gin.H{
		"status": "success", "code": http.StatusOK, "session": request.Session,
		"dc": entry.dc, "platform": entry.platform,
		"userId": user.ID, "phone": user.Phone,
		"firstName": user.FirstName, "lastName": user.LastName, "username": user.Username,
		"authorized": true,
	}
	if futureAuthToken != "" {
		payload["futureAuthToken"] = futureAuthToken
	}
	c.JSON(http.StatusOK, payload)
}

func apiHelpToolPasskeyLoginCancel(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolPasskeyLoginCancelRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	helpToolSessionMu.Lock()
	entry, ok := helpToolPasskeyLogins[request.Session]
	if ok {
		delete(helpToolPasskeyLogins, request.Session)
	}
	helpToolSessionMu.Unlock()
	if !ok || entry == nil {
		helpToolAuthKeyLoginError(c, http.StatusNotFound, "passkey login session not found")
		return
	}
	entry.activeOps.Wait()
	entry.cancel()
	_ = entry.client.Close()
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"message": "passkey login canceled",
	})
}

func helpToolPasskeyToResponse(passkey tg.Passkey) helpToolPasskeyResponse {
	response := helpToolPasskeyResponse{
		ID:   passkey.ID,
		Name: passkey.Name,
		Date: passkey.Date,
	}
	if passkey.Flags.Has(0) {
		response.SoftwareEmojiID = strconv.FormatInt(passkey.SoftwareEmojiID, 10)
	}
	if passkey.Flags.Has(1) {
		lastUsageDate := passkey.LastUsageDate
		response.LastUsageDate = &lastUsageDate
	}
	return response
}

func decodeHelpToolPasskeyBase64URL(value string) ([]byte, error) {
	if decoded, err := base64.RawURLEncoding.DecodeString(value); err == nil {
		return decoded, nil
	}
	return base64.URLEncoding.DecodeString(value)
}

func writeHelpToolPasskeyError(c *gin.Context, err error) {
	if writeHelpToolContextError(c, err) {
		return
	}
	if tgerr.Is(err, "FRESH_RESET_AUTHORISATION_FORBIDDEN") {
		helpToolAuthKeyLoginError(c, http.StatusNotAcceptable,
			"FRESH_RESET_AUTHORISATION_FORBIDDEN: this session is too new to set up a passkey; log in again later")
		return
	}
	switch {
	case writeHelpToolTelegramRPCError(c, err):
		return
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "Telegram passkey request failed")
	}
}

func writeHelpToolAccountResetResult(c *gin.Context, result tg.AccountResetPasswordResultClass) {
	switch reset := result.(type) {
	case *tg.AccountResetPasswordFailedWait:
		if reset == nil {
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty password reset result")
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":              "error",
			"code":                http.StatusTooManyRequests,
			"result":              "failed_wait",
			"now":                 time.Now().Unix(),
			"retry_date":          reset.RetryDate,
			"retry_after_seconds": helpToolResetWaitSeconds(reset.RetryDate),
			"message":             "a previous password reset was canceled; wait until retry_date before requesting another reset",
		})
	case *tg.AccountResetPasswordRequestedWait:
		if reset == nil {
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty password reset result")
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":                 "pending",
			"code":                   http.StatusAccepted,
			"result":                 "requested_wait",
			"now":                    time.Now().Unix(),
			"until_date":             reset.UntilDate,
			"wait_seconds":           helpToolResetWaitSeconds(reset.UntilDate),
			"password_reset_pending": true,
			"can_cancel":             true,
			"message":                "password reset was requested; wait until until_date before proceeding",
		})
	case *tg.AccountResetPasswordOk:
		if reset == nil {
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty password reset result")
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":          "success",
			"code":            http.StatusOK,
			"result":          "ok",
			"reset_completed": true,
			"message":         "Telegram reports that the 2FA password reset is complete",
		})
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an unsupported password reset result")
	}
}

func helpToolResetWaitSeconds(unixDate int) int64 {
	remaining := time.Until(time.Unix(int64(unixDate), 0))
	if remaining <= 0 {
		return 0
	}
	seconds := remaining / time.Second
	if remaining%time.Second != 0 {
		seconds++
	}
	return int64(seconds)
}

func writeHelpToolAccountResetError(c *gin.Context, err error) {
	if writeHelpToolContextError(c, err) {
		return
	}
	switch {
	case writeHelpToolTelegramRPCError(c, err):
		return
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "Telegram password reset request failed")
	}
}

func writeHelpToolTwoFactorError(c *gin.Context, err error) {
	if writeHelpToolContextError(c, err) {
		return
	}
	switch {
	case errors.Is(err, auth.ErrPasswordNotProvided):
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "oldPassword is required")
	case errors.Is(err, auth.ErrPasswordInvalid):
		helpToolAuthKeyLoginError(c, http.StatusUnauthorized, "invalid password")
	case writeHelpToolTelegramRPCError(c, err):
		return
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram 2FA request failed")
	}
}

func apiHelpToolGetAccountTTLPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolGetAccountTTLRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	ttl, err := entry.client.API().AccountGetAccountTTL(c.Request.Context())
	if err != nil {
		writeHelpToolAccountTTLError(c, err)
		return
	}
	if ttl == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty account TTL")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"days":    ttl.Days,
	})
}

func apiHelpToolSetAccountTTLPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolSetAccountTTLRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	if request.Days == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "days is required")
		return
	}
	if !helpToolValidAccountTTLDays(*request.Days) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "days must be a positive 32-bit integer")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	updated, err := entry.client.API().AccountSetAccountTTL(
		c.Request.Context(),
		tg.AccountDaysTTL{Days: int(*request.Days)},
	)
	if err != nil {
		writeHelpToolAccountTTLError(c, err)
		return
	}
	if !updated {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram did not accept the account TTL")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"days":    *request.Days,
	})
}

func helpToolValidAccountTTLDays(days int64) bool {
	const maxTLInt32 = 1<<31 - 1
	return days > 0 && days <= maxTLInt32
}

func writeHelpToolAccountTTLError(c *gin.Context, err error) {
	if writeHelpToolContextError(c, err) {
		return
	}
	switch {
	case writeHelpToolTelegramRPCError(c, err):
		return
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "Telegram account TTL request failed")
	}
}

func apiHelpToolGetAuthorizationsPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolGetAuthorizationsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	authorizations, err := entry.client.API().AccountGetAuthorizations(c.Request.Context())
	if err != nil {
		writeHelpToolAccountAuthorizationError(c, err)
		return
	}
	if authorizations == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty authorizations response")
		return
	}
	items := make([]helpToolAuthorizationResponse, 0, len(authorizations.Authorizations))
	for _, authorization := range authorizations.Authorizations {
		items = append(items, helpToolAuthorizationResponse{
			Hash:                      strconv.FormatInt(authorization.Hash, 10),
			Current:                   authorization.Current,
			OfficialApp:               authorization.OfficialApp,
			PasswordPending:           authorization.PasswordPending,
			EncryptedRequestsDisabled: authorization.EncryptedRequestsDisabled,
			CallRequestsDisabled:      authorization.CallRequestsDisabled,
			Unconfirmed:               authorization.Unconfirmed,
			DeviceModel:               authorization.DeviceModel,
			Platform:                  authorization.Platform,
			SystemVersion:             authorization.SystemVersion,
			APIID:                     authorization.APIID,
			AppName:                   authorization.AppName,
			AppVersion:                authorization.AppVersion,
			DateCreated:               authorization.DateCreated,
			DateActive:                authorization.DateActive,
			IP:                        authorization.IP,
			Country:                   authorization.Country,
			Region:                    authorization.Region,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"status":               "success",
		"code":                 http.StatusOK,
		"session":              request.Session,
		"authorizationTtlDays": authorizations.AuthorizationTTLDays,
		"authorizations":       items,
	})
}

func apiHelpToolResetAuthorizationPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolResetAuthorizationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	if request.Hash == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "hash is required as a decimal string")
		return
	}
	hash, err := strconv.ParseInt(request.Hash, 10, 64)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "hash must be a signed 64-bit decimal string")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	revoked, err := entry.client.API().AccountResetAuthorization(c.Request.Context(), hash)
	if err != nil {
		writeHelpToolAccountAuthorizationError(c, err)
		return
	}
	if !revoked {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"session": request.Session,
			"hash":    strconv.FormatInt(hash, 10),
			"revoked": false,
			"message": "Telegram did not confirm authorization revocation",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"hash":    strconv.FormatInt(hash, 10),
		"revoked": true,
	})
}

func apiHelpToolChangeAuthorizationSettingsPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolChangeAuthorizationSettingsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Session == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "session is required")
		return
	}
	if request.Hash == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "hash is required as a decimal string")
		return
	}
	hash, err := strconv.ParseInt(request.Hash, 10, 64)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "hash must be a signed 64-bit decimal string")
		return
	}
	if request.Confirmed == nil && request.EncryptedRequestsDisabled == nil && request.CallRequestsDisabled == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "at least one setting (confirmed, encryptedRequestsDisabled, callRequestsDisabled) is required")
		return
	}

	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	tlReq := &tg.AccountChangeAuthorizationSettingsRequest{
		Hash: hash,
	}
	if request.Confirmed != nil {
		tlReq.Confirmed = *request.Confirmed
		tlReq.Flags.Set(3)
	}
	if request.EncryptedRequestsDisabled != nil {
		tlReq.EncryptedRequestsDisabled = *request.EncryptedRequestsDisabled
		tlReq.Flags.Set(0)
	}
	if request.CallRequestsDisabled != nil {
		tlReq.CallRequestsDisabled = *request.CallRequestsDisabled
		tlReq.Flags.Set(1)
	}

	okResult, err := entry.client.API().AccountChangeAuthorizationSettings(c.Request.Context(), tlReq)
	if err != nil {
		writeHelpToolAccountAuthorizationError(c, err)
		return
	}
	if !okResult {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadGateway,
			"session": request.Session,
			"hash":    strconv.FormatInt(hash, 10),
			"updated": false,
			"message": "telegram did not confirm authorization settings change",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"code":    http.StatusOK,
		"session": request.Session,
		"hash":    strconv.FormatInt(hash, 10),
		"updated": true,
	})
}

func apiHelpToolExportTData(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTDataExportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.DC <= 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "dc must be a positive integer")
		return
	}
	if !helpToolIsProductionDC(request.DC) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported production dc")
		return
	}
	if request.AuthKey == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "authkey is required")
		return
	}

	rawKey, err := decodeHelpToolAuthKey(request.AuthKey)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}

	if request.UserID == 0 {
		var key crypto.Key
		copy(key[:], rawKey)
		keyID := key.ID()
		storage := &session.StorageMemory{}
		loader := session.Loader{Storage: storage}
		if err := loader.Save(c.Request.Context(), &session.Data{
			DC: request.DC, AuthKey: key[:], AuthKeyID: keyID[:],
		}); err != nil {
			helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to initialize session")
			return
		}
		appID, appHash, ok := helpToolLoginCredentials(helpToolPlatformDesktop, helpToolLoginTypeTData)
		if !ok {
			appID = helpToolDesktopAppID
			appHash = helpToolDesktopAppHash
		}
		options := telegram.Options{
			DC:             request.DC,
			Layer:          206,
			Device:         CreateDeviceTDesktopWindows("5.15.4", helpToolDefaultTzOffset),
			SessionStorage: storage,
			Resolver:       telegram.TDesktopResolver(),
			DialTimeout:    15 * time.Second,
			MaxRetries:     1,
		}
		network, netErr := helpToolBuildNetwork(request.Proxy)
		if netErr != nil {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, netErr.Error())
			return
		}
		// 这个客户端是一次性的（Start 后立即 Close），没有长期会话，不需要登记切换表。
		options.Resolver = network.Resolver()
		// 一次性客户端（Start 后立即 Close），不跟踪状态也不限制重连。
		client := telegram.NewClient(appID, appHash, options)
		startup, cancelStartup := context.WithTimeout(c.Request.Context(), 25*time.Second)
		defer cancelStartup()
		if err := client.Start(startup); err != nil {
			writeHelpToolAuthKeyLoginError(c, err)
			return
		}
		defer func() {
			_ = client.Close()
		}()
		user, err := client.Self(startup)
		if err != nil {
			writeHelpToolAuthKeyLoginError(c, err)
			return
		}
		if user == nil {
			helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
			return
		}
		request.UserID = uint64(user.ID)
	}

	tdataPath := strings.TrimSpace(request.TDataPath)
	if tdataPath == "" {
		tdataPath = "tdata"
	}
	var passcode []byte
	if request.Passcode != "" {
		passcode = []byte(request.Passcode)
	}
	keyDataFormat, err := helpToolTDataFormat(request.Format)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}

	if err := tdesktop.CreateTDataWithFormat(tdataPath, request.DC, request.UserID, rawKey, passcode, keyDataFormat); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to generate tdata: %v", err))
		return
	}

	zipBytes, err := tdesktop.ExportTDataZipWithFormat(request.DC, request.UserID, rawKey, passcode, keyDataFormat)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to generate tdata zip: %v", err))
		return
	}

	absPath, _ := filepath.Abs(tdataPath)
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"dc":        request.DC,
		"userId":    request.UserID,
		"tdataPath": absPath,
		"zipBase64": base64.StdEncoding.EncodeToString(zipBytes),
		"message":   "tdata exported successfully",
	})
}

// apiHelpToolExportTDataMulti merges multiple authkeys into one tdata and returns a zip.
func apiHelpToolExportTDataMulti(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTDataMultiExportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if len(request.Accounts) == 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "accounts is required")
		return
	}
	var passcode []byte
	if request.Passcode != "" {
		passcode = []byte(request.Passcode)
	}
	accounts := make([]tdesktop.Account, 0, len(request.Accounts))
	for i, item := range request.Accounts {
		if item.DC <= 0 {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, fmt.Sprintf("accounts[%d].dc is required", i))
			return
		}
		if item.UserID == 0 {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, fmt.Sprintf("accounts[%d].userId is required", i))
			return
		}
		rawKey, err := decodeHelpToolAuthKey(item.AuthKey)
		if err != nil {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, fmt.Sprintf("accounts[%d].authkey: %v", i, err))
			return
		}
		var key crypto.Key
		copy(key[:], rawKey)
		accounts = append(accounts, tdesktop.Account{
			IDx: uint32(i),
			Authorization: tdesktop.MTPAuthorization{
				UserID: item.UserID,
				MainDC: item.DC,
				Keys:   map[int]crypto.Key{item.DC: key},
			},
		})
	}
	keyDataFormat, err := helpToolTDataFormat(request.Format)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	files, err := tdesktop.GenerateTDataFilesWithFormat(passcode, accounts, keyDataFormat)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to generate tdata: %v", err))
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for relPath, content := range files {
		w, err := zw.Create("tdata/" + relPath)
		if err != nil {
			helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to create zip entry %s: %v", relPath, err))
			return
		}
		if _, err := w.Write(content); err != nil {
			helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to write zip entry %s: %v", relPath, err))
			return
		}
	}
	if err := zw.Close(); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, fmt.Sprintf("failed to close zip: %v", err))
		return
	}
	zipBytes := buf.Bytes()

	response := gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"count":     len(accounts),
		"format":    "zip",
		"size":      len(zipBytes),
		"zipBase64": base64.StdEncoding.EncodeToString(zipBytes),
		"zipHex":    hex.EncodeToString(zipBytes),
	}
	c.JSON(http.StatusOK, response)
}

func apiHelpToolGenerateTData(c *gin.Context) {
	apiHelpToolExportTData(c)
}

func decodeHelpToolAuthKey(encoded string) ([]byte, error) {
	encoded = strings.TrimSpace(encoded)
	if len(encoded) == 512 {
		decoded, err := hex.DecodeString(encoded)
		if err == nil && len(decoded) == 256 {
			return decoded, nil
		}
	}
	if len(encoded) == 344 || len(encoded) == 343 || strings.Contains(encoded, "+") || strings.Contains(encoded, "/") || strings.Contains(encoded, "=") {
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err == nil && len(decoded) == 256 {
			return decoded, nil
		}
		decodedURL, errURL := base64.URLEncoding.DecodeString(encoded)
		if errURL == nil && len(decodedURL) == 256 {
			return decodedURL, nil
		}
	}
	decoded, err := hex.DecodeString(encoded)
	if err == nil && len(decoded) == 256 {
		return decoded, nil
	}
	return nil, errors.New("authkey must be a 256-byte key encoded as hexadecimal or base64")
}

// apiHelpToolAcceptQRLoginPost approves a QR login token exported by another
// device (e.g. the tg://login URL shown by the Desktop QR flow above) using
// an already-authorized help-tool session, as if that session scanned the
// code. It never generates or auto-approves a token on its own.
func apiHelpToolAcceptQRLoginPost(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolAcceptQRLoginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.Token == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "token is required")
		return
	}
	token, err := parseHelpToolQRToken(request.Token)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "token must be a tg://login URL or a base64url login token")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()

	authorization, err := entry.client.QR().Accept(c.Request.Context(), token)
	if err != nil {
		writeHelpToolAccountAuthorizationError(c, err)
		return
	}
	if authorization == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty authorization")
		return
	}
	_, err = entry.client.API().AccountChangeAuthorizationSettings(c.Request.Context(), &tg.AccountChangeAuthorizationSettingsRequest{Confirmed: true, Hash: authorization.Hash})

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"code":        http.StatusOK,
		"session":     request.Session,
		"accepted":    true,
		"hash":        strconv.FormatInt(authorization.Hash, 10),
		"deviceModel": authorization.DeviceModel,
		"platform":    authorization.Platform,
		"appName":     authorization.AppName,
		"appVersion":  authorization.AppVersion,
		"dateCreated": authorization.DateCreated,
	})
}

// parseHelpToolQRToken accepts either a full tg://login?token=... URL (as
// produced by Token.URL, including the Desktop QR flow above) or a bare
// base64url-encoded login token, and never logs the decoded bytes.
func parseHelpToolQRToken(raw string) (qrlogin.Token, error) {
	if strings.HasPrefix(raw, "tg://") {
		return qrlogin.ParseTokenURL(raw)
	}
	decoded, err := base64.URLEncoding.DecodeString(raw)
	if err != nil || len(decoded) == 0 {
		return qrlogin.Token{}, errors.New("invalid login token")
	}
	return qrlogin.NewToken(decoded, 0), nil
}

func writeHelpToolAccountAuthorizationError(c *gin.Context, err error) {
	if writeHelpToolContextError(c, err) {
		return
	}
	switch {
	case writeHelpToolTelegramRPCError(c, err):
		return
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "Telegram authorization request failed")
	}
}

// 网络出口与连接状态机的实现由两个服务共用，放在 internal/tgcommon。
// 这里保留原有函数名，服务代码与测试无需改变调用方式。

type helpToolNetwork = tgcommon.Network

// helpToolNetworks 保存 session -> 网络对象，供切换出口时查找。
var helpToolNetworks tgcommon.NetworkRegistry

func helpToolBuildNetwork(proxyURL string) (*helpToolNetwork, error) {
	return tgcommon.BuildNetwork(proxyURL)
}

func helpToolNetworkProxy(sessionID string) string {
	return helpToolNetworks.Proxy(sessionID)
}

type helpToolConnState = tgcommon.ConnState

var helpToolConnStates tgcommon.ConnRegistry

func helpToolReconnectionBackoff() backoff.BackOff {
	return tgcommon.ReconnectionBackoff()
}

func helpToolRegisterConnState(sessionID string) *helpToolConnState {
	return helpToolConnStates.Register(sessionID)
}

func helpToolMarkConnReady(sessionID string) {
	helpToolConnStates.MarkReady(sessionID)
}

func helpToolResetConnState(sessionID string) {
	helpToolConnStates.Reset(sessionID)
}

func helpToolConnStatus(sessionID string) (string, bool) {
	return helpToolConnStates.Status(sessionID)
}

func helpToolAuthKeyLoginError(c *gin.Context, code int, message string) {
	c.JSON(http.StatusOK, gin.H{"status": "error", "code": code, "message": message})
}

func writeHelpToolAuthKeyLoginError(c *gin.Context, err error) {
	if writeHelpToolContextError(c, err) {
		return
	}
	// 401 类错误统一成一句话，但把具体 RPC 类型带上：
	// AUTH_KEY_UNREGISTERED / SESSION_REVOKED / USER_DEACTIVATED_BAN 对判断账号状态意义完全不同
	if rpcErr, ok := tgerr.As(err); ok && rpcErr.Type != "" {
		helpToolAuthKeyLoginError(c, http.StatusUnauthorized,
			fmt.Sprintf("authkey is not authorized (%s)", rpcErr.Type))
		return
	}
	switch {
	case auth.IsUnauthorized(err), telegram.IsAuthLost(err):
		helpToolAuthKeyLoginError(c, http.StatusUnauthorized, "authkey is not authorized")
	case writeHelpToolTelegramRPCError(c, err):
		return
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "Telegram authorization failed")
	}
}

// writeHelpToolContextError converts context deadline/canceled errors to a
// stable response so raw "context deadline exceeded" does not leak.
func writeHelpToolContextError(c *gin.Context, err error) bool {
	return tgcommon.WriteContextError(c, err, "")
}

// helpToolAccountBlockedKind 识别封号/冻结类 RPC 错误。
//
// 这些错误说明会话本身可能仍然有效，但账号已被 Telegram 停用：
//   - USER_DEACTIVATED_BAN：账号被封禁（banned）
//   - USER_DEACTIVATED：账号被注销/停用（deleted / deactivated），不是封禁
//   - FROZEN_METHOD_INVALID：账号处于冻结（frozen）状态，禁止调用该方法
//   - PHONE_NUMBER_BANNED：号码被封禁
func helpToolAccountBlockedKind(err error) (kind, message string, ok bool) {
	switch {
	case tgerr.Is(err, "USER_DEACTIVATED_BAN"):
		return "account_banned", "telegram account is banned", true
	case tgerr.Is(err, "USER_DEACTIVATED"):
		return "account_deleted", "telegram account is deleted or deactivated", true
	case tgerr.Is(err, "FROZEN_METHOD_INVALID", "FROZEN_ACCOUNT"):
		return "account_frozen", "telegram account is frozen; this method is not available", true
	case tgerr.Is(err, "PHONE_NUMBER_BANNED"):
		return "phone_banned", "telegram phone number is banned", true
	}
	return "", "", false
}

func writeHelpToolTelegramRPCError(c *gin.Context, err error) bool {
	if writeHelpToolContextError(c, err) {
		return true
	}
	if kind, message, blocked := helpToolAccountBlockedKind(err); blocked {
		response := gin.H{
			"status":  "error",
			"code":    http.StatusForbidden,
			"type":    kind,
			"blocked": true,
			"message": message,
		}
		if rpcErr, ok := tgerr.As(err); ok && rpcErr != nil {
			response["rpc_type"] = rpcErr.Type
		}
		c.JSON(http.StatusOK, response)
		return true
	}
	if telegram.IsAuthLost(err) || auth.IsUnauthorized(err) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusUnauthorized,
			"type":    "authorization_lost",
			"message": "telegram authorization was revoked or expired; log in again",
		})
		return true
	}
	return tgcommon.WriteTelegramRPCError(c, err, "")
}

func helpToolReadTData(tdataPath string, passcodes []string) (string, []tdesktop.Account, error) {
	tdataPath = strings.TrimSpace(tdataPath)
	if tdataPath == "" {
		tdataPath = "tdata"
	}
	fi, err := os.Stat(tdataPath)
	if err != nil {
		return "", nil, fmt.Errorf("tdata directory not found: %w", err)
	}
	if !fi.IsDir() {
		return "", nil, errors.New("tdataPath must be a directory")
	}

	readDir := tdataPath
	if subDir := filepath.Join(tdataPath, "tdata"); subDir != tdataPath {
		if sfi, sErr := os.Stat(subDir); sErr == nil && sfi.IsDir() {
			if _, kErr := os.Stat(filepath.Join(subDir, "key_datas")); kErr == nil {
				readDir = subDir
			} else if _, kErr := os.Stat(filepath.Join(subDir, "key_data")); kErr == nil {
				readDir = subDir
			}
		}
	}

	if len(passcodes) == 0 {
		passcodes = []string{""}
	}
	read := func(dir string) ([]tdesktop.Account, error) {
		var lastErr error
		for _, passcode := range passcodes {
			accounts, err := tdesktop.Read(dir, []byte(passcode))
			if err == nil {
				return accounts, nil
			}
			lastErr = err
			if errors.Is(err, tdesktop.ErrNoAccounts) {
				return nil, err
			}
		}
		return nil, lastErr
	}

	accounts, err := read(readDir)
	if err != nil && readDir == tdataPath {
		subDir := filepath.Join(tdataPath, "tdata")
		if sfi, sErr := os.Stat(subDir); sErr == nil && sfi.IsDir() {
			if retryAccounts, retryErr := read(subDir); retryErr == nil {
				accounts = retryAccounts
				err = nil
				readDir = subDir
			}
		}
	}
	if err != nil {
		if errors.Is(err, tdesktop.ErrNoAccounts) {
			return readDir, nil, errors.New("no accounts found in tdata")
		}
		if strings.Contains(err.Error(), "msg_key mismatch") {
			return "", nil, errors.New("tdata passcode is incorrect or required")
		}
		return "", nil, fmt.Errorf("failed to read tdata: %w", err)
	}
	if len(accounts) == 0 {
		return readDir, nil, errors.New("no accounts found in tdata")
	}
	return readDir, accounts, nil
}

func apiHelpToolTDataAccounts(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTDataAccountsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	tdataPath := strings.TrimSpace(request.TDataPath)
	if tdataPath == "" {
		tdataPath = strings.TrimSpace(request.Path)
	}
	readDir, accounts, err := helpToolReadTData(tdataPath, request.Passcode)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	items := make([]gin.H, 0, len(accounts))
	for _, account := range accounts {
		item := gin.H{
			"idx":    account.IDx,
			"userId": account.Authorization.UserID,
			"dc":     account.Authorization.MainDC,
		}
		if data, dataErr := session.TDesktopSession(account); dataErr == nil {
			item["authkey"] = hex.EncodeToString(data.AuthKey)
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"code":      http.StatusOK,
		"tdataPath": readDir,
		"count":     len(accounts),
		"accounts":  items,
	})
}

func apiHelpToolLoginTDataAuthKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTDataAuthKeyLoginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.DC <= 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "dc is required")
		return
	}
	layer := request.Layer
	if layer <= 0 {
		// layer 省略时默认用当前 schema 层（tg.Layer，目前 233），旧默认 206 偏低。
		layer = tg.Layer
	}
	appVersion := strings.TrimSpace(request.AppVersion)
	if appVersion == "" {
		appVersion = "5.15.4"
	}
	appID, appHash, ok := helpToolLoginCredentials(helpToolPlatformDesktop, helpToolLoginTypeTData)
	if !ok {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "unsupported login credentials")
		return
	}
	device := CreateDeviceTDesktopWindows(appVersion, helpToolTzOffset(request.TzOffset))
	helpToolLoginWithAuthKey(c, request.Session, request.Proxy, request.AuthKey, request.DC,
		layer, appID, appHash, device, request.Phone, helpToolPlatformDesktop, helpToolLoginTypeTData)
}

// apiHelpToolLoginMinAuthKey logs in from the minimal export JSON plus device fields.
func apiHelpToolLoginMinAuthKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolMinAuthKeyLoginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if request.DC <= 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "dc is required")
		return
	}
	if request.AppID <= 0 || request.AppHash == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "appid and apphash are required")
		return
	}
	if request.AppVersion == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "appVersion is required")
		return
	}
	platform, ok := helpToolPlatformForAppID(request.AppID)
	if !ok {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported appid")
		return
	}
	layer := request.Layer
	if layer <= 0 {
		layer = 206
	}
	device, err := helpToolDeviceConfig(platform, request.AppVersion, request.DeviceModel,
		request.SystemVersion, request.DeviceToken, request.SystemLangCode, request.LangCode,
		helpToolTzOffset(request.TzOffset))
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	helpToolLoginWithAuthKey(c, request.Session, request.Proxy, request.AuthKey, request.DC,
		layer, request.AppID, request.AppHash, device, request.Phone, platform, helpToolLoginTypeAuthKey)
}

func apiHelpToolLoginTData(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTDataLoginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}

	tdataPath := strings.TrimSpace(request.TDataPath)
	if tdataPath == "" {
		tdataPath = strings.TrimSpace(request.Path)
	}
	_, accounts, err := helpToolReadTData(tdataPath, []string{request.Passcode})
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}

	targetAccount := accounts[0]
	if request.AccountIDx != nil {
		found := false
		for _, acc := range accounts {
			if acc.IDx == *request.AccountIDx {
				targetAccount = acc
				found = true
				break
			}
		}
		if !found {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, fmt.Sprintf("account with index %d not found in tdata", *request.AccountIDx))
			return
		}
	}

	sessData, err := session.TDesktopSession(targetAccount)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, fmt.Sprintf("failed to parse tdata session: %v", err))
		return
	}
	if !helpToolIsProductionDC(sessData.DC) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, fmt.Sprintf("unsupported production dc %d in tdata", sessData.DC))
		return
	}

	sessionID := strings.TrimSpace(request.Session)
	if sessionID == "" {
		randomBytes := make([]byte, 12)
		if _, err := rand.Read(randomBytes); err != nil {
			helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to generate session")
			return
		}
		sessionID = "desktop-tdata-" + hex.EncodeToString(randomBytes)
	}

	helpToolSessionMu.Lock()
	_, loginActive := helpToolLoginActive[sessionID]
	_, closing := helpToolClosing[sessionID]
	_, clientExists := helpToolClients[sessionID]
	_, qrSessionExists := helpToolDesktopQRs[sessionID]
	if loginActive || closing || clientExists || qrSessionExists {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session login already in progress")
		return
	}
	helpToolLoginActive[sessionID] = struct{}{}
	helpToolSessionMu.Unlock()
	defer func() {
		helpToolSessionMu.Lock()
		delete(helpToolLoginActive, sessionID)
		helpToolSessionMu.Unlock()
	}()

	var storage session.Storage
	sessionPath := strings.TrimSpace(request.SessionPath)
	if sessionPath != "" {
		validPath, valErr := validateHelpToolDesktopQRSessionPath(sessionPath)
		if valErr != nil {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, valErr.Error())
			return
		}
		sessionPath = validPath
		storage = &session.FileStorage{Path: sessionPath}
	} else {
		storage = &session.StorageMemory{}
	}
	loader := session.Loader{Storage: storage}
	if err := loader.Save(c.Request.Context(), sessData); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to initialize session storage")
		return
	}

	appVersion := strings.TrimSpace(request.AppVersion)
	if appVersion == "" {
		appVersion = "5.15.4"
	}
	layer := request.Layer
	if layer <= 0 {
		layer = 206
	}

	appID := request.AppID
	appHash := request.AppHash
	if appID == 0 || appHash == "" {
		var ok bool
		appID, appHash, ok = helpToolLoginCredentials(helpToolPlatformDesktop, helpToolLoginTypeTData)
		if !ok {
			appID = helpToolDesktopAppID
			appHash = helpToolDesktopAppHash
		}
	}

	device := CreateDeviceTDesktopWindows(appVersion, helpToolTzOffset(request.TzOffset))
	options := telegram.Options{
		DC:             sessData.DC,
		Layer:          layer,
		Device:         device,
		SessionStorage: storage,
		Resolver:       telegram.TDesktopResolver(),
		DialTimeout:    30 * time.Second,
		MaxRetries:     1,
	}
	network, netErr := helpToolBuildNetwork(request.Proxy)
	if netErr != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, netErr.Error())
		return
	}
	options.Resolver = network.Resolver()
	helpToolNetworks.Store(request.Session, network)

	connState := helpToolRegisterConnState(request.Session)
	options.OnConnectionState = connState.Update
	options.ReconnectionBackoff = helpToolReconnectionBackoff
	client := telegram.NewClient(appID, appHash, options)
	lifetime, cancelLifetime := context.WithCancel(context.Background())
	published := false
	defer func() {
		if !published {
			cancelLifetime()
			if err := client.Close(); err != nil {
				log.Print("failed to close help-tool tdata client")
			}
		}
	}()

	startup, cancelStartup := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancelStartup()
	if err := client.Start(startup, telegram.WithLifetime(lifetime)); err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	user, err := client.Self(startup)
	if err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if user == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
		return
	}
	data, err := loader.Load(startup)
	if err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if data.DC != sessData.DC || subtle.ConstantTimeCompare(data.AuthKey, sessData.AuthKey) != 1 {
		helpToolAuthKeyLoginError(c, http.StatusUnauthorized, "tdata authkey was not retained by Telegram")
		return
	}
	if err := startup.Err(); err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}

	entry := &helpToolClientSession{
		client:        client,
		cancel:        cancelLifetime,
		phone:         user.Phone,
		sessionPath:   sessionPath,
		storage:       storage,
		platform:      helpToolPlatformDesktop,
		loginType:     helpToolLoginTypeTData,
		device:        device,
		appVersion:    appVersion,
		systemVersion: device.SystemVersion,
		authKeyID:     hex.EncodeToString(sessData.AuthKeyID),
	}
	helpToolSessionMu.Lock()
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session is closing")
		return
	}
	helpToolClients[sessionID] = entry
	delete(helpToolLoginActive, sessionID)
	published = true
	helpToolSessionMu.Unlock()

	go func() {
		<-client.Done()
		cancelLifetime()
		helpToolSessionMu.Lock()
		if helpToolClients[sessionID] == entry {
			delete(helpToolClients, sessionID)
		}
		helpToolSessionMu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"code":       http.StatusOK,
		"session":    sessionID,
		"dc":         sessData.DC,
		"userId":     user.ID,
		"phone":      user.Phone,
		"firstName":  user.FirstName,
		"lastName":   user.LastName,
		"username":   user.Username,
		"authorized": true,
	})
}

// helpToolApplyDeviceOverrides 用调用方传入的值覆盖平台默认设备信息。
// 空字符串表示保持平台默认，不会把已有字段清空。
func helpToolApplyDeviceOverrides(device telegram.DeviceConfig, deviceModel, systemVersion, systemLangCode, langCode string) telegram.DeviceConfig {
	if v := strings.TrimSpace(deviceModel); v != "" {
		device.DeviceModel = v
	}
	if v := strings.TrimSpace(systemVersion); v != "" {
		device.SystemVersion = v
	}
	if v := strings.TrimSpace(systemLangCode); v != "" {
		device.SystemLangCode = v
	}
	if v := strings.TrimSpace(langCode); v != "" {
		device.LangCode = v
	}
	return device
}

// helpToolResolvePlatform 根据 AppID / AppHash 反查平台（ios / android / desktop）。
// 只传入其中一个时按已提供的那一项匹配；两者都为空返回 false。
func helpToolResolvePlatform(appID int, appHash string) (string, bool) {
	appHash = strings.TrimSpace(appHash)
	if appID == 0 && appHash == "" {
		return "", false
	}
	for _, platform := range []string{helpToolPlatformIOS, helpToolPlatformAndroid, helpToolPlatformDesktop} {
		id, hash, ok := helpToolLoginCredentials(platform, helpToolLoginTypeTelethon)
		if !ok {
			continue
		}
		if appID != 0 && appID != id {
			continue
		}
		if appHash != "" && !strings.EqualFold(appHash, hash) {
			continue
		}
		return platform, true
	}
	return "", false
}

func apiHelpToolResolvePlatform(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolPlatformResolveRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	platform, ok := helpToolResolvePlatform(request.AppID, request.AppHash)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"status":  "error",
			"code":    http.StatusBadRequest,
			"message": "unknown appId/appHash",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"code":     http.StatusOK,
		"platform": platform,
	})
}

func apiHelpToolLoginTelethon(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request helpToolTelethonLoginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	switch request.Platform {
	case helpToolPlatformIOS, helpToolPlatformAndroid, helpToolPlatformDesktop:
	default:
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "platform must be ios, android or desktop")
		return
	}
	if request.AppVersion == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "appVersion is required")
		return
	}
	if request.Layer <= 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "layer is required")
		return
	}
	if request.SessionBase64 == "" && request.SessionString == "" {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "sessionBase64 or sessionString is required")
		return
	}

	var data *session.Data
	var err error
	if request.SessionBase64 != "" {
		raw, decodeErr := base64.StdEncoding.DecodeString(request.SessionBase64)
		if decodeErr != nil {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, "sessionBase64 must be valid standard Base64")
			return
		}
		data, err = telethonsession.ReadSQLiteBytes(raw)
	} else {
		data, err = session.TelethonSession(request.SessionString)
	}
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	if !helpToolIsProductionDC(data.DC) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, fmt.Sprintf("unsupported production dc %d", data.DC))
		return
	}

	appID, appHash := request.AppID, request.AppHash
	if appID == 0 || appHash == "" {
		var ok bool
		appID, appHash, ok = helpToolLoginCredentials(request.Platform, helpToolLoginTypeTelethon)
		if !ok {
			helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported platform")
			return
		}
	}
	device := helpToolTelethonDeviceConfig(request.Platform, request.AppVersion, helpToolTzOffset(request.TzOffset))
	deviceModel := request.DeviceModel
	if strings.TrimSpace(deviceModel) == "" {
		deviceModel = request.Device
	}
	device = helpToolApplyDeviceOverrides(device, deviceModel, request.SystemVersion, request.SystemLangCode, request.LangCode)

	sessionID := strings.TrimSpace(request.Session)
	if sessionID == "" {
		randomBytes := make([]byte, 12)
		if _, err := rand.Read(randomBytes); err != nil {
			helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to generate session")
			return
		}
		sessionID = "telethon-" + hex.EncodeToString(randomBytes)
	}
	authKeyID := hex.EncodeToString(data.AuthKeyID)

	helpToolSessionMu.Lock()
	_, loginActive := helpToolLoginActive[sessionID]
	_, closing := helpToolClosing[sessionID]
	_, clientExists := helpToolClients[sessionID]
	_, qrSessionExists := helpToolDesktopQRs[sessionID]
	if loginActive {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session login is already in progress")
		return
	}
	if closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram client is closing")
		return
	}
	if clientExists || qrSessionExists {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session already exists; close it first")
		return
	}
	for existingID, existing := range helpToolClients {
		if existing != nil && existing.authKeyID == authKeyID {
			helpToolSessionMu.Unlock()
			helpToolAuthKeyLoginError(c, http.StatusConflict, fmt.Sprintf("this Telethon authkey is already logged in as session %q", existingID))
			return
		}
	}
	helpToolLoginActive[sessionID] = struct{}{}
	helpToolSessionMu.Unlock()
	defer func() {
		helpToolSessionMu.Lock()
		delete(helpToolLoginActive, sessionID)
		helpToolSessionMu.Unlock()
	}()

	storage := &session.StorageMemory{}
	sessionPath := ""
	loader := session.Loader{Storage: storage}
	if err := loader.Save(c.Request.Context(), data); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to initialize session storage")
		return
	}

	options := telegram.Options{
		DC:             data.DC,
		Layer:          request.Layer,
		Device:         device,
		SessionStorage: storage,
		DialTimeout:    30 * time.Second,
		MaxRetries:     1,
	}
	network, netErr := helpToolBuildNetwork(request.Proxy)
	if netErr != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, netErr.Error())
		return
	}
	options.Resolver = network.Resolver()
	helpToolNetworks.Store(request.Session, network)

	connState := helpToolRegisterConnState(request.Session)
	options.OnConnectionState = connState.Update
	options.ReconnectionBackoff = helpToolReconnectionBackoff
	client := telegram.NewClient(appID, appHash, options)
	lifetime, cancelLifetime := context.WithCancel(context.Background())
	published := false
	defer func() {
		if !published {
			cancelLifetime()
			if err := client.Close(); err != nil {
				log.Print("failed to close help-tool telethon client")
			}
		}
	}()

	startup, cancelStartup := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancelStartup()
	if err := client.Start(startup, telegram.WithLifetime(lifetime)); err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	user, err := client.Self(startup)
	if err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if user == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram returned an empty user")
		return
	}
	loaded, err := loader.Load(startup)
	if err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}
	if loaded.DC != data.DC || subtle.ConstantTimeCompare(loaded.AuthKey, data.AuthKey) != 1 {
		helpToolAuthKeyLoginError(c, http.StatusUnauthorized, "telethon authkey was not retained by Telegram")
		return
	}
	if err := startup.Err(); err != nil {
		writeHelpToolAuthKeyLoginError(c, err)
		return
	}

	phone := request.Phone
	if phone == "" {
		phone = user.Phone
	}
	entry := &helpToolClientSession{
		client:        client,
		cancel:        cancelLifetime,
		phone:         phone,
		sessionPath:   sessionPath,
		storage:       storage,
		platform:      request.Platform,
		loginType:     helpToolLoginTypeTelethon,
		device:        device,
		appVersion:    request.AppVersion,
		systemVersion: device.SystemVersion,
		authKeyID:     authKeyID,
	}
	helpToolSessionMu.Lock()
	if _, closing := helpToolClosing[sessionID]; closing {
		helpToolSessionMu.Unlock()
		helpToolAuthKeyLoginError(c, http.StatusConflict, "telegram session is closing")
		return
	}
	helpToolClients[sessionID] = entry
	delete(helpToolLoginActive, sessionID)
	published = true
	helpToolSessionMu.Unlock()
	go func() {
		<-client.Done()
		cancelLifetime()
		helpToolSessionMu.Lock()
		if helpToolClients[sessionID] == entry {
			delete(helpToolClients, sessionID)
		}
		helpToolSessionMu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status": "success", "code": http.StatusOK, "session": sessionID,
		"dc": data.DC, "platform": request.Platform,
		"userId": user.ID, "phone": phone,
		"firstName": user.FirstName, "lastName": user.LastName, "username": user.Username,
		"authorized": true,
	})
}

func apiHelpToolExportTelethonSession(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	var request helpToolTelethonExportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := telethonsession.ValidateTemplatePath(request.TemplatePath); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, err.Error())
		return
	}
	if len(request.AuthKey) != hex.EncodedLen(len(crypto.Key{})) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "authkey must be a 256-byte hexadecimal key")
		return
	}
	decoded, err := hex.DecodeString(request.AuthKey)
	if err != nil || len(decoded) != len(crypto.Key{}) {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "authkey must be a 256-byte hexadecimal key")
		return
	}
	var key crypto.Key
	copy(key[:], decoded)
	if key.Zero() {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "authkey must not be all zeroes")
		return
	}
	if request.DC <= 0 {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "dc is required")
		return
	}

	host, port, err := telethonsession.Address(&session.Data{DC: request.DC})
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "unsupported production dc")
		return
	}
	sessionBytes, err := telethonsession.Export(
		c.Request.Context(), request.DC, host, port, key[:],
	)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to export Telethon session")
		return
	}
	jsonBytes, err := telethonsession.ExportJSON(request.TemplatePath, key[:])
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to export Telethon session")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"code":          http.StatusOK,
		"sessionBase64": base64.StdEncoding.EncodeToString(sessionBytes),
		"jsonBase64":    base64.StdEncoding.EncodeToString(jsonBytes),
	})
}

func apiHelpToolExportTelethonFromClient(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	var request helpToolClientTelethonExportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if entry.storage == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "client has no session storage")
		return
	}
	loader := session.Loader{Storage: entry.storage}
	data, err := loader.Load(c.Request.Context())
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to load persisted session")
		return
	}
	host, port, err := telethonsession.Address(data)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, err.Error())
		return
	}
	sessionBytes, err := telethonsession.Export(
		c.Request.Context(), data.DC, host, port, data.AuthKey,
	)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to export Telethon session")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"code":          http.StatusOK,
		"session":       request.Session,
		"sessionBase64": base64.StdEncoding.EncodeToString(sessionBytes),
	})
}

func helpToolModuleInfo(entry *helpToolClientSession, user *tg.User, now int64) telethonsession.ModuleInfo {
	appID, appHash := helpToolDesktopAppID, helpToolDesktopAppHash
	if id, hash, ok := helpToolLoginCredentials(entry.platform, entry.loginType); ok {
		appID, appHash = id, hash
	}
	device := entry.device
	deviceModel := device.DeviceModel
	if deviceModel == "" {
		deviceModel = "Desktop"
	}
	langPack := device.LangPack
	if langPack == "" {
		langPack = "tdesktop"
	}
	langCode := device.LangCode
	if langCode == "" {
		langCode = "en"
	}
	systemLangCode := device.SystemLangCode
	if systemLangCode == "" {
		systemLangCode = "en-US"
	}
	tzOffset := 28800
	if value, ok := helpToolDeviceParam(device.Params, "tz_offset"); ok {
		if parsed, err := strconv.Atoi(value); err == nil {
			tzOffset = parsed
		}
	}
	perfCat := 0
	if value, ok := helpToolDeviceParam(device.Params, "perf_cat"); ok {
		if parsed, err := strconv.Atoi(value); err == nil {
			perfCat = parsed
		}
	}
	packageID, _ := helpToolDeviceParam(device.Params, "package_id")
	if packageID == "" {
		packageID, _ = helpToolDeviceParam(device.Params, "bundleId")
	}
	installer, _ := helpToolDeviceParam(device.Params, "installer")

	sdk := device.SystemVersion
	if entry.systemVersion != "" {
		sdk = entry.systemVersion
	}
	appVersion := device.AppVersion
	if entry.appVersion != "" {
		appVersion = entry.appVersion
	}

	info := telethonsession.ModuleInfo{
		SessionFile:    entry.getPhone(),
		Phone:          entry.getPhone(),
		AppID:          appID,
		AppHash:        appHash,
		SDK:            sdk,
		AppVersion:     appVersion,
		Device:         deviceModel,
		DeviceModel:    deviceModel,
		LangPack:       langPack,
		SystemLangPack: langPack,
		SystemLangCode: systemLangCode,
		LangCode:       langCode,
		TzOffset:       tzOffset,
		PerfCat:        perfCat,
		Avatar:         "img/default.png",
		PackageID:      packageID,
		Installer:      installer,
		RegisterTime:   now,
		LastCheckTime:  now,
	}
	if info.PackageID == "" {
		switch entry.platform {
		case helpToolPlatformIOS:
			info.PackageID = "ph.telegra.Telegraph"
		case helpToolPlatformAndroid:
			info.PackageID = "org.telegram.messenger"
		}
	}
	if info.Installer == "" {
		switch entry.platform {
		case helpToolPlatformIOS:
			info.Installer = "unknown"
		case helpToolPlatformAndroid:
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

func helpToolDeviceParam(value tg.JSONValueClass, key string) (string, bool) {
	obj, ok := value.(*tg.JSONObject)
	if !ok || obj == nil {
		return "", false
	}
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

func apiHelpToolExportTelethonClientJSON(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	var request helpToolClientTelethonExportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	entry, ok := helpToolAcquireClientSession(c, request.Session)
	if !ok {
		return
	}
	defer entry.activeOps.Done()
	if entry.storage == nil {
		helpToolAuthKeyLoginError(c, http.StatusBadRequest, "client has no session storage")
		return
	}
	loader := session.Loader{Storage: entry.storage}
	data, err := loader.Load(c.Request.Context())
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "failed to load persisted session")
		return
	}
	user, err := entry.client.Self(c.Request.Context())
	if err != nil {
		if writeHelpToolTelegramRPCError(c, err) {
			return
		}
		helpToolAuthKeyLoginError(c, http.StatusBadGateway, "telegram self request failed")
		return
	}
	info := helpToolModuleInfo(entry, user, time.Now().Unix())
	jsonBytes, err := telethonsession.BuildModuleJSON(info, data.AuthKey)
	if err != nil {
		helpToolAuthKeyLoginError(c, http.StatusInternalServerError, "failed to build module JSON")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"code":       http.StatusOK,
		"session":    request.Session,
		"json":       json.RawMessage(jsonBytes),
		"jsonBase64": base64.StdEncoding.EncodeToString(jsonBytes),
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

func runHelpToolService() error {
	server := gin.New()
	registerHelpToolRoutes(server)
	addr := fmt.Sprintf("127.0.0.1:%d", loadServiceConfig().HelpToolPort)
	log.Printf("help-tool service listening on %s", addr)
	return server.Run(addr)
}

func main() {
	if err := runHelpToolService(); err != nil {
		panic(fmt.Errorf("start help-tool HTTP server: %w", err))
	}
}

func registerHelpToolRoutes(server *gin.Engine) {
	api := server.Group("/api")
	server.GET("/ping", apiHelpToolPing)
	api.POST("/desktop/qr/login/start", apiHelpToolDesktopQRStart)
	api.POST("/desktop/qr/login/status", apiHelpToolDesktopQRStatus)
	api.POST("/desktop/qr/login/password", apiHelpToolDesktopQRPassword)
	api.POST("/desktop/qr/login/cancel", apiHelpToolDesktopQRCancel)
	api.POST("/android/authkey/login", apiHelpToolLoginAndroidWithAuthKey)
	api.POST("/ios/authkey/login", apiHelpToolLoginIOSWithAuthKey)
	api.POST("/tdata/login", apiHelpToolLoginTData)
	api.POST("/tdata/accounts", apiHelpToolTDataAccounts)
	api.POST("/tdata/authkey/login", apiHelpToolLoginTDataAuthKey)
	api.POST("/min/authkey/login", apiHelpToolLoginMinAuthKey)
	api.POST("/telethon/login", apiHelpToolLoginTelethon)
	api.POST("/platform/resolve", apiHelpToolResolvePlatform)
	api.POST("/telethon/export", apiHelpToolExportTelethonSession)
	api.POST("/telethon/export/client", apiHelpToolExportTelethonFromClient)
	api.POST("/telethon/export/client/json", apiHelpToolExportTelethonClientJSON)
	api.POST("/client/proxy", apiHelpToolSwitchProxy)
	api.GET("/client/close", apiHelpToolCloseClient)
	api.POST("/client/logout", apiHelpToolLogoutPost)
	api.GET("/clients/online", apiHelpToolListClients)
	api.GET("/phone/dc", apiHelpToolGetPhoneDC)
	api.GET("/phone/type", apiHelpToolGetPhoneType)
	api.POST("/client/export/min", apiHelpToolExportClientMin)
	api.POST("/client/export/tdata", apiHelpToolExportClientTData)
	api.POST("/user/self", apiHelpToolGetSelf)
	api.POST("/user/by-phone", apiHelpToolGetUserByPhone)
	api.POST("/contacts", apiHelpToolGetContacts)
	api.POST("/contacts/all", apiHelpToolGetAllContacts)
	api.POST("/groups", apiHelpToolGetGroups)
	api.POST("/groups/members", apiHelpToolGetGroupMembers)
	api.POST("/channels", apiHelpToolGetChannels)
	api.POST("/spambot/send", apiHelpToolSpamBotSend)
	api.POST("/spambot/callback", apiHelpToolSpamBotCallback)
	api.POST("/spambot/messages", apiHelpToolSpamBotMessages)
	api.POST("/security/2fa/set", apiHelpToolSetTwoFactorAuthPost)
	api.POST("/security/2fa/check", apiHelpToolCheckTwoFactorAuthPost)
	api.POST("/security/2fa/verify", apiHelpToolVerifyTwoFactorAuthPost)
	api.POST("/security/2fa/status", apiHelpToolTwoFactorStatusPost)
	api.POST("/security/2fa/reset/cancel", apiHelpToolCancelTwoFactorResetPost)
	api.POST("/security/2fa/recovery/request", apiHelpToolTwoFactorRecoveryRequestPost)
	api.POST("/security/2fa/recovery/check", apiHelpToolTwoFactorRecoveryCheckPost)
	api.POST("/security/2fa/recovery/complete", apiHelpToolTwoFactorRecoveryCompletePost)
	api.POST("/security/2fa/recovery/email", apiHelpToolTwoFactorRecoveryEmailPost)
	api.POST("/security/2fa/recovery/confirm", apiHelpToolTwoFactorRecoveryConfirmPost)
	api.POST("/security/2fa/reset", apiHelpToolResetTwoFactorAuthPost)
	api.POST("/account/ttl/get", apiHelpToolGetAccountTTLPost)
	api.POST("/account/ttl/set", apiHelpToolSetAccountTTLPost)
	api.POST("/account/authorizations/get", apiHelpToolGetAuthorizationsPost)
	api.POST("/account/authorizations/reset", apiHelpToolResetAuthorizationPost)
	api.POST("/account/authorizations/change-settings", apiHelpToolChangeAuthorizationSettingsPost)
	api.POST("/account/authorizations/accept-qr", apiHelpToolAcceptQRLoginPost)
	api.POST("/tdata/generate", apiHelpToolGenerateTData)
	api.POST("/tdata/merge", apiHelpToolExportTDataMulti)
	api.POST("/authkey/export-tdata", apiHelpToolExportTData)
	api.POST("/account/passkeys/init", apiHelpToolInitPasskeyRegistrationPost)
	api.POST("/account/passkeys/register", apiHelpToolRegisterPasskeyPost)
	api.POST("/account/passkeys/get", apiHelpToolGetPasskeysPost)
	api.POST("/account/passkeys/delete", apiHelpToolDeletePasskeyPost)
	api.POST("/auth/passkey/login/init", apiHelpToolPasskeyLoginInit)
	api.POST("/auth/passkey/login/finish", apiHelpToolPasskeyLoginFinish)
	api.POST("/auth/passkey/login/password", apiHelpToolPasskeyLoginPassword)
	api.POST("/auth/passkey/login/cancel", apiHelpToolPasskeyLoginCancel)

}

func apiHelpToolPing(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
	})
}
