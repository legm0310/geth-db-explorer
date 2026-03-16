package main

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"geth-db-explorer/internal/db"
	"geth-db-explorer/internal/layout"
	"geth-db-explorer/internal/service"
	"geth-db-explorer/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ethereum/go-ethereum/common"
	"github.com/spf13/cobra"
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:   "chaindb",
	Short: "Geth 스타일 블록체인 DB 탐색 도구",
	Long: `chaindb는 PebbleDB/LevelDB 기반 Ethereum(Geth) 노드 데이터베이스를
RPC 없이 직접 분석하는 CLI/TUI 도구입니다.`,
}

func init() {
	rootCmd.AddCommand(
		browseCmd,
		blockCmd,
		headerCmd,
		txCmd,
		receiptCmd,
		accountCmd,
		storageCmd,
		trieCmd,
		scanCmd,
		getCmd,
	)
}

// --- browse 커맨드 (TUI) ---

var browseCmd = &cobra.Command{
	Use:   "browse <datadir>",
	Short: "인터랙티브 TUI 탐색기 실행",
	Args:  cobra.ExactArgs(1),
	RunE:  runBrowse,
}

func runBrowse(cmd *cobra.Command, args []string) error {
	datadir := args[0]
	d, bs, ss, err := openServices(datadir)
	if err != nil {
		return err
	}
	defer d.Close()

	ancientPath := filepath.Join(datadir, "ancient")
	m := tui.NewModel(d, bs, ss, ancientPath)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

// --- block 커맨드 ---

var blockCmd = &cobra.Command{
	Use:   "block <number|latest|hash>",
	Short: "블록 헤더 + 바디 조회 (번호 / latest / 0x해시)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		d, bs, _, err := openServices(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		num, hash, err := resolveBlock(bs, args[0])
		if err != nil {
			return err
		}
		header, err := bs.GetHeaderByHash(num, hash)
		if err != nil {
			return err
		}
		body, err := bs.GetBodyByHash(num, hash)
		if err != nil {
			return err
		}

		fmt.Printf("Number:      %d\n", num)
		fmt.Printf("Hash:        %s\n", hash.Hex())
		fmt.Printf("ParentHash:  %s\n", header.ParentHash.Hex())
		fmt.Printf("StateRoot:   %s\n", header.Root.Hex())
		fmt.Printf("Coinbase:    %s\n", header.Coinbase.Hex())
		fmt.Printf("GasUsed:     %d\n", header.GasUsed)
		fmt.Printf("GasLimit:    %d\n", header.GasLimit)
		fmt.Printf("Time:        %d\n", header.Time)
		fmt.Printf("Difficulty:  %s\n", header.Difficulty.String())
		if header.BaseFee != nil {
			fmt.Printf("BaseFee:     %s\n", header.BaseFee.String())
		}
		fmt.Printf("Txs:         %d\n", len(body.Transactions))
		fmt.Printf("Uncles:      %d\n", len(body.Uncles))
		return nil
	},
}

// --- header 커맨드 ---

var headerCmd = &cobra.Command{
	Use:   "header <number>",
	Short: "블록 헤더만 조회 (번호 / latest / 0x해시)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		d, bs, _, err := openServices(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		num, hash, err := resolveBlock(bs, args[0])
		if err != nil {
			return err
		}
		header, err := bs.GetHeaderByHash(num, hash)
		if err != nil {
			return err
		}

		fmt.Printf("Number:       %d\n", num)
		fmt.Printf("Hash:         %s\n", hash.Hex())
		fmt.Printf("ParentHash:   %s\n", header.ParentHash.Hex())
		fmt.Printf("StateRoot:    %s\n", header.Root.Hex())
		fmt.Printf("TxHash:       %s\n", header.TxHash.Hex())
		fmt.Printf("ReceiptHash:  %s\n", header.ReceiptHash.Hex())
		fmt.Printf("UncleHash:    %s\n", header.UncleHash.Hex())
		fmt.Printf("Coinbase:     %s\n", header.Coinbase.Hex())
		fmt.Printf("Difficulty:   %s\n", header.Difficulty.String())
		fmt.Printf("GasLimit:     %d\n", header.GasLimit)
		fmt.Printf("GasUsed:      %d\n", header.GasUsed)
		fmt.Printf("Time:         %d\n", header.Time)
		fmt.Printf("Extra:        %x\n", header.Extra)
		if header.BaseFee != nil {
			fmt.Printf("BaseFee:      %s wei\n", header.BaseFee.String())
		}
		return nil
	},
}

// --- tx 커맨드 ---

