package main

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type fakeQueue struct {
	deleted    []string
	receiveErr error
}

func (f *fakeQueue) ReceiveMessage(context.Context, *sqs.ReceiveMessageInput, ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	return nil, f.receiveErr
}

func (f *fakeQueue) DeleteMessage(_ context.Context, params *sqs.DeleteMessageInput, _ ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error) {
	f.deleted = append(f.deleted, aws.ToString(params.ReceiptHandle))
	return &sqs.DeleteMessageOutput{}, nil
}

type fakeEventStore struct {
	processed     bool
	processErr    error
	deadLetters   []string
	deadLetterErr error
	donationID    int
}

func (f *fakeEventStore) Ping(context.Context) error { return nil }

func (f *fakeEventStore) ProcessEvent(_ context.Context, eventID string, donationID int) (bool, error) {
	if eventID == "" {
		return false, errors.New("event_id vazio")
	}
	f.donationID = donationID
	return f.processed, f.processErr
}

func (f *fakeEventStore) RecordDeadLetter(_ context.Context, eventID, _, _ string) error {
	if f.deadLetterErr != nil {
		return f.deadLetterErr
	}
	f.deadLetters = append(f.deadLetters, eventID)
	return nil
}

func message(id, body string) types.Message {
	return types.Message{
		MessageId:     aws.String(id),
		Body:          aws.String(body),
		ReceiptHandle: aws.String("rh-" + id),
	}
}

func newTestProcessor(q QueueAPI, s EventStore) *Processor {
	p := NewProcessor(s, q, "queue-url", "dlq-url")
	return p
}

func TestHandleMessageProcessesAndDeletes(t *testing.T) {
	queue := &fakeQueue{}
	es := &fakeEventStore{processed: true}
	p := newTestProcessor(queue, es)

	p.handleMessage(context.Background(), message("m1", `{"event_id":"donation-1","donation_id":1}`))

	if len(queue.deleted) != 1 || queue.deleted[0] != "rh-m1" {
		t.Errorf("mensagem deveria ser deletada: %v", queue.deleted)
	}
	if es.donationID != 1 {
		t.Errorf("donation_id esperado 1, obtido %d", es.donationID)
	}
}

func TestHandleMessageDeletesDuplicate(t *testing.T) {
	queue := &fakeQueue{}
	es := &fakeEventStore{processed: false}
	p := newTestProcessor(queue, es)

	p.handleMessage(context.Background(), message("m2", `{"event_id":"donation-1","donation_id":1}`))

	if len(queue.deleted) != 1 {
		t.Errorf("duplicata deveria ser deletada: %v", queue.deleted)
	}
}

func TestHandleMessageKeepsMessageOnStoreError(t *testing.T) {
	queue := &fakeQueue{}
	es := &fakeEventStore{processErr: errors.New("db indisponivel")}
	p := newTestProcessor(queue, es)

	p.handleMessage(context.Background(), message("m3", `{"event_id":"donation-1","donation_id":1}`))

	if len(queue.deleted) != 0 {
		t.Errorf("mensagem com erro nao deveria ser deletada: %v", queue.deleted)
	}
}

func TestHandleMessageRecordsInvalidJSON(t *testing.T) {
	queue := &fakeQueue{}
	es := &fakeEventStore{}
	p := newTestProcessor(queue, es)

	p.handleMessage(context.Background(), message("m4", `{invalido`))

	if len(es.deadLetters) != 1 || es.deadLetters[0] != "m4" {
		t.Errorf("mensagem invalida deveria ser registrada: %v", es.deadLetters)
	}
	if len(queue.deleted) != 1 {
		t.Errorf("mensagem invalida deveria ser removida da fila: %v", queue.deleted)
	}
}

func TestHandleMessageWithoutDonationID(t *testing.T) {
	queue := &fakeQueue{}
	es := &fakeEventStore{}
	p := newTestProcessor(queue, es)

	p.handleMessage(context.Background(), message("m5", `{"event_id":"x","donation_id":0}`))

	if len(es.deadLetters) != 1 {
		t.Errorf("mensagem sem donation_id deveria ser registrada: %v", es.deadLetters)
	}
}

func TestHandleDLQMessagePersistsAndDeletes(t *testing.T) {
	queue := &fakeQueue{}
	es := &fakeEventStore{}
	p := newTestProcessor(queue, es)

	p.handleDLQMessage(context.Background(), message("m6", `{"event_id":"donation-1"}`))

	if len(es.deadLetters) != 1 || es.deadLetters[0] != "m6" {
		t.Errorf("mensagem da DLQ deveria ser registrada: %v", es.deadLetters)
	}
	if len(queue.deleted) != 1 {
		t.Errorf("mensagem da DLQ deveria ser deletada: %v", queue.deleted)
	}
}
