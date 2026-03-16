package service

import (
	"fmt"
	"math/big"

	"geth-db-explorer/internal/db"
	"geth-db-explorer/internal/decode"
	"geth-db-explorer/internal/layout"
	"geth-db-explorer/internal/trie"

	"github.com/ethereum/go-ethereum/common"
)

// StateService는 account state, storage 조회 서비스이다.
type StateService struct {
	db           *db.DB
	blockService *BlockService
	walker       *trie.Walker
}

// NewStateService는 새로운 StateService를 생성한다.
func NewStateService(d *db.DB, bs *BlockService) *StateService {
	return &StateService{
		db:           d,
		blockService: bs,
		walker:       trie.NewWalker(d),
	}
}

// GetAccount는 최신 head block 기준으로 계정 상태를 반환한다.
func (s *StateService) GetAccount(addr common.Address) (*decode.AccountState, error) {
	stateRoot, err := s.getLatestStateRoot()
	if err != nil {
		return nil, err
	}
	return s.GetAccountAtRoot(stateRoot, addr)
}

// GetAccountAtRoot는 특정 stateRoot 기준으로 계정 상태를 반환한다.
func (s *StateService) GetAccountAtRoot(stateRoot common.Hash, addr common.Address) (*decode.AccountState, error) {
	accountRLP, err := s.walker.GetAccount(stateRoot, addr)
	if err != nil {
		return nil, fmt.Errorf("account trie 탐색 실패 (%s): %w", addr.Hex(), err)
	}
	return decode.DecodeAccountState(accountRLP)
}

// GetStorage는 최신 head block 기준으로 storage slot 값을 반환한다.
func (s *StateService) GetStorage(addr common.Address, slot common.Hash) ([]byte, error) {
	acc, err := s.GetAccount(addr)
	if err != nil {
		return nil, fmt.Errorf("account 조회 실패: %w", err)
	}
	if acc.StorageRoot == (common.Hash{}) {
		return nil, fmt.Errorf("storage가 없는 계정: %s", addr.Hex())
	}
	return s.GetStorageAtRoot(acc.StorageRoot, slot)
}

// GetStorageAtRoot는 특정 storageRoot 기준으로 storage slot 값을 반환한다.
func (s *StateService) GetStorageAtRoot(storageRoot common.Hash, slot common.Hash) ([]byte, error) {
	return s.walker.GetStorage(storageRoot, slot)
}

// GetCode는 계정의 컨트랙트 코드를 반환한다.
func (s *StateService) GetCode(addr common.Address) ([]byte, error) {
	acc, err := s.GetAccount(addr)
	if err != nil {
		return nil, err
	}
	if !acc.HasCode() {
		return nil, fmt.Errorf("EOA 계정이거나 코드 없음: %s", addr.Hex())
	}
	codeHash := common.BytesToHash(acc.CodeHash)
	key := layout.CodeKey(codeHash)
	code, err := s.db.Get(key)
	if err != nil {
		return nil, fmt.Errorf("컨트랙트 코드 조회 실패: %w", err)
	}
	return code, nil
}

// GetTrieNode는 nodeHash로 raw trie 노드를 반환한다.
func (s *StateService) GetTrieNode(nodeHash common.Hash) (*trie.TrieNode, error) {
	return s.walker.GetNode(nodeHash)
}

// getLatestStateRoot는 head block의 stateRoot를 반환한다.
func (s *StateService) getLatestStateRoot() (common.Hash, error) {
	// GetLatestBlockNumber()로 정확한 최신 블록 번호 획득
	latestNum, err := s.blockService.GetLatestBlockNumber()
	if err != nil {
		return common.Hash{}, fmt.Errorf("최신 블록 번호 조회 실패: %w", err)
	}
	hash, err := s.blockService.GetCanonicalHash(latestNum)
	if err != nil {
		return common.Hash{}, fmt.Errorf("최신 canonical hash 조회 실패: %w", err)
	}
	header, err := s.blockService.GetHeaderByHash(latestNum, hash)
	if err != nil {
		return common.Hash{}, fmt.Errorf("최신 헤더 조회 실패: %w", err)
	}
	return header.Root, nil
}

// BalanceToEther는 wei 단위 balance를 ETH 문자열로 변환한다.
func BalanceToEther(balance *big.Int) string {
	if balance == nil {
		return "0 ETH"
	}
	eth := new(big.Float).SetInt(balance)
	divisor := new(big.Float).SetFloat64(1e18)
	eth.Quo(eth, divisor)
	return fmt.Sprintf("%s ETH", eth.Text('f', 6))
}