var txCmd = &cobra.Command{
	Use:   "tx <hash>",
	Short: "트랜잭션 조회",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		txHash := common.HexToHash(args[0])
		d, bs, _, err := openServices(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		tx, blockNum, txIdx, err := bs.GetTransaction(txHash)
		if err != nil {
			return err
		}

		toStr := "(contract creation)"
		if tx.Recipient != nil {
			toStr = tx.Recipient.Hex()
		}

		fmt.Printf("Hash:         %s\n", args[0])
		fmt.Printf("BlockNumber:  %d\n", blockNum)
		fmt.Printf("TxIndex:      %d\n", txIdx)
		fmt.Printf("Nonce:        %d\n", tx.AccountNonce)
		fmt.Printf("To:           %s\n", toStr)
		fmt.Printf("Value:        %s wei\n", tx.Amount.String())
		fmt.Printf("GasLimit:     %d\n", tx.GasLimit)
		fmt.Printf("GasPrice:     %s wei\n", tx.Price.String())
		fmt.Printf("Data:         %x\n", tx.Payload)
		return nil
	},
}

// --- receipt 커맨드 ---

var receiptCmd = &cobra.Command{
	Use:   "receipt <txhash>",
	Short: "트랜잭션 receipt 조회",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		txHash := common.HexToHash(args[0])
		d, bs, _, err := openServices(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		receipt, err := bs.GetReceiptByTxHash(txHash)

		fmt.Printf("TxHash:            %s\n", args[0])
		if err != nil || receipt == nil {
			fmt.Printf("Status:            -\n")
			fmt.Printf("CumulativeGasUsed: -\n")
			fmt.Printf("Logs:              0개\n")
			fmt.Printf("(PebbleDB에 receipt 없음. ancient/freezer DB에 있을 수 있음)\n")
			return nil
		}

		status, ok := receipt.ReceiptStatus()
		statusStr := "-"
		if ok {
			if status == 1 {
				statusStr = "성공 (1)"
			} else {
				statusStr = "실패 (0)"
			}
		} else if len(receipt.PostStateOrStatus) > 0 {
			statusStr = "unknown (pre-Byzantium)"
		}

		fmt.Printf("Status:            %s\n", statusStr)
		fmt.Printf("CumulativeGasUsed: %d\n", receipt.CumulativeGasUsed)
		fmt.Printf("Logs:              %d개\n", len(receipt.Logs))
		for i, log := range receipt.Logs {
			fmt.Printf("  Log[%d] Address: %s\n", i, log.Address.Hex())
			for j, topic := range log.Topics {
				fmt.Printf("  Log[%d] Topic[%d]: %s\n", i, j, topic.Hex())
			}
		}
		return nil
	},
}

// --- account 커맨드 ---

var accountCmd = &cobra.Command{
	Use:   "account <address>",
	Short: "계정 상태 조회",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		addr := common.HexToAddress(args[0])
		d, _, ss, err := openServices(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		acc, err := ss.GetAccount(addr)
		if err != nil {
			return err
		}

		fmt.Printf("Address:     %s\n", addr.Hex())
		fmt.Printf("Nonce:       %d\n", acc.Nonce)
		fmt.Printf("Balance:     %s\n", service.BalanceToEther(acc.Balance))
		fmt.Printf("Balance(wei): %s\n", acc.Balance.String())
		fmt.Printf("StorageRoot: %s\n", acc.StorageRoot.Hex())
		fmt.Printf("CodeHash:    %x\n", acc.CodeHash)
		fmt.Printf("IsContract:  %v\n", acc.HasCode())
		return nil
	},
}

// --- storage 커맨드 ---

var storageCmd = &cobra.Command{
	Use:   "storage <address> <slot>",
	Short: "storage slot 값 조회",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		addr := common.HexToAddress(args[0])
		slot := common.HexToHash(args[1])
		d, _, ss, err := openServices(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		val, err := ss.GetStorage(addr, slot)
		if err != nil {
			return err
		}

		fmt.Printf("Address:  %s\n", addr.Hex())
		fmt.Printf("Slot:     %s\n", slot.Hex())
		fmt.Printf("Value:    0x%x\n", val)
		// big.Int로도 출력
		n := new(big.Int).SetBytes(val)
		fmt.Printf("Value(dec): %s\n", n.String())
		return nil
	},
}

// --- trie 커맨드 ---

var trieCmd = &cobra.Command{
	Use:   "trie <nodeHash>",
	Short: "trie 노드 조회 및 디코딩",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		nodeHash := common.HexToHash(args[0])
		d, _, ss, err := openServices(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		node, err := ss.GetTrieNode(nodeHash)
		if err != nil {
			return err
		}

		fmt.Printf("NodeHash:  %s\n", nodeHash.Hex())
		fmt.Printf("NodeType:  %s\n", node.Type.String())
		switch node.Type.String() {
		case "branch":
			for i, child := range node.Children {
				if len(child) > 0 {
					if i == 16 {
						fmt.Printf("  Value:   %x\n", child)
					} else {
						fmt.Printf("  Child[%x]: %x\n", i, child)
					}
				}
			}
		case "extension":
			fmt.Printf("  Key:     %x\n", node.Key)
			fmt.Printf("  Child:   %x\n", node.Value)
		case "leaf":
			fmt.Printf("  Key:     %x\n", node.Key)
			fmt.Printf("  Value:   %x\n", node.Value)
		}
		return nil
	},
}

