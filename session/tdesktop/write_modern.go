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

// KeyDataFormat selects the tdata key file layout.
type KeyDataFormat int

const (
	// KeyDataLegacy writes the legacy "key_datas" three-blob layout (TDesktop < 7.3).
	KeyDataLegacy KeyDataFormat = iota
	// KeyDataModern writes "key_datas" with the KD2 trailer (TDesktop >= 7.3).
	KeyDataModern
)

// GenerateTDataFilesWithFormat generates tdata files using the given key file format.
func GenerateTDataFilesWithFormat(passcode []byte, accounts []Account, format KeyDataFormat) (map[string][]byte, error) {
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

	// Official Telegram Desktop (7.x) always stores the key file as
	// "key_datas" (base name "key_data" + 's' suffix); the modern format only
	// appends a KD2 trailer to that same file. Writing a bare "key_data" is
	// not read by the official client, which then treats the tdata as empty
	// and re-initializes it.
	keyName := "key_datas"
	var keyDataBody []byte
	var err error
	if format == KeyDataModern {
		keyDataBody, err = buildKeyDataBodyModern(passcode, salt, localKey, accounts)
	} else {
		keyDataBody, err = buildKeyDataBody(passcode, salt, localKey, accounts)
	}
	if err != nil {
		return nil, errors.Wrap(err, "build key data")
	}
	kdBytes, err := tdfBytes(keyDataBody, version)
	if err != nil {
		return nil, errors.Wrap(err, "encode key data")
	}

	files := make(map[string][]byte)
	files[keyName] = kdBytes
	if err := generateAccountFiles(files, accounts, localKey, version); err != nil {
		return nil, err
	}
	return files, nil
}

func generateAccountFiles(files map[string][]byte, accounts []Account, localKey crypto.Key, version [4]byte) error {
	for _, acc := range accounts {
		accountKeyName := "data"
		if acc.IDx > 0 {
			accountKeyName = fmt.Sprintf("data#%d", acc.IDx+1)
		}
		accountFileKey := fileKey(accountKeyName)

		mtpBody, err := buildMTPDataBody(localKey, acc.Authorization)
		if err != nil {
			return errors.Wrapf(err, "build MTP data for account %d", acc.IDx)
		}
		mtpBytes, err := tdfBytes(mtpBody, version)
		if err != nil {
			return errors.Wrapf(err, "encode MTP data for account %d", acc.IDx)
		}
		files[accountFileKey+"s"] = mtpBytes

		mapBody, err := buildMapDataBody(localKey)
		if err != nil {
			return errors.Wrapf(err, "build map data for account %d", acc.IDx)
		}
		mapBytes, err := tdfBytes(mapBody, version)
		if err != nil {
			return errors.Wrapf(err, "encode map data for account %d", acc.IDx)
		}
		files[filepath.ToSlash(filepath.Join(accountFileKey, "maps"))] = mapBytes
	}
	return nil
}

