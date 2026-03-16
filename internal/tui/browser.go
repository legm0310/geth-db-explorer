package tui

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/dev4/geth-db-explorer/internal/decode"
	"github.com/dev4/geth-db-explorer/internal/trie"
	"github.com/ethereum/go-ethereum/common"
)

// 스타일 정의
var (
	borderStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder())

	activeStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("39"))

	inactiveStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("240"))

	selectedItemStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("39")).
				Bold(true)

	normalItemStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("250"))

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39")).
			MarginBottom(1)

	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")).
			Height(1)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))

	searchActiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("226")).
				Bold(true)

	searchIdleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))
)

// renderLeft는 좌측 패널을 렌더링한다.
func (m *Model) renderLeft(width int) string {
	innerW := width - 2 // border 제외
	if innerW < 1 {
		innerW = 1
	}

	var sb strings.Builder
	sb.WriteString(titleStyle.Render("Data Type") + "\n")

	for i, label := range m.dataTypes {
		// DB Inspect 앞 구분선
		if i == dataTypeSeparatorBefore {
			sb.WriteString(helpStyle.Render(strings.Repeat("─", innerW)) + "\n")
		}

		line := fmt.Sprintf("  %s", label)
		if i == m.selectedType {
			prefix := "▶ "
			if m.activePanel == PanelLeft {
				line = selectedItemStyle.Render(prefix + label)
			} else {
				line = normalItemStyle.Foreground(lipgloss.Color("39")).Render(prefix + label)
			}
		} else {
			line = normalItemStyle.Render("  " + label)
		}
		// width 맞추기
		if len([]rune(line)) < innerW {
			line = line + strings.Repeat(" ", innerW-len([]rune(label))-4)
		}
		sb.WriteString(line + "\n")
	}

	content := sb.String()
	style := inactiveStyle
	if m.activePanel == PanelLeft {
		style = activeStyle
	}

	return style.Width(width).Height(m.height - 2).Render(content)
}

// renderCenter는 중앙 패널을 렌더링한다.
func (m *Model) renderCenter(width int) string {
	var sb strings.Builder

	title := dataTypeLabels[m.selectedType]
	sb.WriteString(titleStyle.Render(title) + "\n")

	// 검색창: 센터 패널 포커스 시 항상 입력 가능
	hint := searchHintFor(DataType(m.selectedType))
	if m.activePanel == PanelCenter {
		runes := []rune(m.searchInput)
		cursor := m.searchCursor
		if cursor > len(runes) {
			cursor = len(runes)
		}
		before := string(runes[:cursor])
		after := string(runes[cursor:])
		if m.searchInput != "" {
			sb.WriteString(searchActiveStyle.Render(fmt.Sprintf("▶ %s█%s", before, after)) + "\n\n")
		} else {
			sb.WriteString(searchActiveStyle.Render("▶ █") +
				helpStyle.Render(" "+hint) + "\n\n")
		}
	} else {
		if m.searchInput != "" {
			sb.WriteString(searchIdleStyle.Render(fmt.Sprintf("  %s", m.searchInput)) + "\n\n")
		} else {
			sb.WriteString(searchIdleStyle.Render("  "+hint) + "\n\n")
		}
	}

	// 로딩 중 표시
	if len(m.centerItems) == 0 && m.statusMsg != "" {
		sb.WriteString(helpStyle.Render(m.statusMsg))
		style := inactiveStyle
		if m.activePanel == PanelCenter {
			style = activeStyle
		}
		return style.Width(width).Height(m.height - 2).Render(sb.String())
	}

	visible := m.pageSize
	if visible > m.height-6 {
		visible = m.height - 6
	}

	for i := 0; i < visible; i++ {
		idx := m.centerOffset + i
		if idx >= len(m.centerItems) {
			break
		}
		item := m.centerItems[idx]
		label := item.Extra
		if label == "" {
			label = item.Label
		}
		if label == "" {
			label = item.Key
		}
		if len(label) > width-4 {
			label = label[:width-4] + "..."
		}

		isSep := strings.HasPrefix(item.Key, "inspect:sep:")
		if isSep {
			sb.WriteString(helpStyle.Render("  "+label) + "\n")
		} else if i == m.centerCursor && m.activePanel == PanelCenter {
			sb.WriteString(selectedItemStyle.Render("▶ "+label) + "\n")
		} else {
			sb.WriteString(normalItemStyle.Render("  "+label) + "\n")
		}
	}

	// 페이지 정보
	if len(m.centerItems) > 0 {
		total := len(m.centerItems)
		page := m.centerOffset/m.pageSize + 1
		maxPage := (total + m.pageSize - 1) / m.pageSize
		more := ""
		if m.centerHasMore {
			more = "+"
		}
		sb.WriteString(fmt.Sprintf("\n[%d/%d%s 페이지, 총 %d%s개]  ↓: 더 보기", page, maxPage, more, total, more))
	}

	style := inactiveStyle
	if m.activePanel == PanelCenter {
		style = activeStyle
	}

	return style.Width(width).Height(m.height - 2).Render(sb.String())
}

