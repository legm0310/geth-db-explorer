package decode

import (
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"
)

// BlockHeader는 Geth 스타일 블록 헤더 구조체이다.
type BlockHeader struct {
	ParentHash  common.Hash
	UncleHash   common.Hash
	Coinbase    common.Address
	Root        common.Hash // StateRoot
	TxHash      common.Hash
	ReceiptHash common.Hash
	Bloom       [256]byte
	Difficulty  *big.Int
	Number      *big.Int
	GasLimit    uint64
	GasUsed     uint64
	Time        uint64
	Extra       []byte
	MixDigest   common.Hash
	Nonce       [8]byte
	// EIP-1559 이후 선택적 필드
	BaseFee *big.Int `rlp:"optional"`
	// EIP-4895 이후 선택적 필드
	WithdrawalsHash *common.Hash `rlp:"optional"`
	// EIP-4844 이후 선택적 필드
	BlobGasUsed   *uint64      `rlp:"optional"`
	ExcessBlobGas *uint64      `rlp:"optional"`
	ParentBeaconRoot *common.Hash `rlp:"optional"`
}

// Transaction은 Ethereum 트랜잭션 구조체이다.
type Transaction struct {
	AccountNonce uint64
	Price        *big.Int
	GasLimit     uint64
	Recipient    *common.Address `rlp:"nil"`
	Amount       *big.Int
	Payload      []byte
	V, R, S      *big.Int
}

// BlockBody는 블록 바디 구조체이다.
type BlockBody struct {
	Transactions []*Transaction
	Uncles       []*BlockHeader
}

// DecodeHeader는 RLP 인코딩된 블록 헤더를 디코딩한다.
func DecodeHeader(data []byte) (*BlockHeader, error) {
	header := new(BlockHeader)
	if err := rlp.DecodeBytes(data, header); err != nil {
		return nil, err
	}
	return header, nil
}

// DecodeBody는 RLP 인코딩된 블록 바디를 디코딩한다.
func DecodeBody(data []byte) (*BlockBody, error) {
	body := new(BlockBody)
	if err := rlp.DecodeBytes(data, body); err != nil {
		return nil, err
	}
	return body, nil
}

// DecodeTransaction은 RLP 인코딩된 단일 트랜잭션을 디코딩한다.
func DecodeTransaction(data []byte) (*Transaction, error) {
	tx := new(Transaction)
	if err := rlp.DecodeBytes(data, tx); err != nil {
		return nil, err
	}
	return tx, nil
}

// Hash는 legacy 트랜잭션의 keccak256 해시를 계산한다.
func (tx *Transaction) Hash() common.Hash {
	encoded, err := rlp.EncodeToBytes(tx)
	if err != nil {
		return common.Hash{}
	}
	return common.BytesToHash(crypto.Keccak256(encoded))
}

// signingHash는 서명에 사용된 해시를 반환한다.
// EIP-155: RLP([nonce, gasPrice, gasLimit, to, value, data, chainID, 0, 0])
// pre-EIP-155: RLP([nonce, gasPrice, gasLimit, to, value, data])
func (tx *Transaction) signingHash() (common.Hash, uint64) {
	chainID := uint64(0)
	v := tx.V
	if v != nil && v.BitLen() > 8 {
		// EIP-155: chainID = (V - 35) / 2
		chainID = new(big.Int).Rsh(new(big.Int).Sub(v, big.NewInt(35)), 1).Uint64()
	}

	var data interface{}
	if chainID > 0 {
		data = []interface{}{
			tx.AccountNonce, tx.Price, tx.GasLimit, tx.Recipient, tx.Amount, tx.Payload,
			chainID, uint(0), uint(0),
		}
	} else {
		data = []interface{}{
			tx.AccountNonce, tx.Price, tx.GasLimit, tx.Recipient, tx.Amount, tx.Payload,
		}
	}
	encoded, err := rlp.EncodeToBytes(data)
	if err != nil {
		return common.Hash{}, chainID
	}
	return common.BytesToHash(crypto.Keccak256(encoded)), chainID
}

// RecoverSender는 서명에서 발신자 주소를 복구한다.
func (tx *Transaction) RecoverSender() (common.Address, error) {
	if tx.V == nil || tx.R == nil || tx.S == nil {
		return common.Address{}, fmt.Errorf("서명 없음")
	}

	hash, chainID := tx.signingHash()

	// recovery id 계산
	v := tx.V.Uint64()
	var recID byte
	if chainID > 0 {
		recID = byte(v - 35 - 2*chainID)
	} else {
		recID = byte(v - 27)
	}
	if recID > 1 {
		return common.Address{}, fmt.Errorf("잘못된 recovery id: %d", recID)
	}

	// 65바이트 서명: R(32) + S(32) + V(1)
	sig := make([]byte, 65)
	rBytes := tx.R.Bytes()
	sBytes := tx.S.Bytes()
	copy(sig[32-len(rBytes):32], rBytes)
	copy(sig[64-len(sBytes):64], sBytes)
	sig[64] = recID

	pub, err := crypto.Ecrecover(hash.Bytes(), sig)
	if err != nil {
		return common.Address{}, fmt.Errorf("공개키 복구 실패: %w", err)
	}
	pubKey, err := crypto.UnmarshalPubkey(pub)
	if err != nil {
		return common.Address{}, fmt.Errorf("공개키 파싱 실패: %w", err)
	}
	return crypto.PubkeyToAddress(*pubKey), nil
}
