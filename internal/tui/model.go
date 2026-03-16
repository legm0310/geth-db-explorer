package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"geth-db-explorer/internal/db"
	"geth-db-explorer/internal/decode"
	"geth-db-explorer/internal/layout"
	"geth-db-explorer/internal/service"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ethereum/go-ethereum/common"
)

// Panel은 현재 포커스된 패널이다.
type Panel int

const (
	PanelLeft   Panel = iota
	PanelCenter
	PanelRight
)

// DataType은 좌측 패널의 데이터 타입이다.
type DataType int

const (
	DataTypeBlocks DataType = iota
	DataTypeTransactions
	DataTypeAccounts
	DataTypeTrie
	DataTypeCanonical
	DataTypeHeadPointers
	DataTypeDBInspect // 구분선 아래 항목
)

var dataTypeLabels = []string{
	"blocks",
	"transactions",
	"accounts",
	"trie",
	"canonical chain",
	"head pointer",
	"DB Inspect",
}

// dataTypeSeparatorBefore는 해당 인덱스 앞에 구분선을 표시한다.
const dataTypeSeparatorBefore = int(DataTypeDBInspect)

// CenterItem은 중앙 패널의 항목이다.
// Extra가 있으면 center에 Extra를 표시하고 right에 Label을 표시한다.
// Extra가 없으면 center/right 모두 Label을 표시한다.
type CenterItem struct {
	Key   string
	Label string
	Extra string // center 패널 표시용 (없으면 Label 사용)
}

// Model은 TUI의 메인 Bubbletea 모델이다.
type Model struct {
	db          *db.DB
	blockSvc    *service.BlockService
	stateSvc    *service.StateService
	ancientPath string // ancient freezer 디렉토리 경로

	// 레이아웃
	width  int
	height int

	// 패널 상태
	activePanel Panel

	// 좌측 패널
	dataTypes    []string
	selectedType int

	// 중앙 패널
	centerItems      []CenterItem
	centerCursor     int
	centerOffset     int
	pageSize         int
	centerLoadOffset int  // 다음 DB 로드 위치 (blocks: 블록 번호, txs: 스캔 오프셋)
	centerHasMore    bool // 추가 로드 가능 여부

	// 우측 패널
	rightContent string

	// 검색 입력 (센터 패널 포커스 시 항상 활성)
	searchInput  string
	searchCursor int // rune 단위 커서 위치

	// 현재 center에 로드된 데이터 타입 (-1: 미로드)
	loadedType int

	// 드릴다운 이전 center 상태 (ESC로 복원)
	prevItems      []CenterItem
	prevOffset     int
	prevCursor     int
	prevLoadOffset int
	prevHasMore    bool
	prevLoadedType int
	hasPrevState   bool

	// 상태 메시지
	statusMsg string
}

// NewModel은 새로운 TUI 모델을 생성한다.
func NewModel(d *db.DB, bs *service.BlockService, ss *service.StateService, ancientPath string) *Model {
	return &Model{
		db:           d,
		blockSvc:     bs,
		stateSvc:     ss,
		ancientPath:  ancientPath,
		dataTypes:    dataTypeLabels,
		activePanel:  PanelLeft,
		pageSize:     20,
		loadedType:   -1,
	}
}

// Init은 Bubbletea 초기화 커맨드를 반환한다.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.SetWindowTitle("Geth DB Explorer"),
		tea.EnableBracketedPaste,
	)
}

