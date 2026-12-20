package cognito

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

type userCreator interface {
	AdminCreateUser(context.Context, *cognitoidentityprovider.AdminCreateUserInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminCreateUserOutput, error)
}

func RestoreUsers(poolId, inPath string) error {
	if poolId == "" {
		return fmt.Errorf("pool id is required")
	}
	if inPath == "" {
		return fmt.Errorf("input path is required")
	}

	client, err := CreateClient()
	if err != nil {
		return fmt.Errorf("failed to create cognito client: %w", err)
	}

	data, err := os.ReadFile(inPath)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	var users []types.UserType
	if err := json.Unmarshal(data, &users); err != nil {
		return fmt.Errorf("failed to unmarshal users: %w", err)
	}

	slog.Info("starting restore", "pool_id", poolId, "user_count", len(users))

	return restoreUsers(context.Background(), client, poolId, users)
}

func restoreUsers(ctx context.Context, client userCreator, poolId string, users []types.UserType) error {
	var failedUsers []string
	restored, skipped := 0, 0
	for _, u := range users {
		username := aws.ToString(u.Username)
		if u.UserStatus == types.UserStatusTypeExternalProvider {
			slog.Info("skipping federated user", "username", username)
			skipped++
			continue
		}

		input, err := createUserInput(poolId, u)
		if err == nil {
			_, err = client.AdminCreateUser(ctx, input)
		}
		if err != nil {
			slog.Warn("failed to create user", "username", username, "error", err)
			failedUsers = append(failedUsers, username)
			continue
		}
		restored++
	}

	slog.Info("restore complete", "pool_id", poolId, "user_count", restored, "failed_count", len(failedUsers), "skipped_federated_count", skipped)

	if len(failedUsers) > 0 {
		return fmt.Errorf("failed to restore %d user(s): %v", len(failedUsers), failedUsers)
	}

	return nil
}

func createUserInput(poolId string, u types.UserType) (*cognitoidentityprovider.AdminCreateUserInput, error) {
	username, err := restoreUsername(u)
	if err != nil {
		return nil, err
	}

	return &cognitoidentityprovider.AdminCreateUserInput{
		UserPoolId:     &poolId,
		Username:       &username,
		UserAttributes: writableAttributes(u.Attributes),
		MessageAction:  types.MessageActionTypeSuppress,
	}, nil
}

// restoreUsername returns the username to create the user with. In pools that
// use email or phone as the username, ListUsers returns the sub instead, which
// AdminCreateUser rejects.
func restoreUsername(u types.UserType) (string, error) {
	username := aws.ToString(u.Username)
	if username == "" {
		return "", errors.New("user has no username")
	}

	attrs := map[string]string{}
	for _, a := range u.Attributes {
		attrs[aws.ToString(a.Name)] = aws.ToString(a.Value)
	}
	if username != attrs["sub"] {
		return username, nil
	}

	for _, name := range []string{"email", "phone_number"} {
		if v := attrs[name]; v != "" {
			return v, nil
		}
	}
	return "", errors.New("username is the sub and user has no email or phone_number")
}

// writableAttributes drops attributes Cognito sets itself and rejects on create.
func writableAttributes(attrs []types.AttributeType) []types.AttributeType {
	var out []types.AttributeType
	for _, a := range attrs {
		if a.Name == nil {
			continue
		}
		name := *a.Name
		if name == "sub" || name == "identities" || strings.HasPrefix(name, "cognito:") {
			continue
		}
		out = append(out, a)
	}
	return out
}
