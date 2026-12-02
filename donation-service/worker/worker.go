package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"donation-service/internal/obs"
	"donation-service/internal/store"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// QueueAPI isola as operacoes do SQS usadas pelo worker.
type QueueAPI interface {
	ReceiveMessage(ctx context.Context, params *sqs.ReceiveMessageInput, optFns ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, params *sqs.DeleteMessageInput, optFns ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
}

// EventStore isola o acesso ao banco usado pelo worker.
type EventStore interface {
	ProcessEvent(ctx context.Context, eventID string, donationID int) (bool, error)
	RecordDeadLetter(ctx context.Context, eventID, payload, reason string) error
	Ping(ctx context.Context) error
}

// Processor consome a fila de doacoes e a DLQ.
type Processor struct {
	Store       EventStore
	API         QueueAPI
	QueueURL    string
	DLQURL      string
	MaxMessages int32
	WaitSeconds int32
	PollBackoff time.Duration
	Tracer      trace.Tracer
}

// NewProcessor cria o worker com defaults seguros.
func NewProcessor(es EventStore, api QueueAPI, queueURL, dlqURL string) *Processor {
	return &Processor{
		Store:       es,
		API:         api,
		QueueURL:    queueURL,
		DLQURL:      dlqURL,
		MaxMessages: 10,
		WaitSeconds: 20,
		PollBackoff: 5 * time.Second,
		Tracer:      otel.Tracer("donation-worker"),
	}
}

// Run consome a fila principal ate o contexto ser cancelado.
func (p *Processor) Run(ctx context.Context) {
	p.consume(ctx, p.QueueURL, false)
}

// RunDLQ consome a dead-letter queue e persiste as mensagens para analise.
func (p *Processor) RunDLQ(ctx context.Context) {
	if p.DLQURL == "" {
		return
	}
	p.consume(ctx, p.DLQURL, true)
}

func (p *Processor) consume(ctx context.Context, queueURL string, dlq bool) {
	if queueURL == "" {
		log.Println("Fila nao configurada; consumidor nao iniciado.")
		return
	}
	name := "donations"
	if dlq {
		name = "donations-dlq"
	}
	log.Printf("Worker consumindo a fila %s", name)

	for ctx.Err() == nil {
		output, err := p.API.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(queueURL),
			MaxNumberOfMessages: p.MaxMessages,
			WaitTimeSeconds:     p.WaitSeconds,
		})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			log.Printf("Falha ao receber mensagens de %s: %v", name, err)
			if !sleep(ctx, p.PollBackoff) {
				return
			}
			continue
		}

		for _, message := range output.Messages {
			if dlq {
				p.handleDLQMessage(ctx, message)
			} else {
				p.handleMessage(ctx, message)
			}
		}
	}
}

func (p *Processor) handleMessage(ctx context.Context, message types.Message) {
	body := aws.ToString(message.Body)
	messageID := aws.ToString(message.MessageId)

	msgCtx := extractTraceContext(ctx, message.MessageAttributes)
	msgCtx, span := p.Tracer.Start(msgCtx, "process donation event",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.message.id", messageID)),
	)
	defer span.End()

	var event store.Event
	if err := json.Unmarshal([]byte(body), &event); err != nil {
		obs.WorkerMessages.WithLabelValues("invalid").Inc()
		span.RecordError(err)
		log.Printf("Mensagem %s invalida; enviando para dead_letter_events: %v", messageID, err)
		if recErr := p.Store.RecordDeadLetter(msgCtx, messageID, body, "json invalido: "+err.Error()); recErr != nil {
			// Nao deleta: o SQS reentrega e, apos maxReceiveCount, move para a DLQ.
			log.Printf("Falha ao registrar mensagem invalida %s: %v", messageID, recErr)
			return
		}
		p.deleteMessage(msgCtx, p.QueueURL, message)
		return
	}

	eventID := event.EventID
	if eventID == "" {
		eventID = messageID
	}
	if event.DonationID <= 0 {
		obs.WorkerMessages.WithLabelValues("invalid").Inc()
		log.Printf("Mensagem %s sem donation_id valido", messageID)
		if recErr := p.Store.RecordDeadLetter(msgCtx, eventID, body, "donation_id ausente"); recErr != nil {
			log.Printf("Falha ao registrar mensagem invalida %s: %v", messageID, recErr)
			return
		}
		p.deleteMessage(msgCtx, p.QueueURL, message)
		return
	}

	processed, err := p.Store.ProcessEvent(msgCtx, eventID, event.DonationID)
	if err != nil {
		obs.WorkerMessages.WithLabelValues("error").Inc()
		span.RecordError(err)
		// Nao deleta: o SQS reentrega e apos maxReceiveCount move para a DLQ.
		log.Printf("Falha ao processar evento %s (donation %d): %v", eventID, event.DonationID, err)
		return
	}

	if processed {
		obs.WorkerMessages.WithLabelValues("processed").Inc()
		log.Printf("Evento %s processado (donation %d)", eventID, event.DonationID)
	} else {
		obs.WorkerMessages.WithLabelValues("duplicate").Inc()
		log.Printf("Evento %s ja processado; ignorando duplicidade", eventID)
	}
	p.deleteMessage(msgCtx, p.QueueURL, message)
}

func (p *Processor) handleDLQMessage(ctx context.Context, message types.Message) {
	body := aws.ToString(message.Body)
	messageID := aws.ToString(message.MessageId)

	if err := p.Store.RecordDeadLetter(ctx, messageID, body, "recebida da DLQ"); err != nil {
		obs.DLQMessages.WithLabelValues("error").Inc()
		log.Printf("Falha ao registrar mensagem da DLQ %s: %v", messageID, err)
		return
	}
	obs.DLQMessages.WithLabelValues("processed").Inc()
	log.Printf("Mensagem %s registrada a partir da DLQ", messageID)
	p.deleteMessage(ctx, p.DLQURL, message)
}

func (p *Processor) deleteMessage(ctx context.Context, queueURL string, message types.Message) {
	if _, err := p.API.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(queueURL),
		ReceiptHandle: message.ReceiptHandle,
	}); err != nil {
		log.Printf("Falha ao deletar mensagem %s: %v", aws.ToString(message.MessageId), err)
	}
}

func extractTraceContext(ctx context.Context, attributes map[string]types.MessageAttributeValue) context.Context {
	carrier := propagation.MapCarrier{}
	if attr, ok := attributes["traceparent"]; ok && attr.StringValue != nil {
		carrier.Set("traceparent", *attr.StringValue)
	}
	return otel.GetTextMapPropagator().Extract(ctx, carrier)
}

func sleep(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