// Update는 메시지를 처리하고 모델을 갱신한다.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		if m.activePanel == PanelCenter {
			return m.updateCenterInput(msg)
		}
		return m.updateNavigation(msg)

	case loadedMsg:
		m.centerItems = msg.items
		m.centerLoadOffset = msg.loadOffset
		m.centerHasMore = msg.hasMore
		m.centerCursor = 0
		m.centerOffset = 0
		m.searchInput = ""
		m.searchCursor = 0
		m.rightContent = ""
		m.statusMsg = ""
		// 새 데이터 타입 로드 시 이전 드릴다운 상태 초기화
		m.hasPrevState = false
		m.prevItems = nil

	case appendedMsg:
		if len(msg.items) > 0 {
			m.centerOffset = len(m.centerItems) // 새로 로드된 페이지로 이동
			m.centerItems = append(m.centerItems, msg.items...)
			m.centerCursor = 0
		}
		m.centerLoadOffset = msg.loadOffset
		m.centerHasMore = msg.hasMore
		m.statusMsg = ""

	case jumpOffsetMsg:
		if msg.offset < len(m.centerItems) {
			m.centerOffset = msg.offset
			m.centerCursor = 0
		}
		m.searchInput = ""
		m.searchCursor = 0
		m.statusMsg = ""

	case blockLoadedMsg:
		// 현재 center 상태 저장 (ESC로 복원 가능)
		m.prevItems = m.centerItems
		m.prevOffset = m.centerOffset
		m.prevCursor = m.centerCursor
		m.prevLoadOffset = m.centerLoadOffset
		m.prevHasMore = m.centerHasMore
		m.prevLoadedType = m.loadedType
		m.hasPrevState = true
		// tx 목록으로 교체
		m.rightContent = msg.headerContent
		m.centerItems = msg.txItems
		m.centerLoadOffset = 0
		m.centerHasMore = false
		m.centerCursor = 0
		m.centerOffset = 0
		m.searchInput = ""
		m.searchCursor = 0
		m.statusMsg = ""

	case detailMsg:
		m.rightContent = msg.content

	case errMsg:
		m.statusMsg = fmt.Sprintf("오류: %s", msg.err)
	}

	return m, nil
}

// updateCenterInput은 센터 패널 포커스 시 모든 키 입력을 처리한다.
func (m *Model) updateCenterInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	r := []rune(m.searchInput)

	// 붙여넣기: 커서 위치에 삽입
	if msg.Paste {
		inserted := []rune(string(msg.Runes))
		newR := make([]rune, 0, len(r)+len(inserted))
		newR = append(newR, r[:m.searchCursor]...)
		newR = append(newR, inserted...)
		newR = append(newR, r[m.searchCursor:]...)
		m.searchInput = string(newR)
		m.searchCursor += len(inserted)
		return m, nil
	}

	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "tab":
		// Center → Right
		m.activePanel = PanelRight

	case "left":
		if m.searchCursor > 0 {
			m.searchCursor--
		} else if len(r) == 0 {
			m.activePanel = PanelLeft
		}

	case "right":
		if m.searchCursor < len(r) {
			m.searchCursor++
		} else if len(r) == 0 {
			m.activePanel = PanelRight
		}

	case "up", "ctrl+p":
		m.moveCursorUp()

	case "down", "ctrl+n":
		return m.handleCursorDown()

	case "pgup", "ctrl+u", "[":
		m.pageUp()

	case "pgdn", "ctrl+d", "]":
		return m.handlePageDown()

	case "enter":
		if m.searchInput != "" {
			cmd := m.handleSearchInput(m.searchInput)
			return m, cmd
		}
		return m.selectCenterItem()

	case "esc":
		if m.hasPrevState {
			// 이전 블록 목록 상태로 복원
			m.centerItems = m.prevItems
			m.centerOffset = m.prevOffset
			m.centerCursor = m.prevCursor
			m.centerLoadOffset = m.prevLoadOffset
			m.centerHasMore = m.prevHasMore
			m.loadedType = m.prevLoadedType
			m.hasPrevState = false
			m.rightContent = ""
		} else {
			m.searchInput = ""
			m.searchCursor = 0
		}

	case "backspace":
		if m.searchCursor > 0 {
			newR := make([]rune, 0, len(r)-1)
			newR = append(newR, r[:m.searchCursor-1]...)
			newR = append(newR, r[m.searchCursor:]...)
			m.searchInput = string(newR)
			m.searchCursor--
		}

	case "delete":
		if m.searchCursor < len(r) {
			newR := make([]rune, 0, len(r)-1)
			newR = append(newR, r[:m.searchCursor]...)
			newR = append(newR, r[m.searchCursor+1:]...)
			m.searchInput = string(newR)
		}

	case "home", "ctrl+a":
		m.searchCursor = 0

	case "end", "ctrl+e":
		m.searchCursor = len(r)

	default:
		if len(msg.Runes) > 0 {
			inserted := msg.Runes
			newR := make([]rune, 0, len(r)+len(inserted))
			newR = append(newR, r[:m.searchCursor]...)
			newR = append(newR, inserted...)
			newR = append(newR, r[m.searchCursor:]...)
			m.searchInput = string(newR)
			m.searchCursor += len(inserted)
		}
	}
	return m, nil
}

