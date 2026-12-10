package adapter

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/luizflm/payment-processor/internal/fraud/domain"
	"github.com/luizflm/payment-processor/internal/fraud/infra"
	"github.com/luizflm/payment-processor/internal/fraud/usecase"
	fraudv1 "github.com/luizflm/payment-processor/proto/gen/go/fraud/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type errGeoResolver struct{}

func (e *errGeoResolver) CountryCode(ctx context.Context, ip string) (string, error) {
	return "", errors.New("geo lookup failure")
}

func TestServer_Score(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	model, err := infra.LoadModel("")
	require.NoError(t, err)

	embedder := infra.NewHashingEmbedder()
	semCache := infra.NewSemanticCache(10, 10*time.Minute, 0.8)
	geo := infra.NewStaticGeoResolver()

	t.Run("successful score approval", func(t *testing.T) {
		pipeline := usecase.NewPipeline(model, geo, embedder, semCache, logger, 10, 10*time.Millisecond)
		defer pipeline.Close()

		srv := NewServer(pipeline, logger)

		req := &fraudv1.ScoreRequest{
			PaymentId:        "pay-1",
			AccountId:        "acc-1",
			CardFingerprint:  "card-clean",
			AmountCents:      1000,
			Currency:         "BRL",
			ClientIp:         "192.168.1.1",
			MerchantCategory: "retail",
			OccurredAtUnixMs: time.Now().UnixMilli(),
		}

		resp, err := srv.Score(context.Background(), req)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, fraudv1.Verdict_VERDICT_APPROVE, resp.Verdict)
		assert.NotEmpty(t, resp.Reasons)
	})

	t.Run("score fast rule blocklist denial", func(t *testing.T) {
		pipeline := usecase.NewPipeline(model, geo, embedder, semCache, logger, 10, 10*time.Millisecond)
		defer pipeline.Close()

		srv := NewServer(pipeline, logger)

		req := &fraudv1.ScoreRequest{
			PaymentId:        "pay-2",
			AccountId:        "acc-2",
			CardFingerprint:  "fp_stolen_card_001",
			AmountCents:      1000,
			Currency:         "BRL",
			ClientIp:         "192.168.1.1",
			MerchantCategory: "retail",
			OccurredAtUnixMs: time.Now().UnixMilli(),
		}

		resp, err := srv.Score(context.Background(), req)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, fraudv1.Verdict_VERDICT_DENY, resp.Verdict)
		assert.Contains(t, resp.Reasons, "card_blocklisted")
	})

	t.Run("score pipeline error", func(t *testing.T) {
		pipeline := usecase.NewPipeline(model, geo, embedder, semCache, logger, 10, 10*time.Millisecond)
		pipeline.Close() // closing pipeline makes subsequent Score fail on batcher

		srv := NewServer(pipeline, logger)

		req := &fraudv1.ScoreRequest{
			PaymentId:        "pay-err",
			AccountId:        "acc-err",
			CardFingerprint:  "card-err",
			AmountCents:      1000,
			Currency:         "BRL",
			ClientIp:         "192.168.1.1",
			MerchantCategory: "retail",
			OccurredAtUnixMs: time.Now().UnixMilli(),
		}

		resp, err := srv.Score(context.Background(), req)
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.Equal(t, codes.Internal, status.Code(err))
	})
}

func TestVerdictToProto(t *testing.T) {
	tests := []struct {
		input    domain.Verdict
		expected fraudv1.Verdict
	}{
		{domain.VerdictApprove, fraudv1.Verdict_VERDICT_APPROVE},
		{domain.VerdictDeny, fraudv1.Verdict_VERDICT_DENY},
		{domain.VerdictManualReview, fraudv1.Verdict_VERDICT_MANUAL_REVIEW},
		{domain.Verdict("unknown"), fraudv1.Verdict_VERDICT_UNSPECIFIED},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.expected, verdictToProto(tt.input))
	}
}

func TestMetrics_DirectCalls(t *testing.T) {
	assert.NotPanics(t, func() {
		observeStage("fast_rules", 0.001)
		countVerdict("approve", false)
		countVerdict("deny", true)
		countReasons([]string{"card_blocklisted", "reason:with_colon"})
		observeRiskScore(0.5)
		observeRiskScore(0.0)
	})
}
