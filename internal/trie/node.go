package trie

import (
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/rlp"
)

// NodeType은 Merkle Patricia Trie 노드 타입이다.
type NodeType int

const (
	NodeTypeBranch    NodeType = iota // 자식 17개 (16 nibble + value)
	NodeTypeExtension                 // 공통 prefix + 단일 자식
	NodeTypeLeaf                      // 값을 가진 최종 노드
)

const (
	maxDepth = 64 // 최대 탐색 깊이 제한
)

// TrieNode는 MPT 노드를 나타낸다.
type TrieNode struct {
	Type     NodeType
	Children [17][]byte // branch 노드: 인덱스 0-15 = nibble 자식, 16 = value
	Key      []byte     // extension/leaf 노드의 nibble-encoded key
	Value    []byte     // leaf 노드의 값 / extension 노드의 자식 해시
}

// DecodeNode는 RLP 인코딩된 trie 노드를 디코딩한다.
func DecodeNode(data []byte) (*TrieNode, error) {
	if len(data) == 0 {
		return nil, errors.New("빈 노드 데이터")
	}

	// RLP 리스트로 디코딩
	var raw []rlp.RawValue
	if err := rlp.DecodeBytes(data, &raw); err != nil {
		return nil, fmt.Errorf("RLP 디코딩 실패: %w", err)
	}

	switch len(raw) {
	case 2:
		return decodeTwoItemNode(raw)
	case 17:
		return decodeBranchNode(raw)
	default:
		return nil, fmt.Errorf("알 수 없는 노드 형식: 항목 수=%d", len(raw))
	}
}

// decodeTwoItemNode는 2-항목 노드(leaf 또는 extension)를 디코딩한다.
func decodeTwoItemNode(raw []rlp.RawValue) (*TrieNode, error) {
	var keyBytes []byte
	if err := rlp.DecodeBytes(raw[0], &keyBytes); err != nil {
		return nil, fmt.Errorf("key 디코딩 실패: %w", err)
	}

	nibbles, isLeaf := decodeCompactKey(keyBytes)

	node := &TrieNode{
		Key: nibbles,
	}

	if isLeaf {
		node.Type = NodeTypeLeaf
		var val []byte
		if err := rlp.DecodeBytes(raw[1], &val); err != nil {
			return nil, fmt.Errorf("leaf value 디코딩 실패: %w", err)
		}
		node.Value = val
	} else {
		node.Type = NodeTypeExtension
		// extension의 value는 자식 해시 또는 인라인 노드
		node.Value = raw[1]
	}

	return node, nil
}

// decodeBranchNode는 17-항목 branch 노드를 디코딩한다.
func decodeBranchNode(raw []rlp.RawValue) (*TrieNode, error) {
	node := &TrieNode{Type: NodeTypeBranch}
	for i := 0; i < 16; i++ {
		var child []byte
		if err := rlp.DecodeBytes(raw[i], &child); err == nil && len(child) > 0 {
			node.Children[i] = child
		}
	}
	// 마지막 항목은 branch 자체의 값
	var val []byte
	if err := rlp.DecodeBytes(raw[16], &val); err == nil {
		node.Children[16] = val
	}
	return node, nil
}

// decodeCompactKey는 compact(HP) 인코딩된 key를 nibble 슬라이스로 변환한다.
// 반환: (nibbles, isLeaf)
func decodeCompactKey(encoded []byte) ([]byte, bool) {
	if len(encoded) == 0 {
		return nil, false
	}
	flag := encoded[0] >> 4
	isLeaf := flag&0x2 != 0
	hasOddNibble := flag&0x1 != 0

	var nibbles []byte
	if hasOddNibble {
		nibbles = append(nibbles, encoded[0]&0xf)
	}
	for _, b := range encoded[1:] {
		nibbles = append(nibbles, b>>4, b&0xf)
	}
	return nibbles, isLeaf
}

// NodeTypeString은 노드 타입을 문자열로 반환한다.
func (t NodeType) String() string {
	switch t {
	case NodeTypeBranch:
		return "branch"
	case NodeTypeExtension:
		return "extension"
	case NodeTypeLeaf:
		return "leaf"
	default:
		return "unknown"
	}
}

// IsHashRef는 주어진 바이트가 해시 참조(32바이트)인지 확인한다.
func IsHashRef(data []byte) bool {
	return len(data) == 32
}

// IsInlineNode는 주어진 바이트가 인라인 노드(<32바이트 RLP)인지 확인한다.
func IsInlineNode(data []byte) bool {
	return len(data) > 0 && len(data) < 32
}