// --- scan 커맨드 ---

var scanCmd = &cobra.Command{
	Use:   "scan <prefix>",
	Short: "hex prefix로 시작하는 key 목록 조회",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		prefix, err := hex.DecodeString(strings.TrimPrefix(args[0], "0x"))
		if err != nil {
			return fmt.Errorf("잘못된 hex prefix: %w", err)
		}
		d, err := openDB(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		result, err := d.ScanPrefix(prefix, 0, 50)
		if err != nil {
			return err
		}

		fmt.Printf("Prefix: %x\n", prefix)
		fmt.Printf("결과: %d개\n\n", len(result.Keys))
		for _, k := range result.Keys {
			keyType := layout.ParseKeyType(k)
			fmt.Printf("  [%s] %x\n", keyType, k)
		}
		if result.HasMore {
			fmt.Println("\n... 더 있음 (최대 50개 표시)")
		}
		return nil
	},
}

// --- get 커맨드 ---

var getCmd = &cobra.Command{
	Use:   "get <hexKey>",
	Short: "raw hex key로 DB 값 직접 조회",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key, err := hex.DecodeString(strings.TrimPrefix(args[0], "0x"))
		if err != nil {
			return fmt.Errorf("잘못된 hex key: %w", err)
		}
		d, err := openDB(mustGetDatadir(cmd))
		if err != nil {
			return err
		}
		defer d.Close()

		val, err := d.Get(key)
		if err != nil {
			return fmt.Errorf("조회 실패: %w", err)
		}

		fmt.Printf("Key:   %x\n", key)
		fmt.Printf("Type:  %s\n", layout.ParseKeyType(key))
		fmt.Printf("Value: %x\n", val)
		fmt.Printf("Length: %d bytes\n", len(val))
		return nil
	},
}

// --- 헬퍼 함수 ---

func mustGetDatadir(cmd *cobra.Command) string {
	// 플래그 또는 첫 번째 인자
	if v, err := cmd.Flags().GetString("datadir"); err == nil && v != "" {
		return v
	}
	// 환경 변수 폴백
	if v := os.Getenv("GETH_DATADIR"); v != "" {
		return v
	}
	fmt.Fprintln(os.Stderr, "--datadir 플래그 또는 GETH_DATADIR 환경변수를 설정하세요")
	os.Exit(1)
	return ""
}

func openDB(datadir string) (*db.DB, error) {
	return db.Open(datadir)
}

func openServices(datadir string) (*db.DB, *service.BlockService, *service.StateService, error) {
	d, err := db.Open(datadir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("DB 열기 실패: %w", err)
	}
	bs := service.NewBlockService(d)
	ss := service.NewStateService(d, bs)
	return d, bs, ss, nil
}

func parseBlockNum(s string) (uint64, error) {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("잘못된 블록 번호: %s", s)
	}
	return n, nil
}

// resolveBlock은 번호 / "latest" / 블록 해시 중 하나를 받아 블록 번호와 해시를 반환한다.
func resolveBlock(bs *service.BlockService, arg string) (uint64, common.Hash, error) {
	arg = strings.TrimSpace(arg)
	switch {
	case arg == "latest":
		num, err := bs.GetLatestBlockNumber()
		if err != nil {
			return 0, common.Hash{}, err
		}
		hash, err := bs.GetCanonicalHash(num)
		return num, hash, err

	case strings.HasPrefix(arg, "0x") || len(arg) == 64:
		if !strings.HasPrefix(arg, "0x") {
			arg = "0x" + arg
		}
		targetHash := common.HexToHash(arg)
		fmt.Fprintln(os.Stderr, "블록 해시 탐색 중 (최근 100000 블록)...")
		num, err := bs.FindBlockByHash(targetHash, 100000)
		if err != nil {
			return 0, common.Hash{}, err
		}
		return num, targetHash, nil

	default:
		num, err := parseBlockNum(arg)
		if err != nil {
			return 0, common.Hash{}, err
		}
		hash, err := bs.GetCanonicalHash(num)
		return num, hash, err
	}
}

func init() {
	for _, cmd := range []*cobra.Command{blockCmd, headerCmd, txCmd, receiptCmd, accountCmd, storageCmd, trieCmd, scanCmd, getCmd} {
		cmd.Flags().String("datadir", "", "Geth 데이터 디렉토리 (chaindata 포함)")
	}
}
