package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/nyaruka/phonenumbers"
)

func TestPasskeyFreshResetError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	writeHelpToolPasskeyError(c, &tgerr.Error{
		Code: 406,
		Type: "FRESH_RESET_AUTHORISATION_FORBIDDEN",
	})

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, recorder.Body.String())
	}
	if body["status"] != "error" {
		t.Fatalf("status = %v", body["status"])
	}
	if body["code"] != float64(406) {
		t.Fatalf("code = %v", body["code"])
	}
	message, _ := body["message"].(string)
	if message == "" {
		t.Fatalf("empty message: %s", recorder.Body.String())
	}
}

func TestAuthLostResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	writeHelpToolTelegramRPCError(c, &tgerr.Error{Code: 401, Type: "AUTH_KEY_UNREGISTERED"})

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, recorder.Body.String())
	}
	if body["code"] != float64(401) {
		t.Fatalf("code = %v", body["code"])
	}
	if body["type"] != "authorization_lost" {
		t.Fatalf("type = %v", body["type"])
	}
}

func TestRPCErrorEmptyMessageFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	writeHelpToolTelegramRPCError(c, &tgerr.Error{
		Code: 406,
		Type: "FRESH_RESET_AUTHORISATION_FORBIDDEN",
	})

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, recorder.Body.String())
	}
	message, _ := body["message"].(string)
	if message == "" {
		t.Fatalf("empty message: %s", recorder.Body.String())
	}
	if body["rpc_type"] != "FRESH_RESET_AUTHORISATION_FORBIDDEN" {
		t.Fatalf("rpc_type = %v", body["rpc_type"])
	}
}

func TestHelpToolGetDCByPhone(t *testing.T) {
	cases := []struct {
		phone string
		dc    int
	}{
		{"+12106286157", 1},
		{"12106286157", 1},
		{"+8613800138000", 5},
		{"+79991234567", 2},
		{"+4915112345678", 2},
		{"+447700900123", 4},
		{"+85212345678", 5},
		// 2026-12-10 按 telegram-calling-code-dc.csv 更新
		{"+8801712345678", 5},
		{"+96891234567", 4},
		{"+97433123456", 4},
		{"+38344123456", 2},
		{"+252612345678", 4},
		{"+971501234567", 4},
		{"+97336123456", 4},
		{"+999999", 0},
		{"", 0},
	}
	for _, tc := range cases {
		if got := helpToolGetDCByPhone(tc.phone); got != tc.dc {
			t.Fatalf("helpToolGetDCByPhone(%q) = %d, want %d", tc.phone, got, tc.dc)
		}
	}
}

