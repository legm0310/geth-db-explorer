package service

import (
	"encoding/binary"
	"fmt"

	"geth-db-explorer/internal/db"
	"geth-db-explorer/internal/decode"
	"geth-db-explorer/internal/layout"

	"github.com/ethereum/go-ethereum/common"
)

// BlockService는 블록, 트랜잭션, receipt 조회 서비스이다.
type BlockService struct {
	db *db.DB
}

// NewBlockService는 새로운 BlockService를 생성한다.
func NewBlockService(d *db.DB) *BlockService {
	return &BlockService{db: d}
}

// GetCanonicalHash는 블록 번호에 해당하는 정규 해시를 반환한다.
func (s *BlockService) GetCanonicalHash(num uint64) (common.Hash, error) {
	key := layout.CanonicalHashKey(num)
	data, err := s.db.Get(key)
	if err != nil {
		return common.Hash{}, fmt.Errorf("블록 %d의 canonical hash 조회 실패: %w", num, err)
	}
	if len(data) != 32 {
		return common.Hash{}, fmt.Errorf("잘못된 hash 길이: %d", len(data))
	}
	return common.BytesToHash(data), nil
}

// GetHeader는 블록 번호로 헤더를 반환한다.
func (s *BlockService) GetHeader(num uint64) (*decode.BlockHeader, error) {
	hash, err := s.GetCanonicalHash(num)
	if err != nil {
		return nil, err
	}
	return s.GetHeaderByHash(num, hash)
}

// GetHeaderByHash는 블록 번호와 해시로 헤더를 반환한다.
func (s *BlockService) GetHeaderByHash(num uint64, hash common.Hash) (*decode.BlockHeader, error) {
	key := layout.HeaderKey(num, hash)
	data, err := s.db.Get(key)
	if err != nil {
		return nil, fmt.Errorf("헤더 조회 실패 (블록 %d): %w", num, err)
	}
	return decode.DecodeHeader(data)
}

// GetBody는 블록 번호로 바디를 반환한다.
func (s *BlockService) GetBody(num uint64) (*decode.BlockBody, error) {
	hash, err := s.GetCanonicalHash(num)
	if err != nil {
		return nil, err
	}
	return s.GetBodyByHash(num, hash)
}

// GetBodyByHash는 블록 번호와 해시로 바디를 반환한다.
func (s *BlockService) GetBodyByHash(num uint64, hash common.Hash) (*decode.BlockBody, error) {
	key := layout.BodyKey(num, hash)
	data, err := s.db.Get(key)
	if err != nil {
		return nil, fmt.Errorf("바디 조회 실패 (블록 %d): %w", num, err)
	}
	return decode.DecodeBody(data)
}

// GetReceipts는 블록 번호로 receipts를 반환한다.
func (s *BlockService) GetReceipts(num uint64) ([]*decode.Receipt, error) {
	hash, err := s.GetCanonicalHash(num)
	if err != nil {
		return nil, err
	}
	key := layout.ReceiptKey(num, hash)
	data, err := s.db.Get(key)
	if err != nil {
		return nil, fmt.Errorf("receipt 조회 실패 (블록 %d): %w", num, err)
	}
	return decode.DecodeReceipts(data)
}

// GetTransaction은 tx hash로 트랜잭션을 반환한다.
func (s *BlockService) GetTransaction(txHash common.Hash) (*decode.Transaction, uint64, uint64, error) {
	lookupKey := layout.TxLookupKey(txHash)
	lookupData, err := s.db.Get(lookupKey)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("tx lookup 실패 (%s): %w", txHash.Hex(), err)
	}

	// 포맷 1: RLP encoded {blockHash, blockIndex, txIndex} (구버전)
	if entry, err := decode.DecodeTxLookupEntry(lookupData); err == nil {
		return s.getTxFromBlock(entry.BlockIndex, entry.Index)
	}

	// 포맷 2: trimmed big-endian block number (최신 Geth, 1~8바이트)
	if len(lookupData) >= 1 && len(lookupData) <= 8 {
		blockNum := decodeTrimmedUint64(lookupData)
		return s.findTxInBlock(txHash, blockNum)
	}

	// 포맷 3: blockNumber(8B) + txIndex(8B) (중간 버전)
	if len(lookupData) >= 8 {
		blockNum := binary.BigEndian.Uint64(lookupData[:8])
		var txIdx uint64
		if len(lookupData) >= 16 {
			txIdx = binary.BigEndian.Uint64(lookupData[8:16])
		}
		return s.getTxFromBlock(blockNum, txIdx)
	}

	return nil, 0, 0, fmt.Errorf("알 수 없는 tx lookup 포맷 (len=%d): %x", len(lookupData), lookupData)
}

// decodeTrimmedUint64는 leading zero가 제거된 big-endian 바이트를 uint64로 변환한다.
func decodeTrimmedUint64(data []byte) uint64 {
	var n uint64
	for _, b := range data {
		n = n<<8 | uint64(b)
	}
	return n
}

// findTxInBlock은 블록 바디에서 txHash와 일치하는 트랜잭션을 찾는다.
func (s *BlockService) findTxInBlock(txHash common.Hash, blockNum uint64) (*decode.Transaction, uint64, uint64, error) {
	body, err := s.GetBody(blockNum)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("블록 %d 바디 조회 실패: %w", blockNum, err)
	}
	for i, tx := range body.Transactions {
		if tx.Hash() == txHash {
			return tx, blockNum, uint64(i), nil
		}
	}
	return nil, 0, 0, fmt.Errorf("블록 %d에서 tx %s를 찾을 수 없음", blockNum, txHash.Hex())
}

