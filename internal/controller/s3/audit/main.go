package s3audit

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	awsCredentials "github.com/aws/aws-sdk-go-v2/credentials"
	awsTransferManager "github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	awsS3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/ucl-arc-tre/portal/internal/config"
	"github.com/ucl-arc-tre/portal/internal/controller/s3/dev"
	"github.com/ucl-arc-tre/portal/internal/types"
)

type ClientInterface interface {
	GetObject(
		ctx context.Context,
		input *awsS3.GetObjectInput,
		optFns ...func(*awsS3.Options),
	) (*awsS3.GetObjectOutput, error)
}

type Controller struct {
	client   ClientInterface
	uploader *awsTransferManager.Client
}

func New() *Controller {
	optFuncs := []func(*awsConfig.LoadOptions) error{
		awsConfig.WithRegion(config.S3AuditRegion()),
	}
	if bundle := config.S3AuditCredentials(); bundle.IsStatic() {
		credProvider := awsConfig.WithCredentialsProvider(
			awsCredentials.StaticCredentialsProvider{
				Value: aws.Credentials{
					AccessKeyID:     bundle.AccessKeyId,
					SecretAccessKey: bundle.SecretAccessKey,
				},
			},
		)
		optFuncs = append(optFuncs, credProvider)
	}
	config, err := awsConfig.LoadDefaultConfig(context.Background(), optFuncs...)
	if err != nil {
		log.Err(err).Msg("Failed to load AWS config. Returning a nil controller")
		return nil
	}
	client := awsS3.NewFromConfig(
		config,
		awsS3.WithEndpointResolverV2(makeResolver()),
	)
	controller := Controller{
		client:   client,
		uploader: awsTransferManager.New(client),
	}
	return &controller
}

func (c *Controller) Upload(batch AuditBatch) error {
	date := time.Now().Format(time.DateOnly) // e.g. 2026-02-01
	key := fmt.Sprintf("audit/%s/%s.jsonl", date, uuid.NewString())
	log.Debug().Any("key", key).Msg("Uploading S3 audit batch")

	_, err := c.uploader.UploadObject(context.Background(), &awsTransferManager.UploadObjectInput{
		Bucket: aws.String(config.S3AuditBucketName()),
		Key:    aws.String(key),
		Body:   batch.Body,
	})
	return types.NewErrServerError(err)
}

func makeResolver() awsS3.EndpointResolverV2 {
	s3DevHostIsSet := config.S3DevHost() != ""
	if s3DevHostIsSet && (!config.IsDevDeploy() && !config.IsTesting()) {
		panic("S3DevHost must be unset unless is dev or test")
	}
	if s3DevHostIsSet {
		log.Warn().Msg("S3DevHost is set - using dev resolver for s3")
		return dev.DevResolver{Bucket: config.S3AuditBucketName()}
	}
	return awsS3.NewDefaultEndpointResolverV2()
}
