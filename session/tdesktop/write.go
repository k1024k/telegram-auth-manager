package tdesktop

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/go-faster/errors"

	"github.com/gotd/td/crypto"
)

// DefaultAppVersion is the default Telegram Desktop application version used
// when writing tdata files (5.15.4 / 5014002).
const DefaultAppVersion uint32 = 5014002

// ExportTDataFromAuthKey exports a tdata folder layout from an authKey, mainDC, and userID.
// It is an alias for GenerateTData.
func ExportTDataFromAuthKey(root string, mainDC int, userID uint64, authKey []byte) error {
	return GenerateTData(root, mainDC, userID, authKey)
}

// ExportTDataZip creates an in-memory zip archive containing the tdata directory layout.
func ExportTDataZip(mainDC int, userID uint64, authKey []byte, passcode []byte) ([]byte, error) {
	if len(authKey) != len(crypto.Key{}) {
		return nil, errors.Errorf("authKey must be %d bytes, got %d", len(crypto.Key{}), len(authKey))
	}
	if mainDC <= 0 {
		return nil, errors.New("mainDC must be positive")
	}
	if userID == 0 {
		return nil, errors.New("userID must be non-zero")
	}

	var key crypto.Key
	copy(key[:], authKey)
	if key.Zero() {
		return nil, errors.New("authKey must not be all zeroes")
	}

	account := Account{
		IDx: 0,
		Authorization: MTPAuthorization{
			UserID: userID,
			MainDC: mainDC,
			Keys: map[int]crypto.Key{
				mainDC: key,
			},
		},
	}

	files, err := GenerateTDataFiles(passcode, []Account{account})
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for relPath, content := range files {
		w, err := zw.Create("tdata/" + relPath)
		if err != nil {
			return nil, errors.Wrapf(err, "create zip file %s", relPath)
		}
		if _, err := w.Write(content); err != nil {
			return nil, errors.Wrapf(err, "write zip file %s", relPath)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, errors.Wrap(err, "close zip writer")
	}
	return buf.Bytes(), nil
}

// GenerateTData creates a Telegram Desktop tdata folder layout for a single account
// without a local passcode, matching opentele's pure local tdata generation.
//
// Parameters:
//   - root: destination tdata directory path (e.g. "tdata" or "path/to/tdata")
//   - mainDC: main Data Center ID (e.g. 1, 2, 4, 5)
//   - userID: Telegram 64-bit user ID
//   - authKey: 256-byte MTProto authorization key
func GenerateTData(root string, mainDC int, userID uint64, authKey []byte) error {
	return CreateTData(root, mainDC, userID, authKey, nil)
}

// CreateTData creates a Telegram Desktop tdata folder layout for a single account
// with an optional local passcode.
func CreateTData(root string, mainDC int, userID uint64, authKey []byte, passcode []byte) error {
	if len(authKey) != len(crypto.Key{}) {
		return errors.Errorf("authKey must be %d bytes, got %d", len(crypto.Key{}), len(authKey))
	}
	if mainDC <= 0 {
		return errors.New("mainDC must be positive")
	}
	if userID == 0 {
		return errors.New("userID must be non-zero")
	}

	var key crypto.Key
	copy(key[:], authKey)
	if key.Zero() {
		return errors.New("authKey must not be all zeroes")
	}

	account := Account{
		IDx: 0,
		Authorization: MTPAuthorization{
			UserID: userID,
			MainDC: mainDC,
			Keys: map[int]crypto.Key{
				mainDC: key,
			},
		},
	}

	return Write(root, passcode, []Account{account})
}

// GenerateTDataFiles generates all relative path -> file contents for modern Telegram Desktop storage in memory.
func GenerateTDataFiles(passcode []byte, accounts []Account) (map[string][]byte, error) {
	if len(accounts) == 0 {
		return nil, ErrNoAccounts
	}

	var version [4]byte
	binary.LittleEndian.PutUint32(version[:], DefaultAppVersion)

	salt := make([]byte, localEncryptSaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, errors.Wrap(err, "generate salt")
	}

	var localKey crypto.Key
	if _, err := io.ReadFull(rand.Reader, localKey[:]); err != nil {
		return nil, errors.Wrap(err, "generate local key")
	}

	files := make(map[string][]byte)

	// 1. Build key_datas
	keyDataBody, err := buildKeyDataBody(passcode, salt, localKey, accounts)
	if err != nil {
		return nil, errors.Wrap(err, "build key_datas")
	}
	kdBytes, err := tdfBytes(keyDataBody, version)
	if err != nil {
		return nil, errors.Wrap(err, "encode key_datas")
	}
	files["key_datas"] = kdBytes

	// 2. Write each account's MTP authorization data and map file
	for _, acc := range accounts {
		keyName := "data"
		if acc.IDx > 0 {
			keyName = fmt.Sprintf("data#%d", acc.IDx+1)
		}
		accountFileKey := fileKey(keyName)

		// MTP data file: <accountFileKey>s (e.g. D877F783D5D3EF8Cs)
		mtpBody, err := buildMTPDataBody(localKey, acc.Authorization)
		if err != nil {
			return nil, errors.Wrapf(err, "build MTP data for account %d", acc.IDx)
		}
		mtpBytes, err := tdfBytes(mtpBody, version)
		if err != nil {
			return nil, errors.Wrapf(err, "encode MTP data for account %d", acc.IDx)
		}
		files[accountFileKey+"s"] = mtpBytes

		// Map file: <accountFileKey>/maps
		mapBody, err := buildMapDataBody(localKey)
		if err != nil {
			return nil, errors.Wrapf(err, "build map data for account %d", acc.IDx)
		}
		mapBytes, err := tdfBytes(mapBody, version)
		if err != nil {
			return nil, errors.Wrapf(err, "encode map data for account %d", acc.IDx)
		}
		files[filepath.ToSlash(filepath.Join(accountFileKey, "maps"))] = mapBytes
	}

	return files, nil
}

// Write writes Telegram Desktop accounts info to the given root directory in
// modern Telegram Desktop format (key_datas, <key>s, and <key>/maps).
func Write(root string, passcode []byte, accounts []Account) error {
	files, err := GenerateTDataFiles(passcode, accounts)
	if err != nil {
		return err
	}
	for relPath, content := range files {
		fullPath := filepath.Join(root, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return errors.Wrapf(err, "create directory for %s", relPath)
		}
		if err := os.WriteFile(fullPath, content, 0644); err != nil {
			return errors.Wrapf(err, "write file %s", relPath)
		}
	}
	return nil
}

func tdfBytes(body []byte, version [4]byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeFile(&buf, body, version); err != nil {
		return nil, errors.Wrap(err, "write TDF contents")
	}
	return buf.Bytes(), nil
}

func buildKeyDataBody(passcode, salt []byte, localKey crypto.Key, accounts []Account) ([]byte, error) {
	passcodeKey := createLocalKey(passcode, salt)

	// EncryptedDescriptor(256) + PrepareEncrypted: the first u32 is 260
	// (4 + 256), followed by the 256-byte local key, then padding to a
	// 16-byte boundary. TDesktop checks dataLen > fullLen-16 and reads
	// exactly 256 bytes before requiring stream.atEnd().
	var keyInner bytes.Buffer
	if err := binary.Write(&keyInner, binary.LittleEndian, uint32(len(localKey)+4)); err != nil {
		return nil, errors.Wrap(err, "write key length")
	}
	if _, err := keyInner.Write(localKey[:]); err != nil {
		return nil, errors.Wrap(err, "write key")
	}
	plain := keyInner.Bytes()
	for len(plain)%16 != 0 {
		plain = append(plain, 0)
	}
	keyEncrypted, err := encryptLocal(plain, passcodeKey)
	if err != nil {
		return nil, errors.Wrap(err, "encrypt keyInner")
	}

	// info: [length][count][index...][active_index]; padded to 16 bytes.
	// infoDecrypted starts with a 4-byte length prefix (skipped on read),
	// followed by 4-byte count, count * 4-byte indices, and 4-byte active_index.
	count := len(accounts)
	infoLen := 4 + 4 + count*4 + 4
	paddedLen := infoLen
	if paddedLen%16 != 0 {
		paddedLen += 16 - (paddedLen % 16)
	}

	info := make([]byte, paddedLen)
	// First 4 bytes must be the unpadded data length in little-endian.
	binary.LittleEndian.PutUint32(info[0:4], uint32(infoLen))
	binary.BigEndian.PutUint32(info[4:8], uint32(count))
	for i, acc := range accounts {
		binary.BigEndian.PutUint32(info[8+i*4:12+i*4], acc.IDx)
	}
	// Active index: -1 (0xFFFFFFFF) or index of first account
	binary.BigEndian.PutUint32(info[8+count*4:12+count*4], 0xFFFFFFFF)

	infoEncrypted, err := encryptLocal(info, localKey)
	if err != nil {
		return nil, errors.Wrap(err, "encrypt info")
	}

	var body bytes.Buffer
	if err := writeArray(&body, salt, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write salt")
	}
	if err := writeArray(&body, keyEncrypted, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write keyEncrypted")
	}
	if err := writeArray(&body, infoEncrypted, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write infoEncrypted")
	}

	return body.Bytes(), nil
}

func buildMTPDataBody(localKey crypto.Key, auth MTPAuthorization) ([]byte, error) {
	var serialized bytes.Buffer

	// Wide IDs: kWideIdsTag (^uint64(0)) followed by 64-bit userID and 32-bit mainDC
	if err := binary.Write(&serialized, binary.BigEndian, uint64(kWideIdsTag)); err != nil {
		return nil, errors.Wrap(err, "write wide IDs tag")
	}
	if err := binary.Write(&serialized, binary.BigEndian, auth.UserID); err != nil {
		return nil, errors.Wrap(err, "write userID")
	}
	if err := binary.Write(&serialized, binary.BigEndian, uint32(auth.MainDC)); err != nil {
		return nil, errors.Wrap(err, "write mainDC")
	}

	// Keys count
	if err := binary.Write(&serialized, binary.BigEndian, uint32(len(auth.Keys))); err != nil {
		return nil, errors.Wrap(err, "write keys count")
	}

	// Always write main DC key first if present, followed by remaining keys
	if mainKey, ok := auth.Keys[auth.MainDC]; ok {
		if err := binary.Write(&serialized, binary.BigEndian, uint32(auth.MainDC)); err != nil {
			return nil, errors.Wrap(err, "write main DC ID")
		}
		if _, err := serialized.Write(mainKey[:]); err != nil {
			return nil, errors.Wrap(err, "write main DC auth key")
		}
	}
	for dcID, key := range auth.Keys {
		if dcID == auth.MainDC {
			continue
		}
		if err := binary.Write(&serialized, binary.BigEndian, uint32(dcID)); err != nil {
			return nil, errors.Wrap(err, "write DC ID")
		}
		if _, err := serialized.Write(key[:]); err != nil {
			return nil, errors.Wrap(err, "write DC auth key")
		}
	}

	// Keys to destroy count (0)
	if err := binary.Write(&serialized, binary.BigEndian, uint32(0)); err != nil {
		return nil, errors.Wrap(err, "write destroy keys count")
	}

	// Prepend dbiMtpAuthorization block ID (75) and serialized QByteArray
	var inner bytes.Buffer
	if err := binary.Write(&inner, binary.BigEndian, uint32(dbiMtpAuthorization)); err != nil {
		return nil, errors.Wrap(err, "write dbiMtpAuthorization ID")
	}
	if err := writeArray(&inner, serialized.Bytes(), binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write serialized authorization array")
	}

	// Prepend 4-byte unpadded length prefix in little-endian, then pad to multiple of 16 bytes for AES-IGE
	totalSize := uint32(inner.Len() + 4)
	var plain bytes.Buffer
	if err := binary.Write(&plain, binary.LittleEndian, totalSize); err != nil {
		return nil, errors.Wrap(err, "write inner length prefix")
	}
	plain.Write(inner.Bytes())
	for plain.Len()%16 != 0 {
		plain.WriteByte(0)
	}

	encrypted, err := encryptLocal(plain.Bytes(), localKey)
	if err != nil {
		return nil, errors.Wrap(err, "encrypt MTP data")
	}

	var body bytes.Buffer
	if err := writeArray(&body, encrypted, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write encrypted MTP data array")
	}

	return body.Bytes(), nil
}

func buildMapDataBody(localKey crypto.Key) ([]byte, error) {
	// Encrypted empty map descriptor: 4-byte size prefix in little-endian (4) + 12 zero padding bytes = 16 bytes
	var mapPlain bytes.Buffer
	if err := binary.Write(&mapPlain, binary.LittleEndian, uint32(4)); err != nil {
		return nil, errors.Wrap(err, "write map length prefix")
	}
	mapPlain.Write(make([]byte, 12))

	mapEncrypted, err := encryptLocal(mapPlain.Bytes(), localKey)
	if err != nil {
		return nil, errors.Wrap(err, "encrypt map descriptor")
	}

	var body bytes.Buffer
	// Two null QByteArrays (0xFFFFFFFF each) matching Telegram Desktop map format
	body.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	body.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	if err := writeArray(&body, mapEncrypted, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write encrypted map array")
	}

	return body.Bytes(), nil
}