// getTxFromBlock은 블록에서 특정 인덱스의 트랜잭션을 반환한다.
func (s *BlockService) getTxFromBlock(blockNum, txIdx uint64) (*decode.Transaction, uint64, uint64, error) {
	body, err := s.GetBody(blockNum)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("블록 %d 바디 조회 실패: %w", blockNum, err)
	}
	if txIdx >= uint64(len(body.Transactions)) {
		return nil, 0, 0, fmt.Errorf("tx 인덱스 %d가 범위를 초과 (블록 %d, tx 수: %d)", txIdx, blockNum, len(body.Transactions))
	}
	return body.Transactions[txIdx], blockNum, txIdx, nil
}

// GetHeadBlock은 최신 블록의 해시를 반환한다.
func (s *BlockService) GetHeadBlock() (common.Hash, error) {
	data, err := s.db.Get(layout.HeadBlockKey())
	if err != nil {
		return common.Hash{}, fmt.Errorf("head block 조회 실패: %w", err)
	}
	return common.BytesToHash(data), nil
}

// GetHeadHeader는 최신 헤더의 해시를 반환한다.
func (s *BlockService) GetHeadHeader() (common.Hash, error) {
	data, err := s.db.Get(layout.HeadHeaderKey())
	if err != nil {
		return common.Hash{}, fmt.Errorf("head header 조회 실패: %w", err)
	}
	return common.BytesToHash(data), nil
}

// GetHeadFast는 LastFast 해시를 반환한다.
func (s *BlockService) GetHeadFast() (common.Hash, error) {
	data, err := s.db.Get(layout.HeadFastKey())
	if err != nil {
		return common.Hash{}, fmt.Errorf("head fast 조회 실패: %w", err)
	}
	return common.BytesToHash(data), nil
}

// GetLatestBlockNumber는 canonical chain의 최대 블록 번호를 반환한다.
// 1차: LastBlock hash → H+hash 역방향 인덱스 조회
// 2차: LastHeader hash → H+hash 역방향 인덱스 조회
// 3차: 이진 탐색 폴백
func (s *BlockService) GetLatestBlockNumber() (uint64, error) {
	// 1차: LastBlock → hash → 역방향 인덱스
	for _, getHead := range []func() (common.Hash, error){s.GetHeadBlock, s.GetHeadHeader} {
		headHash, err := getHead()
		if err != nil {
			continue
		}
		key := layout.BlockHashKey(headHash)
		if data, err := s.db.Get(key); err == nil && len(data) == 8 {
			return binary.BigEndian.Uint64(data), nil
		}
	}

	// 2차: 이진 탐색 폴백 (canonical hash 키가 PebbleDB에 있는 경우)
	hi := uint64(1)
	for {
		_, err := s.GetCanonicalHash(hi)
		if err != nil {
			break
		}
		if hi > 1<<50 {
			return 0, fmt.Errorf("블록 번호 상한 탐색 실패")
		}
		hi <<= 1
	}
	lo := hi >> 1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		_, err := s.GetCanonicalHash(mid)
		if err == nil {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo > 0 {
		return lo, nil
	}
	return 0, fmt.Errorf("최신 블록 번호를 찾을 수 없음")
}

// FindBlockByHash는 블록 해시로 블록 번호를 찾는다.
// H + blockHash → blockNumber 역방향 인덱스를 우선 사용하고,
// 없으면 최신 블록부터 역방향 스캔한다.
func (s *BlockService) FindBlockByHash(targetHash common.Hash, limit uint64) (uint64, error) {
	// 1차: 역방향 인덱스 (H + hash → num) 시도
	key := layout.BlockHashKey(targetHash)
	if data, err := s.db.Get(key); err == nil && len(data) == 8 {
		return binary.BigEndian.Uint64(data), nil
	}

	// 2차: canonical chain 역방향 스캔
	latest, err := s.GetLatestBlockNumber()
	if err != nil {
		return 0, fmt.Errorf("최신 블록 번호 조회 실패: %w", err)
	}
	for i := uint64(0); i <= limit && i <= latest; i++ {
		num := latest - i
		hash, err := s.GetCanonicalHash(num)
		if err != nil {
			continue
		}
		if hash == targetHash {
			return num, nil
		}
	}
	return 0, fmt.Errorf("블록 해시를 찾을 수 없음 (최근 %d 블록 탐색): %s", limit, targetHash.Hex())
}

// GetReceiptByTxHash는 tx hash로 해당 receipt를 반환한다.
// receipt가 PebbleDB에 없으면 (ancient DB 등) 빈 값의 Receipt를 반환한다.
func (s *BlockService) GetReceiptByTxHash(txHash common.Hash) (*decode.Receipt, error) {
	_, blockNum, txIdx, err := s.GetTransaction(txHash)
	if err != nil {
		return nil, fmt.Errorf("tx 조회 실패: %w", err)
	}
	receipts, err := s.GetReceipts(blockNum)
	if err != nil || txIdx >= uint64(len(receipts)) {
		// ancient/freezer DB에 있거나 없는 경우 빈 receipt 반환
		return &decode.Receipt{}, nil
	}
	return receipts[txIdx], nil
}
