package tdesktop

import (
	"encoding/binary"
	"io"

	"github.com/go-faster/errors"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/scrypt"

	"github.com/gotd/td/crypto"
)

type keyData struct {
	localKey    crypto.Key
	accountsIDx []uint32
}

// Telegram Desktop 7.3 (Storage::Domain) writes a "KD2" trailer after the
// legacy three blobs. The trailer holds passcode wraps of the local key.
const (
	keyDataMagic         uint32 = 0x4B443200 // "KD2\0"
	keyDataFormatVersion uint32 = 2
	maxWrapCount         uint32 = 2
	maxNewerFormatWraps  uint32 = 16

	kdfPBKDF2   uint32 = 0 // never valid inside a passcode wrap
	kdfArgon2id uint32 = 1
	kdfScrypt   uint32 = 2
)

// passcodeKdf describes one passcode wrap of the local key.
type passcodeKdf struct {
	Kind        uint32
	Generation  uint32
	Memory      uint32
	Time        uint32
	Parallelism uint32
}

type passcodeWrap struct {
	KDF          passcodeKdf
	Salt         []byte
	KeyEncrypted []byte
}

type keyDataTrailer struct {
	Committed uint32
	Wraps     []passcodeWrap
}

func (t *keyDataTrailer) liveWraps() []passcodeWrap {
	live := make([]passcodeWrap, 0, len(t.Wraps))
	for _, wrap := range t.Wraps {
		if wrap.KDF.Generation == t.Committed {
			live = append(live, wrap)
		}
	}
	return live
}

// readKeyData reads the key file. It supports the legacy three-blob layout and
// the Telegram Desktop 7.3 "KD2" trailer with Argon2id/scrypt passcode wraps.
//
// See https://github.com/telegramdesktop/tdesktop/blob/v2.9.8/Telegram/SourceFiles/storage/storage_domain.cpp#L119-L159.
func readKeyData(tgf *tdesktopFile, passcode []byte) (_ keyData, rErr error) {
	salt, err := tgf.readArray()
	if err != nil {
		return keyData{}, errors.Wrap(err, "read salt")
	}
	if l := len(salt); l != localEncryptSaltSize {
		return keyData{}, errors.Errorf("invalid salt length %d", l)
	}

	keyEncrypted, err := tgf.readArray()
	if err != nil {
		return keyData{}, errors.Wrap(err, "read keyEncrypted")
	}

	infoEncrypted, err := tgf.readArray()
	if err != nil {
		return keyData{}, errors.Wrap(err, "read infoEncrypted")
	}

	var trailer *keyDataTrailer
	if tgf.n < len(tgf.data) {
		blob, err := tgf.readArray()
		if err != nil {
			return keyData{}, errors.Wrap(err, "read key data trailer")
		}
		if len(blob) > 0 {
			trailer, err = parseKeyDataTrailer(blob)
			if err != nil {
				return keyData{}, err
			}
		}
	}

	localKey, err := openLocalKey(salt, keyEncrypted, trailer, passcode)
	if err != nil {
		return keyData{}, err
	}

	infoDecrypted, err := decryptLocal(infoEncrypted, localKey)
	if err != nil {
		return keyData{}, ErrKeyInfoDecrypt
	}
	// Skip decrypted data length.
	infoDecrypted = infoDecrypted[4:]
	// Read count of accounts.
	count := int(binary.BigEndian.Uint32(infoDecrypted))
	infoDecrypted = infoDecrypted[4:]

	// Preallocate accountsIDx.
	accountsIDx := make([]uint32, 0, count)
	for i := 0; i < count; i++ {
		idx := binary.BigEndian.Uint32(infoDecrypted[i*4:])
		accountsIDx = append(accountsIDx, idx)
	}

	return keyData{
		localKey:    localKey,
		accountsIDx: accountsIDx,
	}, nil
}

// openLocalKey mirrors Domain::startModern: legacy files unwrap the open key
// with PBKDF2, 7.3 files use the single live passcode wrap from the trailer.
func openLocalKey(salt, keyEncrypted []byte, trailer *keyDataTrailer, passcode []byte) (crypto.Key, error) {
	if trailer == nil {
		return unwrapLocalKey(keyEncrypted, createLocalKey(passcode, salt))
	}
	if len(passcode) == 0 {
		if len(keyEncrypted) == 0 {
			return crypto.Key{}, errors.New("tdata passcode is required (app lock is on)")
		}
		return unwrapLocalKey(keyEncrypted, createLocalKey(nil, salt))
	}
	live := trailer.liveWraps()
	if len(live) != 1 {
		return crypto.Key{}, errors.New("tdata has no single live passcode wrap")
	}
	wrapKey, err := createPasscodeKey(passcode, live[0].Salt, live[0].KDF)
	if err != nil {
		return crypto.Key{}, err
	}
	return unwrapLocalKey(live[0].KeyEncrypted, wrapKey)
}

