package judgeinfra

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
)

type fakeWorkerInstances struct {
	states   map[string]ec2types.InstanceStateName
	started  []string
	startErr error
}

func (f *fakeWorkerInstances) DescribeInstances(_ context.Context, _ *ec2.DescribeInstancesInput, _ ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	var instances []ec2types.Instance
	for id, state := range f.states {
		instances = append(instances, ec2types.Instance{
			InstanceId: aws.String(id),
			State:      &ec2types.InstanceState{Name: state},
		})
	}
	return &ec2.DescribeInstancesOutput{Reservations: []ec2types.Reservation{{Instances: instances}}}, nil
}

func (f *fakeWorkerInstances) StartInstances(_ context.Context, params *ec2.StartInstancesInput, _ ...func(*ec2.Options)) (*ec2.StartInstancesOutput, error) {
	if f.startErr != nil {
		return nil, f.startErr
	}
	f.started = append(f.started, params.InstanceIds...)
	return &ec2.StartInstancesOutput{}, nil
}

type fakeQueueAttributes struct {
	visible    string
	notVisible string
}

func (f fakeQueueAttributes) GetQueueAttributes(_ context.Context, _ *sqs.GetQueueAttributesInput, _ ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error) {
	return &sqs.GetQueueAttributesOutput{Attributes: map[string]string{
		"ApproximateNumberOfMessages":           f.visible,
		"ApproximateNumberOfMessagesNotVisible": f.notVisible,
	}}, nil
}

type fakeDispatcher struct{ err error }

func (f fakeDispatcher) Dispatch(context.Context, repository.ExecutionJob) error { return f.err }

func newWakerForTest(instances *fakeWorkerInstances, queue fakeQueueAttributes) *WorkerWaker {
	return &WorkerWaker{
		instances:    instances,
		queue:        queue,
		queueURL:     "queue-url",
		instanceName: "tag-judge-dev-worker",
		logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestWorkerWakerWakeStartsStoppedWorker(t *testing.T) {
	instances := &fakeWorkerInstances{states: map[string]ec2types.InstanceStateName{"i-1": ec2types.InstanceStateNameStopped}}

	if err := newWakerForTest(instances, fakeQueueAttributes{}).Wake(context.Background()); err != nil {
		t.Fatalf("Wake returned error: %v", err)
	}
	if len(instances.started) != 1 || instances.started[0] != "i-1" {
		t.Fatalf("started = %v, want [i-1]", instances.started)
	}
}

func TestWorkerWakerWakeLeavesActiveWorker(t *testing.T) {
	for _, state := range []ec2types.InstanceStateName{
		ec2types.InstanceStateNameRunning,
		ec2types.InstanceStateNamePending,
		ec2types.InstanceStateNameStopping,
	} {
		instances := &fakeWorkerInstances{states: map[string]ec2types.InstanceStateName{"i-1": state}}

		if err := newWakerForTest(instances, fakeQueueAttributes{}).Wake(context.Background()); err != nil {
			t.Fatalf("Wake(%s) returned error: %v", state, err)
		}
		if len(instances.started) != 0 {
			t.Fatalf("Wake(%s) started %v, want nothing", state, instances.started)
		}
	}
}

func TestWorkerWakerReconcileWakesOnlyWhenJobsAreQueued(t *testing.T) {
	cases := []struct {
		name  string
		queue fakeQueueAttributes
		want  int
	}{
		{name: "empty", queue: fakeQueueAttributes{visible: "0", notVisible: "0"}, want: 0},
		{name: "visible", queue: fakeQueueAttributes{visible: "2", notVisible: "0"}, want: 1},
		{name: "in flight", queue: fakeQueueAttributes{visible: "0", notVisible: "1"}, want: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instances := &fakeWorkerInstances{states: map[string]ec2types.InstanceStateName{"i-1": ec2types.InstanceStateNameStopped}}

			if err := newWakerForTest(instances, tc.queue).Reconcile(context.Background()); err != nil {
				t.Fatalf("Reconcile returned error: %v", err)
			}
			if len(instances.started) != tc.want {
				t.Fatalf("started = %v, want %d instance(s)", instances.started, tc.want)
			}
		})
	}
}

func TestWakingDispatcherIgnoresWakeFailure(t *testing.T) {
	instances := &fakeWorkerInstances{
		states:   map[string]ec2types.InstanceStateName{"i-1": ec2types.InstanceStateNameStopped},
		startErr: errors.New("boom"),
	}
	waker := newWakerForTest(instances, fakeQueueAttributes{})
	dispatcher := NewWakingDispatcher(fakeDispatcher{}, waker, waker.logger)

	if err := dispatcher.Dispatch(context.Background(), newProblemExecutionJobForTest(t)); err != nil {
		t.Fatalf("Dispatch returned error: %v", err)
	}
}

func TestWakingDispatcherSkipsWakeWhenDispatchFails(t *testing.T) {
	instances := &fakeWorkerInstances{states: map[string]ec2types.InstanceStateName{"i-1": ec2types.InstanceStateNameStopped}}
	waker := newWakerForTest(instances, fakeQueueAttributes{})
	dispatcher := NewWakingDispatcher(fakeDispatcher{err: errors.New("queue down")}, waker, waker.logger)

	if err := dispatcher.Dispatch(context.Background(), newProblemExecutionJobForTest(t)); err == nil {
		t.Fatal("Dispatch returned nil, want the queue error")
	}
	if len(instances.started) != 0 {
		t.Fatalf("started = %v, want nothing", instances.started)
	}
}
