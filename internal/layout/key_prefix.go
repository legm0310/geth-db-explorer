package layout

import (
	"encoding/binary"

	"github.com/ethereum/go-ethereum/common"
)

// Geth DB key prefix 상수
const (
	// 블록 관련
	headerPrefix = byte('h') // h + num(8B) + hash → RLP(header)
	bodyPrefix   = byte('b') // b + num(8B) + hash → RLP(body)
	receiptPrefix = byte('r') // r + num(8B) + hash → RLP(receipts)
	tdSuffix     = byte('t') // total difficulty suffix (h + num + hash + t)
	numSuffix    = byte('n') // canonical number suffix (h + num + n)

	// 블록 해시 역방향 조회
	blockHashPrefix = byte('H') // H + blockHash → blockNumber(8B)

	// 트랜잭션
	txLookupPrefix = byte('l') // l + txHash → blockNumber + txIndex

	// 컨트랙트 코드
	codePrefix = byte('c') // c + codeHash → bytecode

	// Snapshot
	snapshotAccountPrefix = byte('a') // a + accountHash → account data
	snapshotStoragePrefix = byte('o') // o + storageHash → storage data

	// Bloom bits
	bloomBitsPrefix = byte('B') // B + bit(2B) + section(8B) + hash(32B) → bloom bits

	// Preimage (기본 off)
	preimagePrefix = "secure-key-" // secure-key- + hash → original key

	// Head pointers
	headBlockKey  = "LastBlock"
	headHeaderKey = "LastHeader"
	headFastKey   = "LastFast"
)

// HeaderKey는 블록 헤더를 조회하는 key를 반환한다.
// h + blockNumber(8B big-endian) + blockHash
func HeaderKey(num uint64, hash common.Hash) []byte {
	key := make([]byte, 1+8+32)
	key[0] = headerPrefix
	binary.BigEndian.PutUint64(key[1:], num)
	copy(key[9:], hash.Bytes())
	return key
}

// BodyKey는 블록 바디를 조회하는 key를 반환한다.
func BodyKey(num uint64, hash common.Hash) []byte {
	key := make([]byte, 1+8+32)
	key[0] = bodyPrefix
	binary.BigEndian.PutUint64(key[1:], num)
	copy(key[9:], hash.Bytes())
	return key
}

// ReceiptKey는 receipt를 조회하는 key를 반환한다.
func ReceiptKey(num uint64, hash common.Hash) []byte {
	key := make([]byte, 1+8+32)
	key[0] = receiptPrefix
	binary.BigEndian.PutUint64(key[1:], num)
	copy(key[9:], hash.Bytes())
	return key
}

// CanonicalHashKey는 블록 번호 → 정규 해시 key를 반환한다.
// h + blockNumber(8B) + 'n'
func CanonicalHashKey(num uint64) []byte {
	key := make([]byte, 1+8+1)
	key[0] = headerPrefix
	binary.BigEndian.PutUint64(key[1:], num)
	key[9] = numSuffix
	return key
}

// TotalDifficultyKey는 total difficulty key를 반환한다.
func TotalDifficultyKey(num uint64, hash common.Hash) []byte {
	key := make([]byte, 1+8+32+1)
	key[0] = headerPrefix
	binary.BigEndian.PutUint64(key[1:], num)
	copy(key[9:], hash.Bytes())
	key[41] = tdSuffix
	return key
}

// TxLookupKey는 트랜잭션 조회 key를 반환한다.
func TxLookupKey(hash common.Hash) []byte {
	key := make([]byte, 1+32)
	key[0] = txLookupPrefix
	copy(key[1:], hash.Bytes())
	return key
}

// CodeKey는 컨트랙트 코드 조회 key를 반환한다.
func CodeKey(hash common.Hash) []byte {
	key := make([]byte, 1+32)
	key[0] = codePrefix
	copy(key[1:], hash.Bytes())
	return key
}

// HeadBlockKey는 "LastBlock" key를 반환한다.
func HeadBlockKey() []byte {
	return []byte(headBlockKey)
}

// HeadHeaderKey는 "LastHeader" key를 반환한다.
func HeadHeaderKey() []byte {
	return []byte(headHeaderKey)
}

// HeadFastKey는 "LastFast" key를 반환한다.
func HeadFastKey() []byte {
	return []byte(headFastKey)
}

// BlockHashKey는 블록 해시 → 번호 역방향 조회 key를 반환한다.
// H + blockHash(32B)
func BlockHashKey(hash common.Hash) []byte {
	key := make([]byte, 1+32)
	key[0] = blockHashPrefix
	copy(key[1:], hash.Bytes())
	return key
}

// SnapshotAccountKey는 snapshot account key를 반환한다.
func SnapshotAccountKey(accountHash common.Hash) []byte {
	key := make([]byte, 1+32)
	key[0] = snapshotAccountPrefix
	copy(key[1:], accountHash.Bytes())
	return key
}

// SnapshotStorageKey는 snapshot storage key를 반환한다.
func SnapshotStorageKey(accountHash, storageHash common.Hash) []byte {
	key := make([]byte, 1+32+32)
	key[0] = snapshotStoragePrefix
	copy(key[1:], accountHash.Bytes())
	copy(key[33:], storageHash.Bytes())
	return key
}

// PreimageKey는 preimage 조회 key를 반환한다.
func PreimageKey(hash common.Hash) []byte {
	return append([]byte(preimagePrefix), hash.Bytes()...)
}

// HeaderPrefix는 특정 블록 번호의 헤더 prefix를 반환한다 (hash 없이).
// prefix scan용으로 사용한다.
func HeaderPrefix(num uint64) []byte {
	key := make([]byte, 1+8)
	key[0] = headerPrefix
	binary.BigEndian.PutUint64(key[1:], num)
	return key
}

// BlockNumberFromKey는 header/body/receipt key에서 블록 번호를 추출한다.
func BlockNumberFromKey(key []byte) (uint64, bool) {
	if len(key) < 9 {
		return 0, false
	}
	return binary.BigEndian.Uint64(key[1:9]), true
}

// ParseKeyType은 key의 타입을 판별하여 문자열로 반환한다.
func ParseKeyType(key []byte) string {
	if len(key) == 0 {
		return "unknown"
	}
	switch {
	case string(key) == headBlockKey:
		return "head-block"
	case string(key) == headHeaderKey:
		return "head-header"
	case string(key) == headFastKey:
		return "head-fast"
	case key[0] == headerPrefix && len(key) == 10 && key[9] == numSuffix:
		return "canonical-hash"
	case key[0] == headerPrefix && len(key) == 41:
		return "block-header"
	case key[0] == headerPrefix && len(key) == 42 && key[41] == tdSuffix:
		return "total-difficulty"
	case key[0] == bodyPrefix && len(key) == 41:
		return "block-body"
	case key[0] == receiptPrefix && len(key) == 41:
		return "receipts"
	case key[0] == txLookupPrefix && len(key) == 33:
		return "tx-lookup"
	case key[0] == codePrefix && len(key) == 33:
		return "contract-code"
	case key[0] == blockHashPrefix && len(key) == 33:
		return "block-hash-index"
	case key[0] == snapshotAccountPrefix && len(key) == 33:
		return "snapshot-account"
	case key[0] == snapshotStoragePrefix && len(key) == 65:
		return "snapshot-storage"
	case key[0] == bloomBitsPrefix:
		return "bloom-bits"
	case len(key) > len(preimagePrefix) && string(key[:len(preimagePrefix)]) == preimagePrefix:
		return "preimage"
	case len(key) == 32:
		return "trie-node"
	default:
		return "unknown"
	}
}