func (m *Model) updateNavigation(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "tab":
		// Left → Center (데이터 로드), Right → Left
		if m.activePanel == PanelLeft {
			return m.handleSelect()
		}
		m.activePanel = PanelLeft

	case "left", "h":
		if m.activePanel > PanelLeft {
			m.activePanel--
		}

	case "right", "l":
		// Left → Center는 Enter와 동일하게 데이터 로드
		if m.activePanel == PanelLeft {
			return m.handleSelect()
		}
		if m.activePanel < PanelRight {
			m.activePanel++
		}

	case "up", "k":
		m.moveCursorUp()

	case "down", "j":
		return m.handleCursorDown()

	case "enter", " ":
		return m.handleSelect()

	case "pgup", "ctrl+u":
		m.pageUp()

	case "pgdn", "ctrl+d":
		return m.handlePageDown()
	}

	return m, nil
}

func (m *Model) moveCursorUp() {
	switch m.activePanel {
	case PanelLeft:
		if m.selectedType > 0 {
			m.selectedType--
		}
	case PanelCenter:
		if m.centerCursor > 0 {
			m.centerCursor--
		} else if m.centerOffset > 0 {
			m.centerOffset--
		}
	}
}

func (m *Model) moveCursorDown() {
	if m.activePanel == PanelLeft {
		if m.selectedType < len(m.dataTypes)-1 {
			m.selectedType++
		}
	}
}

// handleCursorDown은 센터 패널 Down 키를 처리한다.
// 목록 끝에 도달하면 추가 데이터를 자동으로 로드한다.
func (m *Model) handleCursorDown() (tea.Model, tea.Cmd) {
	if m.activePanel != PanelCenter {
		m.moveCursorDown()
		return m, nil
	}

	total := len(m.centerItems)
	maxVisible := m.pageSize

	// 현재 visible 영역에서 커서 이동
	if m.centerCursor < maxVisible-1 && m.centerOffset+m.centerCursor < total-1 {
		m.centerCursor++
		return m, nil
	}

	// 로드된 목록 내에서 스크롤
	if m.centerOffset+maxVisible < total {
		m.centerOffset++
		return m, nil
	}

	// 목록 끝: 추가 데이터 로드
	if m.centerHasMore {
		m.statusMsg = "로드 중..."
		return m, m.loadMoreItems()
	}

	return m, nil
}

func (m *Model) pageUp() {
	if m.centerOffset > m.pageSize {
		m.centerOffset -= m.pageSize
	} else {
		m.centerOffset = 0
	}
	m.centerCursor = 0
}

// handlePageDown은 한 페이지씩 이동하거나 추가 데이터를 로드한다.
func (m *Model) handlePageDown() (tea.Model, tea.Cmd) {
	nextOffset := m.centerOffset + m.pageSize
	if nextOffset < len(m.centerItems) {
		m.centerOffset = nextOffset
		m.centerCursor = 0
		return m, nil
	}
	if m.centerHasMore {
		m.statusMsg = "로드 중..."
		return m, m.loadMoreItems()
	}
	return m, nil
}

// loadMoreItems는 현재 데이터 타입의 다음 페이지를 DB에서 로드한다.
func (m *Model) loadMoreItems() tea.Cmd {
	dt := DataType(m.selectedType)
	offset := m.centerLoadOffset
	bs := m.blockSvc
	return func() tea.Msg {
		switch dt {
		case DataTypeBlocks:
			items, nextLoad, hasMore := blockPage(bs, offset, 20)
			return appendedMsg{items: items, loadOffset: nextLoad, hasMore: hasMore}
		}
		return appendedMsg{}
	}
}

