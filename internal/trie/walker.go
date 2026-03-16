package trie

import (
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"
)

// DB는 trie walker가 의존하는 storage 인터페이스이다.
type DB interface {
	Get(key []byte) ([]byte, error)
}

// Walker는 특정 key 경로를 따라 trie를 탐색한다.
// 전체 trie dump는 지원하지 않는다.
type Walker struct {
	db       DB
	maxDepth int
}

// NewWalker는 새로운 trie Walker를 생성한다.
func NewWalker(db DB) *Walker {
	return &Walker{
		db:       db,
		maxDepth: maxDepth,
	}
}

// GetNode는 nodeHash로 trie 노드를 조회하고 디코딩한다.
func (w *Walker) GetNode(nodeHash common.Hash) (*TrieNode, error) {
	data, err := w.db.Get(nodeHash.Bytes())
	if err != nil {
		return nil, fmt.Errorf("trie 노드 조회 실패 (%s): %w", nodeHash.Hex(), err)
	}
	return DecodeNode(data)
}

// GetAccount는 stateRoot 기준으로 address의 계정 상태 RLP를 반환한다.
// address → keccak256(address) → nibble path → trie 탐색
func (w *Walker) GetAccount(stateRoot common.Hash, addr common.Address) ([]byte, error) {
	addrHash := crypto.Keccak256(addr.Bytes())
	nibbles := bytesToNibbles(addrHash)
	return w.traverse(stateRoot, nibbles, 0)
}

// GetStorage는 storageRoot 기준으로 slot의 값을 반환한다.
func (w *Walker) GetStorage(storageRoot common.Hash, slot common.Hash) ([]byte, error) {
	slotHash := crypto.Keccak256(slot.Bytes())
	nibbles := bytesToNibbles(slotHash)
	raw, err := w.traverse(storageRoot, nibbles, 0)
	if err != nil {
		return nil, err
	}
	// storage value는 RLP 인코딩된 big.Int이므로 한 번 더 디코딩
	var val []byte
	if err := rlp.DecodeBytes(raw, &val); err != nil {
		return raw, nil // 디코딩 실패 시 raw 반환
	}
	return val, nil
}

// traverse는 rootHash에서 nibble 경로를 따라 leaf 값을 찾는다.
func (w *Walker) traverse(rootHash common.Hash, nibbles []byte, depth int) ([]byte, error) {
	if depth > w.maxDepth {
		return nil, fmt.Errorf("최대 탐색 깊이 초과 (%d)", w.maxDepth)
	}

	nodeData, err := w.db.Get(rootHash.Bytes())
	if err != nil {
		return nil, fmt.Errorf("노드 조회 실패: %w", err)
	}

	return w.traverseNode(nodeData, nibbles, depth)
}

// traverseNode는 노드 데이터를 디코딩하고 nibble 경로를 따라 탐색한다.
func (w *Walker) traverseNode(nodeData []byte, nibbles []byte, depth int) ([]byte, error) {
	if depth > w.maxDepth {
		return nil, fmt.Errorf("최대 탐색 깊이 초과 (%d)", w.maxDepth)
	}

	node, err := DecodeNode(nodeData)
	if err != nil {
		return nil, fmt.Errorf("노드 디코딩 실패: %w", err)
	}

	switch node.Type {
	case NodeTypeLeaf:
		// leaf의 key와 남은 nibbles가 일치해야 함
		if !nibblesMatch(node.Key, nibbles) {
			return nil, errors.New("키를 찾을 수 없음 (leaf mismatch)")
		}
		return node.Value, nil

	case NodeTypeExtension:
		// extension key가 nibbles의 prefix와 일치해야 함
		if !nibblesHasPrefix(nibbles, node.Key) {
			return nil, errors.New("키를 찾을 수 없음 (extension mismatch)")
		}
		remaining := nibbles[len(node.Key):]
		return w.followRef(node.Value, remaining, depth+1)

	case NodeTypeBranch:
		if len(nibbles) == 0 {
			// branch 자체의 값
			if len(node.Children[16]) == 0 {
				return nil, errors.New("branch에 값 없음")
			}
			return node.Children[16], nil
		}
		idx := nibbles[0]
		child := node.Children[idx]
		if len(child) == 0 {
			return nil, fmt.Errorf("키를 찾을 수 없음 (branch 인덱스 %d 없음)", idx)
		}
		return w.followRef(child, nibbles[1:], depth+1)
	}

	return nil, errors.New("알 수 없는 노드 타입")
}

// followRef는 해시 참조 또는 인라인 노드를 따라 탐색한다.
func (w *Walker) followRef(ref []byte, nibbles []byte, depth int) ([]byte, error) {
	if IsHashRef(ref) {
		// 32바이트 해시 → DB 조회
		hash := common.BytesToHash(ref)
		nodeData, err := w.db.Get(hash.Bytes())
		if err != nil {
			return nil, fmt.Errorf("자식 노드 조회 실패 (%s): %w", hex.EncodeToString(ref), err)
		}
		return w.traverseNode(nodeData, nibbles, depth)
	}
	if IsInlineNode(ref) {
		// 인라인 노드 (RLP 디코딩된 원시 데이터)
		return w.traverseNode(ref, nibbles, depth)
	}
	return nil, fmt.Errorf("잘못된 노드 참조: 길이=%d", len(ref))
}

// bytesToNibbles는 바이트 슬라이스를 nibble 슬라이스로 변환한다.
func bytesToNibbles(b []byte) []byte {
	nibbles := make([]byte, len(b)*2)
	for i, byt := range b {
		nibbles[i*2] = byt >> 4
		nibbles[i*2+1] = byt & 0xf
	}
	return nibbles
}

// nibblesMatch는 두 nibble 슬라이스가 정확히 일치하는지 확인한다.
func nibblesMatch(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// nibblesHasPrefix는 nibbles가 prefix로 시작하는지 확인한다.
func nibblesHasPrefix(nibbles, prefix []byte) bool {
	if len(nibbles) < len(prefix) {
		return false
	}
	return nibblesMatch(nibbles[:len(prefix)], prefix)
}
