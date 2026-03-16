# geth-db-explorer

Ethereum(Geth) 노드의 PebbleDB/LevelDB를 RPC 없이 직접 분석하는 CLI + TUI 도구.

블록, 트랜잭션, Receipt, Account State, Storage, Trie 노드를 노드 DB만으로 조회할 수 있다.

## 주요 기능

- **블록/트랜잭션/Receipt 조회** - canonical chain 기반 블록 탐색, tx hash lookup, receipt 디코딩
- **Account State 조회** - State Trie를 탐색하여 nonce, balance, storageRoot, codeHash 확인
- **Storage Slot 조회** - Storage Trie를 탐색하여 특정 slot 값 확인
- **Trie 노드 탐색** - Merkle Patricia Trie 노드(branch/extension/leaf) 디코딩 및 탐색
- **DB Inspect** - PebbleDB key prefix별 항목 수, Ancient(freezer) 테이블 통계 확인
- **TUI Explorer** - 3-panel 인터랙티브 터미널 UI로 데이터 탐색

## 빌드

```bash
go build -o chaindb ./cmd/chaindb
```

## 사용법

### CLI 명령어

모든 CLI 명령어는 `--datadir` 플래그 또는 `GETH_DATADIR` 환경변수로 chaindata 경로를 지정한다.

```bash
# 블록 조회 (번호 / latest / 블록 해시)
chaindb block --datadir /path/to/chaindata 100
chaindb block --datadir /path/to/chaindata latest
chaindb block --datadir /path/to/chaindata 0xabcd...

# 블록 헤더만 조회
chaindb header --datadir /path/to/chaindata 100

# 트랜잭션 조회
chaindb tx --datadir /path/to/chaindata 0xabcd...

# Receipt 조회
chaindb receipt --datadir /path/to/chaindata 0xabcd...

# 계정 상태 조회
chaindb account --datadir /path/to/chaindata 0xabcd...

# Storage slot 조회
chaindb storage --datadir /path/to/chaindata 0xAddress 0xSlot

# Trie 노드 조회
chaindb trie --datadir /path/to/chaindata 0xNodeHash

# Hex prefix로 key 스캔
chaindb scan --datadir /path/to/chaindata 68

# Raw hex key로 직접 조회
chaindb get --datadir /path/to/chaindata 0xHexKey
```

### TUI Explorer

```bash
chaindb browse /path/to/chaindata
```

3-panel 레이아웃:

| 좌측 패널 | 중앙 패널 | 우측 패널 |
|-----------|----------|----------|
| 데이터 타입 선택 | key 목록 / 검색 | decoded value |

좌측 패널 데이터 타입:
- **blocks** - 최신 블록부터 역순 목록, 선택 시 tx 목록 드릴다운
- **transactions** - tx lookup 인덱스 기반 목록
- **accounts** - snapshot account 목록
- **trie** - node hash로 trie 노드 조회
- **canonical chain** - head block 정보
- **head pointer** - LastBlock, LastHeader, LastFast
- **DB Inspect** - PebbleDB/Ancient 통계

키 바인딩:
- `Tab` / 방향키: 패널 이동
- `Up/Down`: 항목 이동
- `[` / `]`: 페이지 이동
- `Enter`: 선택 / 검색 실행
- `ESC`: 드릴다운에서 복귀
- `:N`: N번째 페이지로 이동
- `q`: 종료

## 아키텍처

```
cmd/chaindb/main.go          CLI 진입점 (cobra 명령어)

internal/
  db/pebble.go                PebbleDB 읽기 전용 래퍼 (Get, PrefixScan, Iterator)
  layout/key_prefix.go        Geth DB key prefix 구조 (h,b,r,l,H,a,o 등)
  decode/
    block.go                  BlockHeader, BlockBody, Transaction RLP 디코딩
    receipt.go                Receipt, Log RLP 디코딩
    account.go                AccountState RLP 디코딩 (slim 인코딩 지원)
  trie/
    node.go                   MPT 노드 타입 판별 및 디코딩 (branch/extension/leaf)
    walker.go                 특정 key 경로 기반 trie 탐색 (전체 dump 금지)
  service/
    block_service.go          블록, 트랜잭션, receipt 조회 로직
    state_service.go          account, storage, code, trie 노드 조회 로직
  tui/
    model.go                  Bubbletea 모델 (상태 관리, 이벤트 처리)
    browser.go                렌더링, 포맷팅, DB inspect
```

## Geth DB Key Layout

| Prefix | Key 구조 | 설명 |
|--------|---------|------|
| `h` | `h` + blockNum(8B) + hash(32B) | Block Header |
| `h` | `h` + blockNum(8B) + `n` | Canonical Hash (num -> hash) |
| `h` | `h` + blockNum(8B) + hash(32B) + `t` | Total Difficulty |
| `b` | `b` + blockNum(8B) + hash(32B) | Block Body |
| `r` | `r` + blockNum(8B) + hash(32B) | Receipts |
| `l` | `l` + txHash(32B) | TX Lookup |
| `H` | `H` + blockHash(32B) | Block Hash -> Number |
| `c` | `c` + codeHash(32B) | Contract Code |
| `a` | `a` + accountHash(32B) | Snapshot Account |
| `o` | `o` + accountHash(32B) + storageHash(32B) | Snapshot Storage |
| - | nodeHash(32B) | Trie Node |
| - | `LastBlock` / `LastHeader` / `LastFast` | Head Pointers |

## 설계 원칙

- **읽기 전용** - DB를 절대 수정하지 않음
- **Lazy Decode** - 필요한 시점에만 RLP 디코딩
- **탐색 깊이 제한** - Trie traversal 최대 64 depth
- **전체 dump 금지** - State/Storage Trie 전체 순회 없이 특정 key 경로만 탐색
- **페이지네이션** - Iterator 사용 시 page 단위 로딩

## 의존성

- [cockroachdb/pebble](https://github.com/cockroachdb/pebble) - PebbleDB 드라이버
- [ethereum/go-ethereum](https://github.com/ethereum/go-ethereum) - RLP, crypto, common 타입
- [spf13/cobra](https://github.com/spf13/cobra) - CLI 프레임워크
- [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) - TUI 프레임워크
- [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) - TUI 스타일링

## 참고

- Geth가 실행 중이면 DB LOCK으로 인해 열 수 없음 (Geth 종료 후 사용)
- Ancient(freezer) DB의 블록은 PebbleDB에 헤더가 없을 수 있음
- Preimage 매핑은 Geth에서 기본 비활성화 상태