func (m *Model) handleSelect() (tea.Model, tea.Cmd) {
	if m.activePanel == PanelLeft {
		m.activePanel = PanelCenter
		m.searchInput = ""
		m.searchCursor = 0
		// 같은 타입이 이미 로드돼 있으면 재로드 없이 이동만
		if m.selectedType == m.loadedType {
			return m, nil
		}
		m.loadedType = m.selectedType
		// 로딩 플레이스홀더 표시
		m.centerItems = nil
		m.centerOffset = 0
		m.centerCursor = 0
		m.rightContent = ""
		if DataType(m.selectedType) == DataTypeDBInspect {
			m.statusMsg = "DB 통계 카운팅 중... (시간이 걸릴 수 있습니다)"
		} else {
			m.statusMsg = "로드 중..."
		}
		return m, m.loadDataType(DataType(m.selectedType))
	}
	return m, nil
}

func (m *Model) selectCenterItem() (tea.Model, tea.Cmd) {
	if len(m.centerItems) == 0 {
		return m, nil
	}
	idx := m.centerOffset + m.centerCursor
	if idx >= len(m.centerItems) {
		return m, nil
	}
	item := m.centerItems[idx]
	// 블록 항목: tx 목록 표시 (이전 상태 저장 후 교체)
	if strings.HasPrefix(item.Key, "block:") {
		return m, m.loadBlockDetail(item.Key[6:])
	}
	return m, m.loadDetail(item)
}

func (m *Model) handleSearchInput(input string) tea.Cmd {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil
	}

	// :N → 페이지 N으로 이동
	if strings.HasPrefix(input, ":") {
		var page int
		fmt.Sscanf(input[1:], "%d", &page)
		if page > 0 {
			m.searchInput = ""
			m.searchCursor = 0
			return m.gotoPageCmd(page)
		}
	}

	switch DataType(m.selectedType) {
	case DataTypeBlocks:
		return m.loadBlockDetail(input)
	case DataTypeTransactions:
		return m.loadTxDetail(input)
	case DataTypeAccounts:
		return m.loadAccountDetail(input)
	case DataTypeTrie:
		return m.loadTrieDetail(input)
	default:
		m.statusMsg = fmt.Sprintf("'%s' 타입은 검색을 지원하지 않습니다", dataTypeLabels[m.selectedType])
		return nil
	}
}

// gotoPageCmd는 특정 페이지로 이동한다.
func (m *Model) gotoPageCmd(page int) tea.Cmd {
	dt := DataType(m.selectedType)
	pageSize := m.pageSize
	bs := m.blockSvc

	// transactions: 전체 데이터가 메모리에 있으므로 offset 점프
	if dt == DataTypeTransactions {
		offset := (page - 1) * pageSize
		return func() tea.Msg {
			return jumpOffsetMsg{offset}
		}
	}

	return func() tea.Msg {
		switch dt {
		case DataTypeBlocks:
			latest, err := bs.GetLatestBlockNumber()
			if err != nil {
				return errMsg{err}
			}
			fromBlock := int(latest) - (page-1)*pageSize
			if fromBlock < 0 {
				return errMsg{fmt.Errorf("페이지 %d는 범위를 초과합니다 (최대 %d페이지)", page, int(latest)/pageSize+1)}
			}
			items, nextLoad, hasMore := blockPage(bs, fromBlock, pageSize)
			return loadedMsg{items: items, loadOffset: nextLoad, hasMore: hasMore}

		default:
			return errMsg{fmt.Errorf("이 타입은 페이지 이동을 지원하지 않습니다")}
		}
	}
}

// View는 전체 TUI를 렌더링한다.
func (m *Model) View() string {
	if m.width == 0 {
		return "로딩 중..."
	}

	leftW := 20
	rightW := (m.width - leftW) / 2
	centerW := m.width - leftW - rightW

	left := m.renderLeft(leftW)
	center := m.renderCenter(centerW)
	right := m.renderRight(rightW)

	main := lipgloss.JoinHorizontal(lipgloss.Top, left, center, right)
	status := m.renderStatus()
	return lipgloss.JoinVertical(lipgloss.Left, main, status)
}

// --- 메시지 타입 ---

type loadedMsg struct {
	items      []CenterItem
	loadOffset int
	hasMore    bool
}
type appendedMsg struct {
	items      []CenterItem
	loadOffset int
	hasMore    bool
}
type blockLoadedMsg struct {
	headerContent string
	txItems       []CenterItem
}
type detailMsg struct{ content string }
type jumpOffsetMsg struct{ offset int }
type errMsg struct{ err error }

