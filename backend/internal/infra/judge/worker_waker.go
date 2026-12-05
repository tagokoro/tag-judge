package judgeinfra

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
)

type workerInstances interface {
	DescribeInstances(ctx context.Context, params *ec2.DescribeInstancesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error)
	StartInstances(ctx context.Context, params *ec2.StartInstancesInput, optFns ...func(*ec2.Options)) (*ec2.StartInstancesOutput, error)
}

type queueAttributes interface {
	GetQueueAttributes(ctx context.Context, params *sqs.GetQueueAttributesInput, optFns ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error)
}

// WorkerWaker starts the judge worker EC2 instance, which stops itself after
// it has been idle for a while, whenever there is work for it.
type WorkerWaker struct {
	instances    workerInstances
	queue        queueAttributes
	queueURL     string
	instanceName string
	logger       *slog.Logger
}

func NewWorkerWaker(cfg aws.Config, queueURL string, instanceName string, logger *slog.Logger) (*WorkerWaker, error) {
	if strings.TrimSpace(instanceName) == "" {
		return nil, fmt.Errorf("judge worker instance name must not be empty")
	}
	return &WorkerWaker{
		instances:    ec2.NewFromConfig(cfg),
		queue:        sqs.NewFromConfig(cfg),
		queueURL:     queueURL,
		instanceName: instanceName,
		logger:       logger,
	}, nil
}

// Wake starts the worker when it is stopped. A worker that is still stopping
// cannot be started yet; Run starts it once it has stopped.
func (w *WorkerWaker) Wake(ctx context.Context) error {
	response, err := w.instances.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		Filters: []ec2types.Filter{
			{Name: aws.String("tag:Name"), Values: []string{w.instanceName}},
			{Name: aws.String("instance-state-name"), Values: []string{"pending", "running", "stopping", "stopped"}},
		},
	})
	if err != nil {
		return fmt.Errorf("describe judge worker instance: %w", err)
	}
	var stopped []string
	for _, reservation := range response.Reservations {
		for _, instance := range reservation.Instances {
			if instance.State == nil || instance.InstanceId == nil {
				continue
			}
			switch instance.State.Name {
			case ec2types.InstanceStateNamePending, ec2types.InstanceStateNameRunning:
				return nil
			case ec2types.InstanceStateNameStopped:
				stopped = append(stopped, *instance.InstanceId)
			}
		}
	}
	if len(stopped) == 0 {
		return nil
	}
	if _, err := w.instances.StartInstances(ctx, &ec2.StartInstancesInput{InstanceIds: stopped[:1]}); err != nil {
		return fmt.Errorf("start judge worker instance %s: %w", stopped[0], err)
	}
	w.logger.Info("started judge worker instance", "instance_id", stopped[0])
	return nil
}

// Reconcile wakes the worker when the queue holds jobs, covering dispatches
// whose Wake failed or raced with the worker stopping.
func (w *WorkerWaker) Reconcile(ctx context.Context) error {
	response, err := w.queue.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl: aws.String(w.queueURL),
		AttributeNames: []sqstypes.QueueAttributeName{
			sqstypes.QueueAttributeNameApproximateNumberOfMessages,
			sqstypes.QueueAttributeNameApproximateNumberOfMessagesNotVisible,
		},
	})
	if err != nil {
		return fmt.Errorf("read judge submissions queue depth: %w", err)
	}
	pending := 0
	for _, name := range []sqstypes.QueueAttributeName{
		sqstypes.QueueAttributeNameApproximateNumberOfMessages,
		sqstypes.QueueAttributeNameApproximateNumberOfMessagesNotVisible,
	} {
		count, err := strconv.Atoi(response.Attributes[string(name)])
		if err != nil {
			return fmt.Errorf("parse judge submissions queue %s: %w", name, err)
		}
		pending += count
	}
	if pending == 0 {
		return nil
	}
	return w.Wake(ctx)
}

func (w *WorkerWaker) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.Reconcile(ctx); err != nil {
				w.logger.Error("reconcile judge worker", "error", err)
			}
		}
	}
}

// WakingDispatcher wakes the judge worker after each dispatch. A failed wake
// does not fail the dispatch: the job is already queued and Run retries.
type WakingDispatcher struct {
	next   repository.ExecutionDispatcher
	waker  *WorkerWaker
	logger *slog.Logger
}

func NewWakingDispatcher(next repository.ExecutionDispatcher, waker *WorkerWaker, logger *slog.Logger) *WakingDispatcher {
	return &WakingDispatcher{next: next, waker: waker, logger: logger}
}

func (d *WakingDispatcher) Dispatch(ctx context.Context, job repository.ExecutionJob) error {
	if err := d.next.Dispatch(ctx, job); err != nil {
		return err
	}
	if err := d.waker.Wake(ctx); err != nil {
		d.logger.Error("wake judge worker after dispatch", "error", err)
	}
	return nil
}
