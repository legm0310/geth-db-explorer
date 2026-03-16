package decode

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/rlp"
)

// emptyRoot는 빈 storage trie의 root hash이다.
var emptyRoot = common.HexToHash("56e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421")

// emptyCodeHash는 빈 코드의 keccak256 해시이다.
var emptyCodeHashBytes = common.FromHex("c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470")

// AccountState는 Ethereum 계정 상태 구조체이다.
// RLP([nonce, balance, storageRoot, codeHash])
type AccountState struct {
	Nonce       uint64
	Balance     *big.Int
	StorageRoot common.Hash
	CodeHash    []byte
}

// IsEmpty는 계정이 빈 상태인지 확인한다 (EIP-161 기준).
func (a *AccountState) IsEmpty() bool {
	return a.Nonce == 0 && a.Balance.Sign() == 0 && len(a.CodeHash) == 0
}

// HasCode는 컨트랙트 코드가 있는지 확인한다.
func (a *AccountState) HasCode() bool {
	if len(a.CodeHash) == 0 {
		return false
	}
	return common.BytesToHash(a.CodeHash) != common.BytesToHash(emptyCodeHashBytes)
}

// slimAccountState는 Geth snapshot slim 인코딩용 구조체이다.
// StorageRoot와 CodeHash가 기본값이면 빈 []byte로 저장된다.
type slimAccountState struct {
	Nonce    uint64
	Balance  *big.Int
	Root     []byte
	CodeHash []byte
}

// DecodeAccountState는 trie leaf value 또는 snapshot slim 인코딩에서 AccountState를 디코딩한다.
func DecodeAccountState(data []byte) (*AccountState, error) {
	// slim 인코딩 시도 (snapshot: storageRoot/codeHash가 []byte로 저장)
	var slim slimAccountState
	if err := rlp.DecodeBytes(data, &slim); err != nil {
		return nil, err
	}
	if slim.Balance == nil {
		slim.Balance = new(big.Int)
	}

	acc := &AccountState{
		Nonce:    slim.Nonce,
		Balance:  slim.Balance,
		CodeHash: slim.CodeHash,
	}

	// 빈 Root → emptyRoot로 복원
	if len(slim.Root) == 0 {
		acc.StorageRoot = emptyRoot
	} else {
		acc.StorageRoot = common.BytesToHash(slim.Root)
	}

	// 빈 CodeHash → emptyCodeHash로 복원
	if len(acc.CodeHash) == 0 {
		acc.CodeHash = emptyCodeHashBytes
	}

	return acc, nil
}

// TxLookupEntry는 트랜잭션 조회 엔트리이다.
type TxLookupEntry struct {
	BlockHash  common.Hash
	BlockIndex uint64
	Index      uint64
}

// DecodeTxLookupEntry는 RLP 인코딩된 tx lookup 엔트리를 디코딩한다.
func DecodeTxLookupEntry(data []byte) (*TxLookupEntry, error) {
	entry := new(TxLookupEntry)
	if err := rlp.DecodeBytes(data, entry); err != nil {
		return nil, err
	}
	return entry, nil
}
