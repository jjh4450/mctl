package aws

import (
	"context"
	"errors"
	"fmt"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
)

// ErrLoginNeeded means the profile has no usable credentials: it was never signed in, or its
// aws login session ran out. Running aws login for the profile fixes it.
var ErrLoginNeeded = errors.New("AWS login needed")

// LoginError is an ErrLoginNeeded with the reason the credentials could not be used.
type LoginError struct{ Cause error }

func (e *LoginError) Error() string        { return ErrLoginNeeded.Error() + ": " + e.Cause.Error() }
func (e *LoginError) Is(target error) bool { return target == ErrLoginNeeded }
func (e *LoginError) Unwrap() error        { return e.Cause }

const callTimeout = 30 * time.Second

// loadConfig resolves the profile's credentials the way the AWS CLI does. The SDK's default
// chain reads aws login sessions and refreshes their short-term credentials by itself; once
// the session is over, retrieving them fails and the user has to sign in again.
func loadConfig(ctx context.Context, profile string) (awssdk.Config, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithSharedConfigProfile(profile), config.WithRegion(Region()))
	if err != nil {
		return cfg, &LoginError{err}
	}
	if _, err := cfg.Credentials.Retrieve(ctx); err != nil {
		return cfg, &LoginError{err}
	}
	return cfg, nil
}

// CheckCredentials returns the account ID the profile is signed in to.
func CheckCredentials(profile string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	cfg, err := loadConfig(ctx, profile)
	if err != nil {
		return "", err
	}
	out, err := sts.NewFromConfig(cfg).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", apiError(err)
	}
	return awssdk.ToString(out.Account), nil
}

// FindServer looks the instance up by its Name tag. Terminated instances are left out.
func FindServer(profile string) (Server, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	cfg, err := loadConfig(ctx, profile)
	if err != nil {
		return Server{}, err
	}
	out, err := ec2.NewFromConfig(cfg).DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		Filters: []types.Filter{
			{Name: awssdk.String("tag:Name"), Values: []string{ServerName()}},
			{Name: awssdk.String("instance-state-name"), Values: []string{"pending", "running", "stopping", "stopped"}},
		},
	})
	if err != nil {
		return Server{}, apiError(err)
	}
	for _, r := range out.Reservations {
		for _, i := range r.Instances {
			return toServer(i), nil
		}
	}
	return Server{}, ErrNotDeployed
}

func toServer(i types.Instance) Server {
	s := Server{
		ID:        awssdk.ToString(i.InstanceId),
		IP:        awssdk.ToString(i.PublicIpAddress),
		Type:      string(i.InstanceType),
		Lifecycle: string(i.InstanceLifecycle),
	}
	if i.State != nil {
		s.State = string(i.State.Name)
	}
	for _, t := range i.Tags {
		if awssdk.ToString(t.Key) == "ConfigUrl" {
			s.ConfigURL = awssdk.ToString(t.Value)
		}
	}
	return s
}

// StartInstance powers the instance on. It returns once AWS accepts the request,
// not when the instance has reached the running state.
func StartInstance(profile, id string) error {
	return withEC2(profile, func(ctx context.Context, c *ec2.Client) error {
		_, err := c.StartInstances(ctx, &ec2.StartInstancesInput{InstanceIds: []string{id}})
		return err
	})
}

// StopInstance powers the instance off. The OS shuts down cleanly, which saves the world.
func StopInstance(profile, id string) error {
	return withEC2(profile, func(ctx context.Context, c *ec2.Client) error {
		_, err := c.StopInstances(ctx, &ec2.StopInstancesInput{InstanceIds: []string{id}})
		return err
	})
}

func withEC2(profile string, call func(context.Context, *ec2.Client) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	cfg, err := loadConfig(ctx, profile)
	if err != nil {
		return err
	}
	return apiError(call(ctx, ec2.NewFromConfig(cfg)))
}

// apiError shortens an AWS API error to its code and message, which is what the user needs.
// Other errors are returned as they are.
func apiError(err error) error {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		return fmt.Errorf("%s: %s", ae.ErrorCode(), ae.ErrorMessage())
	}
	return err
}