// --- 데이터 로딩 ---

func (m *Model) loadDataType(dt DataType) tea.Cmd {
	return func() tea.Msg {
		switch dt {
		case DataTypeHeadPointers:
			items, err := m.fetchHeadPointers()
			if err != nil {
				return errMsg{err}
			}
			return loadedMsg{items: items}

		case DataTypeCanonical:
			items, err := m.fetchCanonicalChain()
			if err != nil {
				return errMsg{err}
			}
			return loadedMsg{items: items}

		case DataTypeBlocks:
			latest, err := m.blockSvc.GetLatestBlockNumber()
			if err != nil {
				return errMsg{err}
			}
			items, nextLoad, hasMore := blockPage(m.blockSvc, int(latest), 20)
			return loadedMsg{items: items, loadOffset: nextLoad, hasMore: hasMore}

		case DataTypeTransactions:
			items, truncated := allTxsSorted(m.db, 10000)
			msg := loadedMsg{items: items}
			if truncated {
				msg.hasMore = false // 이미 최대치 로드, 표시만
			}
			return msg

		case DataTypeAccounts:
			items := accountItems(m.db, 20)
			return loadedMsg{items: items}

		case DataTypeDBInspect:
			items := dbInspectItems(m.db, m.ancientPath)
			return loadedMsg{items: items}

		default:
			return loadedMsg{}
		}
	}
}

// blockPage는 fromBlock부터 역순으로 n개 블록 목록을 반환한다.
// loadOffset은 다음 페이지의 시작 블록 번호이다.
func blockPage(bs *service.BlockService, fromBlock int, n int) (items []CenterItem, loadOffset int, hasMore bool) {
	for i := 0; i < n; i++ {
		num := fromBlock - i
		if num < 0 {
			break
		}
		hash, err := bs.GetCanonicalHash(uint64(num))
		if err != nil {
			// ancient DB에 있는 블록: 해시 없이 번호만 표시
			items = append(items, CenterItem{
				Key:   fmt.Sprintf("block:%d", num),
				Label: fmt.Sprintf("#%-7d (ancient)", num),
			})
			continue
		}
		items = append(items, CenterItem{
			Key:   fmt.Sprintf("block:%d", num),
			Label: fmt.Sprintf("#%-7d %s...", num, hash.Hex()[:18]),
		})
	}
	loadOffset = fromBlock - n
	hasMore = loadOffset >= 0
	return
}

// txEntry는 정렬을 위한 tx 정보이다.
type txEntry struct {
	hash     common.Hash
	blockNum uint64
}

// allTxsSorted는 tx lookup 전체를 로드해 블록 번호 내림차순으로 정렬한 목록을 반환한다.
// max를 초과하는 항목이 있으면 truncated=true.
func allTxsSorted(d *db.DB, max int) (items []CenterItem, truncated bool) {
	result, err := d.ScanPrefix([]byte{0x6c}, 0, max+1)
	if err != nil {
		return
	}
	truncated = result.HasMore

	var entries []txEntry
	for i, key := range result.Keys {
		if len(key) != 33 {
			continue
		}
		hash := common.BytesToHash(key[1:])
		blockNum := decodeTrimmedUint64(result.Values[i])
		entries = append(entries, txEntry{hash, blockNum})
	}

	// 전역 정렬: 블록 번호 내림차순
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].blockNum > entries[j].blockNum
	})

	for _, e := range entries {
		items = append(items, CenterItem{
			Key:   "tx:" + e.hash.Hex(),
			Label: fmt.Sprintf("#%-7d %s...", e.blockNum, e.hash.Hex()[:16]),
		})
	}
	return
}

// decodeTrimmedUint64는 leading zero가 제거된 big-endian 바이트를 uint64로 변환한다.
func decodeTrimmedUint64(data []byte) uint64 {
	var n uint64
	for _, b := range data {
		n = n<<8 | uint64(b)
	}
	return n
}

