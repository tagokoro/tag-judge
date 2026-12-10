package judgeinfra

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssdkconfig "github.com/aws/aws-sdk-go-v2/config"
)

// LoadAWSConfig uses the default credential chain. Against AWS Emulator, its
// per-run credentials and CA come from AWS_SHARED_CREDENTIALS_FILE and
// AWS_CA_BUNDLE (see aws-emulator/env.sh).
func LoadAWSConfig(ctx context.Context, region string) (aws.Config, error) {
	return awssdkconfig.LoadDefaultConfig(ctx, awssdkconfig.WithRegion(region))
}
