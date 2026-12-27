package operations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrOperationInProgress = errors.New("purchase with this idempotency key is already in progress")
	ErrOperationOutcomeUnknown = errors.New("purchase outcome is unknown and must be reconciled")
	ErrIdempotencyNotFound = errors.New("idempotency record not found")
)

const reservationLease = 2 * time.Minute

type IdempotencyRecord struct {
	Key          string
	RequestHash  string
	Status       string
	ResultJSON   []byte
	ErrorMessage string
	OwnerToken   string
	CachedError  error
	UpdatedAt    time.Time
}

type IdempotencyStore interface {
	Claim(ctx context.Context, key, requestHash string) (IdempotencyRecord, bool, error)
	Get(ctx context.Context, key string) (IdempotencyRecord, error)
	MarkSubmitting(ctx context.Context, key, ownerToken string) error
	Complete(ctx context.Context, key, ownerToken, status string, result []byte, message string) error
	Release(ctx context.Context, key, ownerToken string) error
	Close() error
}

type memoryStore struct {
	mu sync.Mutex
	records map[string]IdempotencyRecord
}

func newMemoryStore() *memoryStore {
	return &memoryStore{records: make(map[string]IdempotencyRecord)}
}

func newOwnerToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("create idempotency owner token: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func (s *memoryStore) Claim(ctx context.Context, key, hash string) (IdempotencyRecord, bool, error) {
	if err := ctx.Err(); err != nil { return IdempotencyRecord{}, false, err }
	token, err := newOwnerToken()
	if err != nil { return IdempotencyRecord{}, false, err }
	s.mu.Lock()
	defer s.mu.Unlock()
	if record, ok := s.records[key]; ok {
		if record.RequestHash != hash { return IdempotencyRecord{}, false, ErrIdempotencyConflict }
		// A reserved record has not reached the external write call. It is safe
		// to take over after a crashed/stalled discovery phase; the previous
		// owner token can no longer transition it to submitting.
		if record.Status == "reserved" && time.Since(record.UpdatedAt) > reservationLease {
			record.OwnerToken = token
			record.UpdatedAt = time.Now().UTC()
			s.records[key] = record
			return record, true, nil
		}
		return record, false, nil
	}
	record := IdempotencyRecord{Key:key, RequestHash:hash, Status:"reserved", OwnerToken:token, UpdatedAt:time.Now().UTC()}
	s.records[key] = record
	return record, true, nil
}

func (s *memoryStore) Get(ctx context.Context,key string)(IdempotencyRecord,error) {
	if err:=ctx.Err(); err!=nil{return IdempotencyRecord{},err}
	s.mu.Lock(); defer s.mu.Unlock()
	record,ok:=s.records[key]; if !ok{return IdempotencyRecord{},ErrIdempotencyNotFound}
	record.ResultJSON=append([]byte(nil),record.ResultJSON...)
	return record,nil
}

func (s *memoryStore) MarkSubmitting(ctx context.Context, key, token string) error {
	if err := ctx.Err(); err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[key]
	if !ok || r.OwnerToken != token || r.Status != "reserved" { return ErrOperationInProgress }
	r.Status = "submitting"
	r.UpdatedAt = time.Now().UTC()
	s.records[key] = r
	return nil
}

func (s *memoryStore) Complete(ctx context.Context, key, token, status string, result []byte, message string) error {
	if err := ctx.Err(); err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[key]
	if !ok || r.OwnerToken != token || (r.Status != "reserved" && r.Status != "submitting") { return ErrOperationInProgress }
	r.Status, r.ResultJSON, r.ErrorMessage = status, append([]byte(nil), result...), message
	r.UpdatedAt = time.Now().UTC()
	s.records[key] = r
	return nil
}

func (s *memoryStore) Release(ctx context.Context, key, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[key]
	if ok && r.OwnerToken == token && r.Status == "reserved" { delete(s.records, key) }
	return nil
}

func (s *memoryStore) Close() error { return nil }

func (s *memoryStore) CompleteError(ctx context.Context, key, token, status string, cause error) error {
	if err := s.Complete(ctx, key, token, status, nil, cause.Error()); err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.records[key]
	r.CachedError = cause
	s.records[key] = r
	return nil
}