// accountItems는 snapshot account prefix를 스캔하여 n개를 반환한다.
func accountItems(d *db.DB, n int) []CenterItem {
	result, err := d.ScanPrefix([]byte{0x61}, 0, n)
	if err != nil {
		return nil
	}
	var items []CenterItem
	for _, key := range result.Keys {
		if len(key) == 33 {
			hash := common.BytesToHash(key[1:])
			items = append(items, CenterItem{
				Key:   "account-hash:" + hash.Hex(),
				Label: hash.Hex(),
			})
		}
	}
	return items
}

func (m *Model) fetchHeadPointers() ([]CenterItem, error) {
	keys := []struct{ label, keyName string }{
		{"LastBlock", "head-block"},
		{"LastHeader", "head-header"},
		{"LastFast", "head-fast"},
	}
	var items []CenterItem
	for _, k := range keys {
		items = append(items, CenterItem{Key: k.keyName, Label: k.label})
	}
	return items, nil
}

func (m *Model) fetchCanonicalChain() ([]CenterItem, error) {
	headHash, err := m.blockSvc.GetHeadBlock()
	if err != nil {
		return nil, err
	}
	items := []CenterItem{
		{Key: headHash.Hex(), Label: fmt.Sprintf("Head: %s...", headHash.Hex()[:16])},
	}
	return items, nil
}

func (m *Model) loadDetail(item CenterItem) tea.Cmd {
	return func() tea.Msg {
		content, err := m.fetchDetail(item)
		if err != nil {
			return errMsg{err}
		}
		return detailMsg{content}
	}
}

func (m *Model) fetchDetail(item CenterItem) (string, error) {
	// DB Inspect 항목: Label에 상세 설명 포함
	if strings.HasPrefix(item.Key, "inspect:") {
		return item.Label, nil
	}

	// 블록 내 트랜잭션 항목
	if strings.HasPrefix(item.Key, "tx:") {
		txHash := common.HexToHash(item.Key[3:])
		tx, blockNum, txIdx, err := m.blockSvc.GetTransaction(txHash)
		if err != nil {
			return "", err
		}
		return formatTx(txHash, blockNum, txIdx, tx), nil
	}

	// snapshot 계정 해시 항목
	if strings.HasPrefix(item.Key, "account-hash:") {
		accountHash := common.HexToHash(item.Key[13:])
		data, err := m.db.Get(layout.SnapshotAccountKey(accountHash))
		if err != nil {
			return fmt.Sprintf("AccountHash: %s\n\n(snapshot 데이터 없음)", item.Key[13:]), nil
		}
		acc, err := decode.DecodeAccountState(data)
		if err != nil {
			return fmt.Sprintf("AccountHash: %s\n\n(디코딩 실패: %v)", item.Key[13:], err), nil
		}
		return fmt.Sprintf(
			"AccountHash: %s\n(Address 불명 - snapshot 인덱스)\n\nNonce:       %d\nBalance:     %s\nStorageRoot: %s\nCodeHash:    %x",
			item.Key[13:], acc.Nonce, service.BalanceToEther(acc.Balance),
			acc.StorageRoot.Hex(), acc.CodeHash,
		), nil
	}

	switch item.Key {
	case "head-block":
		h, err := m.blockSvc.GetHeadBlock()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("LastBlock\n\n%s", h.Hex()), nil
	case "head-header":
		h, err := m.blockSvc.GetHeadHeader()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("LastHeader\n\n%s", h.Hex()), nil
	case "head-fast":
		h, err := m.blockSvc.GetHeadFast()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("LastFast\n\n%s", h.Hex()), nil
	}
	return fmt.Sprintf("Key: %s\n\n%s", item.Key, item.Label), nil
}

