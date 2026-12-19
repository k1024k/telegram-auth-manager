package telethonsession

import (
	"encoding/hex"
	"encoding/json"
	"errors"
)

// ModuleInfo is the account descriptor JSON used by session tooling.
type ModuleInfo struct {
	SessionFile    string `json:"SessionFile"`
	Phone          string `json:"Phone"`
	AppID          int    `json:"AppID"`
	AppHash        string `json:"AppHash"`
	SDK            string `json:"SDK"`
	AppVersion     string `json:"AppVersion"`
	Device         string `json:"Device"`
	DeviceModel    string `json:"DeviceModel"`
	LangPack       string `json:"LangPack"`
	SystemLangPack string `json:"SystemLangPack"`
	FirstName      string `json:"FirstName"`
	LastName       string `json:"LastName"`
	RegisterTime   int64  `json:"RegisterTime"`
	LastCheckTime  int64  `json:"LastCheckTime"`
	DeviceToken    string `json:"DeviceToken"`
	LangCode       string `json:"LangCode"`
	TzOffset       int    `json:"TzOffset"`
	PerfCat        int    `json:"PerfCat"`
	Avatar         string `json:"Avatar"`
	PackageID      string `json:"PackageID"`
	Installer      string `json:"Installer"`
	SystemLangCode string `json:"SystemLangCode"`
	Email          string `json:"Email"`
	EmailID        string `json:"EmailID"`
	TwoFA          string `json:"TwoFA"`
	Password       string `json:"Password"`
	Secret         string `json:"Secret"`
	AuthKey        string `json:"authkey,omitempty"`
}

// BuildModuleJSON encodes info as the module JSON, filling Secret and the
// hex-encoded authkey.
func BuildModuleJSON(info ModuleInfo, key []byte) ([]byte, error) {
	if len(key) != 256 {
		return nil, errors.New("invalid session key")
	}
	info.Secret = ""
	info.AuthKey = hex.EncodeToString(key)
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
