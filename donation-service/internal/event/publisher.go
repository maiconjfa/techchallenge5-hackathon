// Package event publica eventos de doacao na fila SQS.
package event

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

// Publisher e a abstracao usada pela API para publicar eventos.
// Permite substituir o SQS por um fake nos testes.
type Publisher interface {
	Publish(ctx context.Context, payload []byte) error
}

// SQSAPI isola o cliente do SDK para facilitar testes.
type SQSAPI interface {
	SendMessage(ctx context.Context, params *sqs.SendMessageInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

// SQSPublisher publica eventos em uma fila SQS padrao.
type SQSPublisher struct {
	Client   SQSAPI
	QueueURL string
}

// NewSQSPublisher cria um publicador SQS.
func NewSQSPublisher(client SQSAPI, queueURL string) *SQSPublisher {
	return &SQSPublisher{Client: client, QueueURL: queueURL}
}

// Publish envia o payload e propaga o trace context (W3C traceparent) para o
// worker, permitindo tracing distribuido API -> fila -> worker.
func (p *SQSPublisher) Publish(ctx context.Context, payload []byte) error {
	if p == nil || p.Client == nil || p.QueueURL == "" {
		return fmt.Errorf("publicador SQS nao configurado")
	}

	attributes := map[string]types.MessageAttributeValue{}
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	if traceparent := carrier.Get("traceparent"); traceparent != "" {
		attributes["traceparent"] = types.MessageAttributeValue{
			DataType:    aws.String("String"),
			StringValue: aws.String(traceparent),
		}
	}

	_, err := p.Client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:          aws.String(p.QueueURL),
		MessageBody:       aws.String(string(payload)),
		MessageAttributes: attributes,
	})
	if err != nil {
		return fmt.Errorf("enviar mensagem ao SQS: %w", err)
	}
	return nil
}