// WriteWithFormat writes tdata files to root using the given key file format.
func WriteWithFormat(root string, passcode []byte, accounts []Account, format KeyDataFormat) error {
	files, err := GenerateTDataFilesWithFormat(passcode, accounts, format)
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

// CreateTDataWithFormat creates a single-account tdata folder using the given key file format.
func CreateTDataWithFormat(root string, mainDC int, userID uint64, authKey []byte, passcode []byte, format KeyDataFormat) error {
	account, err := singleAccount(mainDC, userID, authKey)
	if err != nil {
		return err
	}
	return WriteWithFormat(root, passcode, []Account{account}, format)
}

// ExportTDataZipWithFormat creates an in-memory zip of a single-account tdata using format.
func ExportTDataZipWithFormat(mainDC int, userID uint64, authKey []byte, passcode []byte, format KeyDataFormat) ([]byte, error) {
	account, err := singleAccount(mainDC, userID, authKey)
	if err != nil {
		return nil, err
	}
	files, err := GenerateTDataFilesWithFormat(passcode, []Account{account}, format)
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

func singleAccount(mainDC int, userID uint64, authKey []byte) (Account, error) {
	if len(authKey) != len(crypto.Key{}) {
		return Account{}, errors.Errorf("authKey must be %d bytes, got %d", len(crypto.Key{}), len(authKey))
	}
	if mainDC <= 0 {
		return Account{}, errors.New("mainDC must be positive")
	}
	if userID == 0 {
		return Account{}, errors.New("userID must be non-zero")
	}
	var key crypto.Key
	copy(key[:], authKey)
	if key.Zero() {
		return Account{}, errors.New("authKey must not be all zeroes")
	}
	return Account{
		IDx: 0,
		Authorization: MTPAuthorization{
			UserID: userID,
			MainDC: mainDC,
			Keys:   map[int]crypto.Key{mainDC: key},
		},
	}, nil
}

func buildKeyDataBodyModern(passcode, salt []byte, localKey crypto.Key, accounts []Account) ([]byte, error) {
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

	var keyEncrypted []byte
	trailer := &keyDataTrailer{}
	if len(passcode) == 0 {
		encrypted, err := encryptLocal(plain, createLocalKey(nil, salt))
		if err != nil {
			return nil, errors.Wrap(err, "encrypt keyInner")
		}
		keyEncrypted = encrypted
	} else {
		wrapSalt := make([]byte, localEncryptSaltSize)
		if _, err := io.ReadFull(rand.Reader, wrapSalt); err != nil {
			return nil, errors.Wrap(err, "generate wrap salt")
		}
		kdf := passcodeKdf{
			Kind:        kdfArgon2id,
			Generation:  1,
			Memory:      65536,
			Time:        8,
			Parallelism: 1,
		}
		wrapKey, err := createPasscodeKey(passcode, wrapSalt, kdf)
		if err != nil {
			return nil, errors.Wrap(err, "derive passcode key")
		}
		wrapped, err := encryptLocal(plain, wrapKey)
		if err != nil {
			return nil, errors.Wrap(err, "wrap local key")
		}
		trailer.Committed = kdf.Generation
		trailer.Wraps = []passcodeWrap{{
			KDF:          kdf,
			Salt:         wrapSalt,
			KeyEncrypted: wrapped,
		}}
	}

	infoEncrypted, err := buildInfoEncrypted(localKey, accounts)
	if err != nil {
		return nil, err
	}

	var body bytes.Buffer
	if err := writeArray(&body, salt, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write salt")
	}
	if keyEncrypted == nil {
		// Null QByteArray: 0xFFFFFFFF length.
		if _, err := body.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF}); err != nil {
			return nil, err
		}
	} else {
		if err := writeArray(&body, keyEncrypted, binary.BigEndian); err != nil {
			return nil, errors.Wrap(err, "write keyEncrypted")
		}
	}
	if err := writeArray(&body, infoEncrypted, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write infoEncrypted")
	}
	trailerBlob, err := encodeKeyDataTrailer(trailer)
	if err != nil {
		return nil, err
	}
	if err := writeArray(&body, trailerBlob, binary.BigEndian); err != nil {
		return nil, errors.Wrap(err, "write trailer")
	}
	return body.Bytes(), nil
}

func buildInfoEncrypted(localKey crypto.Key, accounts []Account) ([]byte, error) {
	count := len(accounts)
	infoLen := 4 + 4 + count*4 + 4
	paddedLen := infoLen
	if paddedLen%16 != 0 {
		paddedLen += 16 - (paddedLen % 16)
	}
	info := make([]byte, paddedLen)
	binary.LittleEndian.PutUint32(info[0:4], uint32(infoLen))
	binary.BigEndian.PutUint32(info[4:8], uint32(count))
	for i, acc := range accounts {
		binary.BigEndian.PutUint32(info[8+i*4:12+i*4], acc.IDx)
	}
	binary.BigEndian.PutUint32(info[8+count*4:12+count*4], 0xFFFFFFFF)
	return encryptLocal(info, localKey)
}

func encodeKeyDataTrailer(trailer *keyDataTrailer) ([]byte, error) {
	var buf bytes.Buffer
	writeU32 := func(v uint32) error {
		return binary.Write(&buf, binary.BigEndian, v)
	}
	if err := writeU32(keyDataMagic); err != nil {
		return nil, err
	}
	if err := writeU32(keyDataFormatVersion); err != nil {
		return nil, err
	}
	if err := writeU32(trailer.Committed); err != nil {
		return nil, err
	}
	if err := writeU32(uint32(len(trailer.Wraps))); err != nil {
		return nil, err
	}
	for _, wrap := range trailer.Wraps {
		for _, v := range []uint32{
			wrap.KDF.Kind,
			wrap.KDF.Generation,
			wrap.KDF.Memory,
			wrap.KDF.Time,
			wrap.KDF.Parallelism,
		} {
			if err := writeU32(v); err != nil {
				return nil, err
			}
		}
		if err := writeArray(&buf, wrap.Salt, binary.BigEndian); err != nil {
			return nil, err
		}
		if err := writeArray(&buf, wrap.KeyEncrypted, binary.BigEndian); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}