// renderRight는 우측 패널을 렌더링한다.
func (m *Model) renderRight(width int) string {
	var sb strings.Builder

	sb.WriteString(titleStyle.Render("Detail") + "\n")
	if m.rightContent == "" {
		sb.WriteString(helpStyle.Render("항목을 선택하면 여기에 상세 정보가 표시됩니다."))
	} else {
		sb.WriteString(m.rightContent)
	}

	style := inactiveStyle
	if m.activePanel == PanelRight {
		style = activeStyle
	}

	return style.Width(width).Height(m.height - 2).Render(sb.String())
}

// renderStatus는 하단 상태 바를 렌더링한다.
func (m *Model) renderStatus() string {
	if m.statusMsg != "" {
		return statusStyle.Render(m.statusMsg)
	}
	if m.hasPrevState {
		return statusStyle.Render("ESC: 목록으로 돌아가기  ↑↓: 이동  Enter: 선택  q: 종료")
	}
	help := "Tab: 패널이동  ↑↓: 이동  []: 페이지이동  Enter: 선택  q: 종료"
	return helpStyle.Width(m.width).Render(help)
}

// formatHeader는 BlockHeader를 출력 문자열로 변환한다.
func formatHeader(num uint64, hash common.Hash, h *decode.BlockHeader) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Number:       %d\n", num))
	sb.WriteString(fmt.Sprintf("Hash:         %s\n", hash.Hex()))
	sb.WriteString(fmt.Sprintf("ParentHash:   %s\n", h.ParentHash.Hex()))
	sb.WriteString(fmt.Sprintf("UncleHash:    %s\n", h.UncleHash.Hex()))
	sb.WriteString(fmt.Sprintf("Coinbase:     %s\n", h.Coinbase.Hex()))
	sb.WriteString(fmt.Sprintf("StateRoot:    %s\n", h.Root.Hex()))
	sb.WriteString(fmt.Sprintf("TxRoot:       %s\n", h.TxHash.Hex()))
	sb.WriteString(fmt.Sprintf("ReceiptRoot:  %s\n", h.ReceiptHash.Hex()))
	sb.WriteString(fmt.Sprintf("Difficulty:   %s\n", h.Difficulty.String()))
	sb.WriteString(fmt.Sprintf("GasLimit:     %d\n", h.GasLimit))
	sb.WriteString(fmt.Sprintf("GasUsed:      %d\n", h.GasUsed))
	sb.WriteString(fmt.Sprintf("Time:         %d\n", h.Time))
	sb.WriteString(fmt.Sprintf("Extra:        %x\n", h.Extra))
	if h.BaseFee != nil {
		sb.WriteString(fmt.Sprintf("BaseFee:      %s\n", h.BaseFee.String()))
	}
	return sb.String()
}

// formatBlockWithTxs는 블록 헤더와 트랜잭션 해시 목록을 출력 문자열로 변환한다.
func formatBlockWithTxs(num uint64, hash common.Hash, h *decode.BlockHeader, body *decode.BlockBody) string {
	var sb strings.Builder
	sb.WriteString(formatHeader(num, hash, h))
	if body == nil || len(body.Transactions) == 0 {
		sb.WriteString("\nTransactions: 0\n")
		return sb.String()
	}
	sb.WriteString(fmt.Sprintf("\nTransactions: %d\n", len(body.Transactions)))
	for i, tx := range body.Transactions {
		sb.WriteString(fmt.Sprintf("Tx[%d]: %s\n", i, tx.Hash().Hex()))
	}
	return sb.String()
}