func unwrapLocalKey(keyEncrypted []byte, wrapKey crypto.Key) (crypto.Key, error) {
	if len(keyEncrypted) == 0 {
		return crypto.Key{}, errors.New("empty encrypted local key")
	}
	keyInnerData, err := decryptLocal(keyEncrypted, wrapKey)
	if err != nil {
		return crypto.Key{}, errors.Wrap(err, "decrypt keyEncrypted")
	}
	key, _, err := readArray(keyInnerData, binary.LittleEndian)
	if err != nil {
		return crypto.Key{}, errors.Wrap(err, "read key")
	}
	if l := len(key); l < len(crypto.Key{}) {
		return crypto.Key{}, errors.Errorf("key too small (%d)", l)
	}
	var localKey crypto.Key
	copy(localKey[:], key)
	return localKey, nil
}

// createPasscodeKey derives the key that wraps the local key. Telegram Desktop
// 7.3 uses Argon2id by default and may use scrypt for older wraps.
func createPasscodeKey(passcode, salt []byte, kdf passcodeKdf) (crypto.Key, error) {
	if len(passcode) == 0 || len(salt) < 8 || kdf.Time == 0 || kdf.Parallelism == 0 {
		return crypto.Key{}, errors.New("invalid passcode wrap parameters")
	}
	var derived []byte
	switch kdf.Kind {
	case kdfArgon2id:
		if kdf.Memory < 8*kdf.Parallelism {
			return crypto.Key{}, errors.New("invalid Argon2id memory cost")
		}
		derived = argon2.IDKey(passcode, salt, kdf.Time, kdf.Memory, uint8(kdf.Parallelism), uint32(len(crypto.Key{})))
	case kdfScrypt:
		n := int(kdf.Memory)
		if n < 2 || n&(n-1) != 0 {
			return crypto.Key{}, errors.New("invalid scrypt N")
		}
		var err error
		derived, err = scrypt.Key(passcode, salt, n, int(kdf.Time), int(kdf.Parallelism), len(crypto.Key{}))
		if err != nil {
			return crypto.Key{}, errors.Wrap(err, "derive scrypt key")
		}
	default:
		return crypto.Key{}, errors.Errorf("unsupported passcode KDF kind %d", kdf.Kind)
	}
	var r crypto.Key
	copy(r[:], derived)
	return r, nil
}

func parseKeyDataTrailer(blob []byte) (*keyDataTrailer, error) {
	reader := &qdReader{data: blob}
	magic, err := reader.u32()
	if err != nil {
		return nil, errors.Wrap(err, "read trailer magic")
	}
	if magic != keyDataMagic {
		return nil, errors.New("invalid key data trailer magic")
	}
	format, err := reader.u32()
	if err != nil {
		return nil, errors.Wrap(err, "read trailer format")
	}
	committed, err := reader.u32()
	if err != nil {
		return nil, errors.Wrap(err, "read trailer committed generation")
	}
	count, err := reader.u32()
	if err != nil {
		return nil, errors.Wrap(err, "read trailer wrap count")
	}
	limit := maxWrapCount
	if format > keyDataFormatVersion {
		limit = maxNewerFormatWraps
	}
	if count > limit {
		return nil, errors.Errorf("invalid key data wrap count %d", count)
	}

	trailer := &keyDataTrailer{Committed: committed, Wraps: make([]passcodeWrap, 0, count)}
	for i := uint32(0); i < count; i++ {
		var wrap passcodeWrap
		if wrap.KDF.Kind, err = reader.u32(); err != nil {
			return nil, errors.Wrap(err, "read wrap kind")
		}
		if wrap.KDF.Generation, err = reader.u32(); err != nil {
			return nil, errors.Wrap(err, "read wrap generation")
		}
		if wrap.KDF.Memory, err = reader.u32(); err != nil {
			return nil, errors.Wrap(err, "read wrap memory")
		}
		if wrap.KDF.Time, err = reader.u32(); err != nil {
			return nil, errors.Wrap(err, "read wrap time")
		}
		if wrap.KDF.Parallelism, err = reader.u32(); err != nil {
			return nil, errors.Wrap(err, "read wrap parallelism")
		}
		if wrap.Salt, err = reader.byteArray(); err != nil {
			return nil, errors.Wrap(err, "read wrap salt")
		}
		if wrap.KeyEncrypted, err = reader.byteArray(); err != nil {
			return nil, errors.Wrap(err, "read wrap key")
		}
		trailer.Wraps = append(trailer.Wraps, wrap)
	}
	return trailer, nil
}

// qdReader reads the big-endian QDataStream used by the KD2 trailer.
type qdReader struct {
	data []byte
	off  int
}

func (r *qdReader) u32() (uint32, error) {
	if r.off+4 > len(r.data) {
		return 0, io.ErrUnexpectedEOF
	}
	v := binary.BigEndian.Uint32(r.data[r.off:])
	r.off += 4
	return v, nil
}

func (r *qdReader) byteArray() ([]byte, error) {
	array, n, err := readArray(r.data[r.off:], binary.BigEndian)
	if err != nil {
		return nil, err
	}
	r.off += n
	return array, nil
}
