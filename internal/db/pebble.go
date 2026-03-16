package db

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cockroachdb/pebble"
)

// ErrDBLocked는 다른 프로세스가 DB를 사용 중일 때 반환되는 오류이다.
var ErrDBLocked = errors.New("DB가 잠겨 있습니다. Geth가 실행 중이면 먼저 종료하세요")

// DB는 PebbleDB 읽기 전용 래퍼이다.
type DB struct {
	pdb *pebble.DB
}

// Iterator는 prefix 기반 반복자 인터페이스이다.
type Iterator struct {
	iter *pebble.Iterator
}

// noopLogger는 pebble 내부 WAL replay 로그를 무시한다.
type noopLogger struct{}

func (noopLogger) Infof(format string, args ...interface{})  {}
func (noopLogger) Fatalf(format string, args ...interface{}) {}

// Open은 지정된 경로의 PebbleDB를 읽기 전용으로 연다.
// 다른 프로세스가 DB를 점유 중이면 ErrDBLocked를 반환한다.
func Open(path string) (*DB, error) {
	opts := &pebble.Options{
		ReadOnly: true,
		Logger:   noopLogger{},
	}
	pdb, err := pebble.Open(path, opts)
	if err != nil {
		if isLockError(err) {
			return nil, ErrDBLocked
		}
		return nil, fmt.Errorf("pebble 열기 실패 (%s): %w", path, err)
	}
	return &DB{pdb: pdb}, nil
}

// isLockError는 오류가 DB LOCK 충돌인지 판별한다.
func isLockError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "resource temporarily unavailable") ||
		strings.Contains(msg, "lock") ||
		strings.Contains(msg, "LOCK")
}

// Close는 DB를 닫는다.
func (d *DB) Close() error {
	return d.pdb.Close()
}

// Get은 주어진 key의 값을 반환한다.
func (d *DB) Get(key []byte) ([]byte, error) {
	val, closer, err := d.pdb.Get(key)
	if err != nil {
		if errors.Is(err, pebble.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get 실패: %w", err)
	}
	defer closer.Close()

	// closer가 닫히기 전에 복사
	result := make([]byte, len(val))
	copy(result, val)
	return result, nil
}

// NewPrefixIterator는 prefix로 시작하는 key를 순회하는 iterator를 반환한다.
func (d *DB) NewPrefixIterator(prefix []byte) (*Iterator, error) {
	iterOpts := &pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	}
	iter, err := d.pdb.NewIter(iterOpts)
	if err != nil {
		return nil, fmt.Errorf("iterator 생성 실패: %w", err)
	}
	return &Iterator{iter: iter}, nil
}

// prefixUpperBound는 prefix scan을 위한 상한 key를 계산한다.
func prefixUpperBound(prefix []byte) []byte {
	upper := make([]byte, len(prefix))
	copy(upper, prefix)
	for i := len(upper) - 1; i >= 0; i-- {
		upper[i]++
		if upper[i] != 0 {
			return upper[:i+1]
		}
	}
	return nil // prefix가 모두 0xFF인 경우 상한 없음
}

// Valid는 iterator가 유효한 위치에 있는지 확인한다.
func (it *Iterator) Valid() bool {
	return it.iter.Valid()
}

// First는 첫 번째 항목으로 이동한다.
func (it *Iterator) First() bool {
	return it.iter.First()
}

// Next는 다음 항목으로 이동한다.
func (it *Iterator) Next() bool {
	return it.iter.Next()
}

// Key는 현재 key를 반환한다 (복사본).
func (it *Iterator) Key() []byte {
	k := it.iter.Key()
	result := make([]byte, len(k))
	copy(result, k)
	return result
}

// Value는 현재 value를 반환한다 (복사본).
func (it *Iterator) Value() []byte {
	v, err := it.iter.ValueAndErr()
	if err != nil {
		return nil
	}
	result := make([]byte, len(v))
	copy(result, v)
	return result
}

// Close는 iterator를 닫는다.
func (it *Iterator) Close() error {
	return it.iter.Close()
}

// PageResult는 페이지 단위 스캔 결과이다.
type PageResult struct {
	Keys    [][]byte
	Values  [][]byte
	HasMore bool
}

// ScanPrefix는 prefix로 시작하는 key를 pageSize 단위로 스캔한다.
// offset은 건너뛸 항목 수이다.
func (d *DB) ScanPrefix(prefix []byte, offset, pageSize int) (*PageResult, error) {
	iter, err := d.NewPrefixIterator(prefix)
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	result := &PageResult{}
	count := 0

	for valid := iter.First(); valid; valid = iter.Next() {
		if count < offset {
			count++
			continue
		}
		if len(result.Keys) >= pageSize {
			result.HasMore = true
			break
		}
		result.Keys = append(result.Keys, iter.Key())
		result.Values = append(result.Values, iter.Value())
	}

	return result, nil
}

// Prev는 이전 항목으로 이동한다.
func (it *Iterator) Prev() bool {
	return it.iter.Prev()
}

// Last는 마지막 항목으로 이동한다.
func (it *Iterator) Last() bool {
	return it.iter.Last()
}

// ErrNotFound는 key가 존재하지 않을 때 반환되는 오류이다.
var ErrNotFound = errors.New("key를 찾을 수 없음")

// CountPrefix는 prefix로 시작하는 key 중 keyLen과 일치하는 항목 수를 반환한다.
// keyLen이 0이면 길이 제한 없이 모든 항목을 센다.
func (d *DB) CountPrefix(prefix []byte, keyLen int) (int64, error) {
	upper := prefixUpperBound(prefix)
	iterOpts := &pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: upper,
	}
	iter, err := d.pdb.NewIter(iterOpts)
	if err != nil {
		return 0, fmt.Errorf("iterator 생성 실패: %w", err)
	}
	defer iter.Close()

	var count int64
	for valid := iter.First(); valid; valid = iter.Next() {
		if keyLen > 0 && len(iter.Key()) != keyLen {
			continue
		}
		count++
	}
	return count, nil
}
