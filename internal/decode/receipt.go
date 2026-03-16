package decode

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/rlp"
)

// Log는 이벤트 로그 구조체이다.
type Log struct {
	Address common.Address
	Topics  []common.Hash
	Data    []byte
}

// Receipt는 트랜잭션 실행 결과 구조체이다.
type Receipt struct {
	// 레거시 필드: PostState 또는 Status
	PostStateOrStatus []byte
	CumulativeGasUsed uint64
	Bloom             [256]byte
	Logs              []*Log
}

// ReceiptStatus는 PostStateOrStatus 필드를 해석하여 상태를 반환한다.
// 1 = 성공, 0 = 실패, 그 외 = 상태 루트 (pre-Byzantium)
func (r *Receipt) ReceiptStatus() (uint64, bool) {
	if len(r.PostStateOrStatus) == 1 {
		return uint64(r.PostStateOrStatus[0]), true
	}
	return 0, false
}

// DecodeReceipts는 RLP 인코딩된 receipt 배열을 디코딩한다.
func DecodeReceipts(data []byte) ([]*Receipt, error) {
	var receipts []*Receipt
	if err := rlp.DecodeBytes(data, &receipts); err != nil {
		return nil, err
	}
	return receipts, nil
}