func (m *Model) loadBlockDetail(input string) tea.Cmd {
	return func() tea.Msg {
		input = strings.TrimSpace(input)

		var num uint64
		var blockHash common.Hash
		var err error

		switch {
		case input == "latest" || input == "":
			num, err = m.blockSvc.GetLatestBlockNumber()
			if err != nil {
				return errMsg{fmt.Errorf("최신 블록 번호 조회 실패: %w", err)}
			}
			blockHash, err = m.blockSvc.GetCanonicalHash(num)
		case strings.HasPrefix(input, "0x") && len(input) == 66:
			blockHash = common.HexToHash(input)
			num, err = m.blockSvc.FindBlockByHash(blockHash, 100000)
		default:
			fmt.Sscanf(input, "%d", &num)
			blockHash, err = m.blockSvc.GetCanonicalHash(num)
		}

		if err != nil {
			// ancient DB 블록: canonical hash 없음
			return blockLoadedMsg{
				headerContent: fmt.Sprintf("Block #%d\n\n(ancient DB에 저장된 블록)\nPebbleDB에 헤더 없음", num),
				txItems:       []CenterItem{{Key: "", Label: "(ancient DB - 조회 불가)"}},
			}
		}
		header, err := m.blockSvc.GetHeaderByHash(num, blockHash)
		if err != nil {
			return errMsg{err}
		}
		headerContent := formatHeader(num, blockHash, header)

		// 트랜잭션 목록을 center panel에 표시
		var txItems []CenterItem
		body, _ := m.blockSvc.GetBodyByHash(num, blockHash)
		if body != nil && len(body.Transactions) > 0 {
			for i, tx := range body.Transactions {
				h := tx.Hash()
				txItems = append(txItems, CenterItem{
					Key:   "tx:" + h.Hex(),
					Label: fmt.Sprintf("[%d] %s", i, h.Hex()),
				})
			}
		} else {
			txItems = []CenterItem{{Key: "", Label: "(트랜잭션 없음)"}}
		}

		return blockLoadedMsg{headerContent: headerContent, txItems: txItems}
	}
}

func (m *Model) loadTxDetail(input string) tea.Cmd {
	return func() tea.Msg {
		if !strings.HasPrefix(input, "0x") {
			input = "0x" + input
		}
		txHash := common.HexToHash(input)
		tx, blockNum, txIdx, err := m.blockSvc.GetTransaction(txHash)
		if err != nil {
			return errMsg{err}
		}
		return detailMsg{formatTx(txHash, blockNum, txIdx, tx)}
	}
}

func (m *Model) loadTrieDetail(input string) tea.Cmd {
	return func() tea.Msg {
		if !strings.HasPrefix(input, "0x") {
			input = "0x" + input
		}
		nodeHash := common.HexToHash(input)
		node, err := m.stateSvc.GetTrieNode(nodeHash)
		if err != nil {
			return errMsg{err}
		}
		return detailMsg{formatTrieNode(nodeHash, node)}
	}
}

func (m *Model) loadAccountDetail(input string) tea.Cmd {
	return func() tea.Msg {
		if !strings.HasPrefix(input, "0x") {
			input = "0x" + input
		}
		addr := common.HexToAddress(input)
		acc, err := m.stateSvc.GetAccount(addr)
		if err != nil {
			return errMsg{err}
		}
		content := fmt.Sprintf(
			"Account: %s\n\nNonce:       %d\nBalance:     %s\nStorageRoot: %s\nCodeHash:    %x",
			addr.Hex(), acc.Nonce,
			service.BalanceToEther(acc.Balance),
			acc.StorageRoot.Hex(),
			acc.CodeHash,
		)
		return detailMsg{content}
	}
}

// --- DB Inspect ---