func TestHelpToolResolvePlatform(t *testing.T) {
	iosID, iosHash, _ := helpToolLoginCredentials(helpToolPlatformIOS, helpToolLoginTypeTelethon)
	androidID, androidHash, _ := helpToolLoginCredentials(helpToolPlatformAndroid, helpToolLoginTypeTelethon)
	desktopID, desktopHash, _ := helpToolLoginCredentials(helpToolPlatformDesktop, helpToolLoginTypeTelethon)

	cases := []struct {
		name  string
		appID int
		hash  string
		want  string
		ok    bool
	}{
		{"ios", iosID, iosHash, helpToolPlatformIOS, true},
		{"android", androidID, androidHash, helpToolPlatformAndroid, true},
		{"desktop", desktopID, desktopHash, helpToolPlatformDesktop, true},
		{"hash only", 0, iosHash, helpToolPlatformIOS, true},
		{"id only", androidID, "", helpToolPlatformAndroid, true},
		{"upper hash", 0, strings.ToUpper(iosHash), helpToolPlatformIOS, true},
		{"conflict", iosID, androidHash, "", false},
		{"unknown", 123456, "deadbeef", "", false},
		{"empty", 0, "", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := helpToolResolvePlatform(tc.appID, tc.hash)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("resolve(%d, %q) = (%q, %v), want (%q, %v)", tc.appID, tc.hash, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestHelpToolApplyDeviceOverrides(t *testing.T) {
	base := helpToolTelethonDeviceConfig(helpToolPlatformIOS, "10.0", 28800)

	full := helpToolApplyDeviceOverrides(base, "iPhone 15 Pro", "17.2", "zh-Hans", "zh")
	if full.DeviceModel != "iPhone 15 Pro" || full.SystemVersion != "17.2" ||
		full.SystemLangCode != "zh-Hans" || full.LangCode != "zh" {
		t.Fatalf("overrides not applied: %+v", full)
	}
	if full.AppVersion != base.AppVersion {
		t.Fatal("app version must not change")
	}

	partial := helpToolApplyDeviceOverrides(base, "  ", "", "", "")
	if partial.DeviceModel != base.DeviceModel || partial.SystemVersion != base.SystemVersion ||
		partial.SystemLangCode != base.SystemLangCode || partial.LangCode != base.LangCode {
		t.Fatalf("blank overrides must keep defaults: %+v", partial)
	}
}

func TestHelpToolAccountBlockedKind(t *testing.T) {
	cases := []struct {
		err  error
		kind string
		ok   bool
	}{
		{tgerr.New(401, "USER_DEACTIVATED_BAN"), "account_banned", true},
		{tgerr.New(401, "USER_DEACTIVATED"), "account_deleted", true},
		{tgerr.New(400, "FROZEN_METHOD_INVALID"), "account_frozen", true},
		{tgerr.New(400, "PHONE_NUMBER_BANNED"), "phone_banned", true},
		{tgerr.New(400, "CHAT_NOT_FOUND"), "", false},
		{tgerr.New(420, "FLOOD_WAIT_60"), "", false},
		{nil, "", false},
	}
	for _, tc := range cases {
		kind, _, ok := helpToolAccountBlockedKind(tc.err)
		if ok != tc.ok || kind != tc.kind {
			t.Fatalf("kind(%v) = (%q,%v), want (%q,%v)", tc.err, kind, ok, tc.kind, tc.ok)
		}
	}
}

func TestHelpToolBuildNetwork(t *testing.T) {
	direct, err := helpToolBuildNetwork("")
	if err != nil || direct == nil {
		t.Fatalf("direct: %v", err)
	}
	if direct.Proxy() != "" {
		t.Fatalf("direct proxy = %q, want empty", direct.Proxy())
	}

	proxied, err := helpToolBuildNetwork("socks5://127.0.0.1:7890")
	if err != nil || proxied == nil {
		t.Fatalf("proxied: %v", err)
	}
	if proxied.Proxy() != "socks5://127.0.0.1:7890" {
		t.Fatalf("proxy = %q", proxied.Proxy())
	}
	if !proxied.HasDialer() {
		t.Fatal("proxied dialer must not be nil")
	}

	if _, err := helpToolBuildNetwork("://bad"); err == nil {
		t.Fatal("invalid proxy must fail")
	}
}

func TestHelpToolNetworkSwitch(t *testing.T) {
	network, _ := helpToolBuildNetwork("")
	if got := helpToolNetworkProxy("missing-session"); got != "" {
		t.Fatalf("unknown session proxy = %q", got)
	}

	helpToolNetworks.Store("switch-test", network)
	defer helpToolNetworks.Delete("switch-test")

	target, _ := helpToolBuildNetwork("socks5://127.0.0.1:7890")
	network.ApplyFrom(target)
	if got := helpToolNetworkProxy("switch-test"); got != "socks5://127.0.0.1:7890" {
		t.Fatalf("after switch proxy = %q", got)
	}

	network.Set("", nil)
	if got := helpToolNetworkProxy("switch-test"); got != "" {
		t.Fatalf("after reset proxy = %q", got)
	}
}

func TestHelpToolConnState(t *testing.T) {
	state := helpToolRegisterConnState("conn-test")
	defer helpToolConnStates.Delete("conn-test")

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

	// 把断线时间推到窗口之外，应当判定为不可用
	state.BackdateDisconnect(time.Now().Add(-10 * time.Minute))
	if name, ok := state.Status(); name != "unavailable" || ok {
		t.Fatalf("unavailable = %q,%v", name, ok)
	}

	// 换出口后重新给一次窗口
	state.ResetAfterProxyChange()
	if name, ok := state.Status(); name != "connecting" || !ok {
		t.Fatalf("after reset = %q,%v", name, ok)
	}

	if name, ok := helpToolConnStatus("missing-session"); name != "unknown" || !ok {
		t.Fatalf("missing = %q,%v", name, ok)
	}
}

func TestHelpToolSpamBotStatus(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"Good news, no limits are currently applied to your account. You're free as a bird!", "free"},
		{"Your account is now free!", "free"},
		{"I'm very sorry that you have to contact me. Your account is now limited.", "limited"},
		{"Unfortunately, your account was limited after reports from other users.", "limited"},
		{"Your account was reported by other users.", "limited"},
		{"Hello, what can I do for you?", "unknown"},
		{"", "unknown"},
	}
	for _, tc := range cases {
		if got := helpToolSpamBotStatus(tc.text); got != tc.want {
			t.Fatalf("status(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestHelpToolPhoneType(t *testing.T) {
	cases := []struct {
		phone string
		want  string
		valid bool
	}{
		{"+447895875754", "MOBILE", true},              // 英国手机
		{"+8613800138000", "MOBILE", true},             // 中国手机
		{"+16502530000", "FIXED_LINE_OR_MOBILE", true}, // 美国固话/手机无法区分
		{"+18002255288", "TOLL_FREE", true},            // 美国免费号
		{"+85212345678", "UNKNOWN", false},             // 香港无效号
	}
	for _, tc := range cases {
		number, err := phonenumbers.Parse(tc.phone, "")
		if err != nil {
			t.Fatalf("parse(%q): %v", tc.phone, err)
		}
		got := helpToolPhoneTypeName(phonenumbers.GetNumberType(number))
		if got != tc.want {
			t.Fatalf("type(%q) = %q, want %q", tc.phone, got, tc.want)
		}
		if valid := phonenumbers.IsValidNumber(number); valid != tc.valid {
			t.Fatalf("valid(%q) = %v, want %v", tc.phone, valid, tc.valid)
		}
	}
}

func TestHelpToolNormalizePhone(t *testing.T) {
	cases := []struct{ in, want string }{
		{"+86 138-0013-8000", "+8613800138000"},
		{"447895875754", "+447895875754"},
		{"(318) 394-6850", "+3183946850"},
		{"", ""},
		{"abc", ""},
		{"+1", "+1"},
	}
	for _, tc := range cases {
		if got := helpToolNormalizePhone(tc.in); got != tc.want {
			t.Fatalf("normalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHelpToolChannelParticipantsFilter(t *testing.T) {
	cases := []struct {
		filter  string
		query   string
		want    tg.ChannelParticipantsFilterClass
		wantErr bool
	}{
		{filter: "recent", want: &tg.ChannelParticipantsRecent{}},
		{filter: "admins", want: &tg.ChannelParticipantsAdmins{}},
		{filter: "bots", want: &tg.ChannelParticipantsBots{}},
		{filter: "search", query: "alice", want: &tg.ChannelParticipantsSearch{Q: "alice"}},
		{filter: "contacts", query: "q", want: &tg.ChannelParticipantsContacts{Q: "q"}},
		{filter: "banned", query: "q", want: &tg.ChannelParticipantsBanned{Q: "q"}},
		{filter: "kicked", query: "q", want: &tg.ChannelParticipantsKicked{Q: "q"}},
		{filter: "search", query: "  ", wantErr: true},
		{filter: "unknown", wantErr: true},
	}
	for _, tc := range cases {
		got, err := helpToolChannelParticipantsFilter(tc.filter, tc.query)
		if tc.wantErr {
			if err == nil || !errors.Is(err, errHelpToolInvalidMembersFilter) {
				t.Fatalf("filter(%q,%q) err = %v, want invalid filter", tc.filter, tc.query, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("filter(%q,%q): %v", tc.filter, tc.query, err)
		}
		if got.TypeID() != tc.want.TypeID() {
			t.Fatalf("filter(%q,%q) = %T, want %T", tc.filter, tc.query, got, tc.want)
		}
		if search, ok := got.(*tg.ChannelParticipantsSearch); ok {
			if search.Q != tc.query {
				t.Fatalf("search Q = %q, want %q", search.Q, tc.query)
			}
		}
	}
}

func TestHelpToolChatMemberRows(t *testing.T) {
	users := map[int64]*tg.User{
		1: {ID: 1, FirstName: "Alice", LastName: "A", Username: "alice", Phone: "+100"},
		2: {ID: 2, FirstName: "Bob", Bot: true},
		3: {ID: 3, FirstName: "Carol", Deleted: true},
	}
	participants := []tg.ChatParticipantClass{
		&tg.ChatParticipant{UserID: 1, InviterID: 2, Date: 100},
		&tg.ChatParticipantAdmin{UserID: 2, InviterID: 1, Date: 200},
		&tg.ChatParticipantCreator{UserID: 3},
	}
	rows := make([]gin.H, 0, len(participants))
	for _, item := range participants {
		row, ok := helpToolChatMemberRow(item, users)
		if !ok {
			t.Fatalf("row for %T should be valid", item)
		}
		rows = append(rows, row)
	}
	if rows[0]["role"] != "member" || rows[0]["joinedDate"] != 100 || rows[0]["username"] != "alice" {
		t.Fatalf("unexpected member row: %#v", rows[0])
	}
	if rows[1]["role"] != "admin" || rows[1]["inviterId"] != int64(1) {
		t.Fatalf("unexpected admin row: %#v", rows[1])
	}
	if rows[2]["role"] != "owner" || rows[2]["deleted"] != true {
		t.Fatalf("unexpected owner row: %#v", rows[2])
	}

	admins, err := helpToolFilterChatMemberRows(rows, "admins", "")
	if err != nil || len(admins) != 2 {
		t.Fatalf("admins = %d, err = %v, want 2", len(admins), err)
	}
	byName, err := helpToolFilterChatMemberRows(rows, "search", "ALI")
	if err != nil || len(byName) != 1 || byName[0]["userId"] != int64(1) {
		t.Fatalf("search rows = %#v, err = %v", byName, err)
	}
	if _, err := helpToolFilterChatMemberRows(rows, "bots", ""); !errors.Is(err, errHelpToolInvalidMembersFilter) {
		t.Fatalf("bots filter on basic group err = %v", err)
	}
	sliced := helpToolSliceRows(rows, 1, 1)
	if len(sliced) != 1 || sliced[0]["userId"] != int64(2) {
		t.Fatalf("sliced = %#v", sliced)
	}
	if got := helpToolSliceRows(rows, 5, 10); len(got) != 0 {
		t.Fatalf("out of range slice = %#v", got)
	}
}

func TestHelpToolChannelMemberRows(t *testing.T) {
	users := map[int64]*tg.User{
		10: {ID: 10, FirstName: "Member", Username: "member"},
		1:  {ID: 1, FirstName: "Owner"},
		2:  {ID: 2, FirstName: "Admin"},
		5:  {ID: 5, FirstName: "Banned"},
		6:  {ID: 6, FirstName: "Left"},
	}
	participants := []tg.ChannelParticipantClass{
		&tg.ChannelParticipant{UserID: 10, Date: 300},
		&tg.ChannelParticipantCreator{UserID: 1},
		&tg.ChannelParticipantAdmin{UserID: 2, Date: 400},
		&tg.ChannelParticipantBanned{Peer: &tg.PeerUser{UserID: 5}, Left: true, Date: 500},
		&tg.ChannelParticipantLeft{Peer: &tg.PeerUser{UserID: 6}},
	}
	rows := make([]gin.H, 0, len(participants))
	for _, item := range participants {
		row, ok := helpToolChannelMemberRow(item, users)
		if !ok {
			t.Fatalf("row for %T should be valid", item)
		}
		rows = append(rows, row)
	}
	wantRoles := []string{"member", "owner", "admin", "left", "left"}
	wantUsers := []int64{10, 1, 2, 5, 6}
	for i, row := range rows {
		if row["role"] != wantRoles[i] || row["userId"] != wantUsers[i] {
			t.Fatalf("row %d = %#v, want role %s user %d", i, row, wantRoles[i], wantUsers[i])
		}
	}
	if rows[0]["username"] != "member" || rows[0]["joinedDate"] != 300 {
		t.Fatalf("unexpected member row: %#v", rows[0])
	}
	if rows[3]["left"] != true {
		t.Fatalf("unexpected banned/left row: %#v", rows[3])
	}
}