// formatTx는 Transaction을 출력 문자열로 변환한다.
func formatTx(hash common.Hash, blockNum, txIdx uint64, tx *decode.Transaction) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Hash:        %s\n", hash.Hex()))
	sb.WriteString(fmt.Sprintf("BlockNumber: %d\n", blockNum))
	sb.WriteString(fmt.Sprintf("TxIndex:     %d\n", txIdx))
	sb.WriteString(fmt.Sprintf("Nonce:       %d\n", tx.AccountNonce))
	if from, err := tx.RecoverSender(); err == nil {
		sb.WriteString(fmt.Sprintf("From:        %s\n", from.Hex()))
	} else {
		sb.WriteString(fmt.Sprintf("From:        (복구 실패: %v)\n", err))
	}
	if tx.Recipient != nil {
		sb.WriteString(fmt.Sprintf("To:          %s\n", tx.Recipient.Hex()))
	} else {
		sb.WriteString("To:          (contract creation)\n")
	}
	sb.WriteString(fmt.Sprintf("Value:       %s wei\n", tx.Amount.String()))
	sb.WriteString(fmt.Sprintf("GasLimit:    %d\n", tx.GasLimit))
	sb.WriteString(fmt.Sprintf("GasPrice:    %s wei\n", tx.Price.String()))
	if len(tx.Payload) > 0 {
		preview := tx.Payload
		if len(preview) > 32 {
			preview = preview[:32]
		}
		sb.WriteString(fmt.Sprintf("Data:        %x... (%d bytes)\n", preview, len(tx.Payload)))
	} else {
		sb.WriteString("Data:        (empty)\n")
	}
	return sb.String()
}

// formatTrieNode는 TrieNode를 출력 문자열로 변환한다.
func formatTrieNode(hash common.Hash, node *trie.TrieNode) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Hash:  %s\n", hash.Hex()))
	sb.WriteString(fmt.Sprintf("Type:  %s\n\n", node.Type.String()))
	switch node.Type {
	case trie.NodeTypeBranch:
		for i, child := range node.Children {
			if len(child) == 0 {
				continue
			}
			if i == 16 {
				sb.WriteString(fmt.Sprintf("Value:     %x\n", child))
			} else {
				sb.WriteString(fmt.Sprintf("Child[%x]:  %x\n", i, child))
			}
		}
	case trie.NodeTypeExtension:
		sb.WriteString(fmt.Sprintf("Key:   %x\n", node.Key))
		sb.WriteString(fmt.Sprintf("Child: %x\n", node.Value))
	case trie.NodeTypeLeaf:
		sb.WriteString(fmt.Sprintf("Key:   %x\n", node.Key))
		sb.WriteString(fmt.Sprintf("Value: %x\n\n", node.Value))
		sb.WriteString(decodeLeafValue(node.Value))
	}
	return sb.String()
}

// decodeLeafValue는 leaf 노드의 value를 해석한다.
// AccountState(state trie) 또는 storage value(storage trie) 두 경우를 시도한다.
func decodeLeafValue(val []byte) string {
	if len(val) == 0 {
		return "[Empty Value]\n"
	}

	// 1. AccountState 시도 (state trie leaf: RLP([nonce, balance, storageRoot, codeHash]))
	if acc, err := decode.DecodeAccountState(val); err == nil {
		var sb strings.Builder
		sb.WriteString("[Decoded: AccountState]\n")
		sb.WriteString(fmt.Sprintf("  Nonce:       %d\n", acc.Nonce))
		sb.WriteString(fmt.Sprintf("  Balance:     %s wei\n", acc.Balance.String()))
		sb.WriteString(fmt.Sprintf("  StorageRoot: %s\n", acc.StorageRoot.Hex()))
		sb.WriteString(fmt.Sprintf("  CodeHash:    %x\n", acc.CodeHash))
		if acc.HasCode() {
			sb.WriteString("  (Contract)\n")
		}
		return sb.String()
	}

	// 2. storage value: big-endian uint256으로 해석
	n := new(big.Int).SetBytes(val)
	return fmt.Sprintf("[Decoded: Storage Value]\n  Uint256: %s\n  Hex:     0x%x\n", n.String(), val)
}

// searchHintFor는 데이터 타입별 검색창 힌트 문자열을 반환한다.
func searchHintFor(dt DataType) string {
	switch dt {
	case DataTypeBlocks:
		return "블록번호 / latest / 0x해시 / :페이지번호"
	case DataTypeTransactions:
		return "0x tx해시 / :페이지번호"
	case DataTypeAccounts:
		return "0x 주소"
	case DataTypeTrie:
		return "0x nodeHash"
	default:
		return "입력 후 Enter"
	}
}

// borderStyle은 unused 변수 오류 방지용 참조
var _ = borderStyle