// dbInspectItems는 PebbleDB와 ancient store의 통계를 CenterItem 목록으로 반환한다.
func dbInspectItems(d *db.DB, ancientPath string) []CenterItem {
	type stat struct {
		name   string
		prefix []byte
		keyLen int
		keyFmt string
	}
	pebbleStats := []stat{
		{"Block Headers", []byte{'h'}, 41, "h + blockNum(8B) + blockHash(32B)"},
		{"Block Bodies", []byte{'b'}, 41, "b + blockNum(8B) + blockHash(32B)"},
		{"Block Receipts", []byte{'r'}, 41, "r + blockNum(8B) + blockHash(32B)"},
		{"Total Difficulties", []byte{'h'}, 42, "h + blockNum(8B) + blockHash(32B) + 't'"},
		{"Canonical Hash (num→hash)", []byte{'h'}, 10, "h + blockNum(8B) + 'n'"},
		{"Block Hash (hash→num)", []byte{'H'}, 33, "H + blockHash(32B)"},
		{"TX Lookups", []byte{'l'}, 33, "l + txHash(32B)"},
		{"Contract Codes", []byte{'c'}, 33, "c + codeHash(32B)"},
		{"Snapshot Accounts", []byte{'a'}, 33, "a + accountHash(32B)"},
		{"Snapshot Storage", []byte{'o'}, 65, "o + accountHash(32B) + storageHash(32B)"},
	}

	var items []CenterItem

	items = append(items, CenterItem{Key: "inspect:sep:pebble", Label: "── PebbleDB ──────────────────────", Extra: "── PebbleDB ──────────────────────"})

	for _, s := range pebbleStats {
		count, err := d.CountPrefix(s.prefix, s.keyLen)
		var extra, detail string
		if err != nil {
			extra = fmt.Sprintf("%-26s  오류", s.name)
			detail = fmt.Sprintf("%s\n\nKey Format: %s\n\n오류: %v", s.name, s.keyFmt, err)
		} else {
			extra = fmt.Sprintf("%-26s  %s items", s.name, formatCount(count))
			detail = fmt.Sprintf("%s\n\nKey Format: %s\nCount:      %d items", s.name, s.keyFmt, count)
		}
		items = append(items, CenterItem{Key: "inspect:" + s.name, Label: detail, Extra: extra})
	}

	ancientDir := findAncientDir(ancientPath)
	items = append(items, CenterItem{Key: "inspect:sep:ancient", Label: "── Ancient Store ─────────────────", Extra: "── Ancient Store ─────────────────"})

	if ancientDir == "" {
		items = append(items, CenterItem{
			Key:   "inspect:ancient:notfound",
			Label: "Ancient Store\n\n경로를 찾을 수 없음:\n" + ancientPath,
			Extra: "Ancient Store        없음",
		})
	} else {
		ancientTables := []struct{ name, file string }{
			{"Headers", "headers"},
			{"Bodies", "bodies"},
			{"Receipts", "receipts"},
			{"Hashes (num→hash)", "hashes"},
			{"Total Difficulties", "diffs"},
		}
		for _, t := range ancientTables {
			count, err := countFreezerTable(ancientDir, t.file)
			var extra, detail string
			fullName := "Ancient " + t.name
			if err != nil {
				extra = fmt.Sprintf("%-26s  없음", fullName)
				detail = fmt.Sprintf("%s\n\n경로: %s\n테이블: %s\n\n(데이터 없음)", fullName, ancientDir, t.file)
			} else {
				extra = fmt.Sprintf("%-26s  %s items", fullName, formatCount(count))
				detail = fmt.Sprintf("%s\n\n경로: %s\n테이블: %s\nCount: %d items", fullName, ancientDir, t.file, count)
			}
			items = append(items, CenterItem{Key: "inspect:ancient:" + t.file, Label: detail, Extra: extra})
		}
	}

	return items
}

// formatCount는 큰 숫자를 읽기 쉽게 포맷한다.
func formatCount(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}

// findAncientDir는 ancient freezer 디렉토리를 찾는다.
func findAncientDir(basePath string) string {
	if basePath == "" {
		return ""
	}
	for _, candidate := range []string{
		filepath.Join(basePath, "chain"),
		basePath,
	} {
		info, err := os.Stat(candidate)
		if err != nil || !info.IsDir() {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(candidate, "*.ridx"))
		if len(matches) == 0 {
			matches, _ = filepath.Glob(filepath.Join(candidate, "*.cidx"))
		}
		if len(matches) > 0 {
			return candidate
		}
	}
	return ""
}

// countFreezerTable은 freezer 테이블의 항목 수를 인덱스 파일 크기로 추산한다.
// 각 인덱스 엔트리는 6바이트 (fileNum 2B + offset 4B).
func countFreezerTable(dir, table string) (int64, error) {
	const indexEntrySize = int64(6)
	for _, ext := range []string{".ridx", ".cidx"} {
		matches, _ := filepath.Glob(filepath.Join(dir, table+"*"+ext))
		if len(matches) == 0 {
			continue
		}
		var total int64
		for _, f := range matches {
			info, err := os.Stat(f)
			if err != nil {
				continue
			}
			total += info.Size() / indexEntrySize
		}
		if total > 0 {
			return total, nil
		}
	}
	return 0, fmt.Errorf("테이블 없음: %s", table)
}
