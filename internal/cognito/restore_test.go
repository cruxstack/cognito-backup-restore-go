package cognito

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

const testSub = "0f8c1a2b-0000-0000-0000-000000000000"

func attr(name, value string) types.AttributeType {
	return types.AttributeType{Name: aws.String(name), Value: aws.String(value)}
}

func user(username string, attrs ...types.AttributeType) types.UserType {
	u := types.UserType{Attributes: attrs, UserStatus: types.UserStatusTypeConfirmed}
	if username != "" {
		u.Username = aws.String(username)
	}
	return u
}

func TestWritableAttributes(t *testing.T) {
	in := []types.AttributeType{
		attr("sub", testSub),
		attr("email", "user@example.com"),
		attr("email_verified", "true"),
		attr("identities", `[{"providerName":"Google"}]`),
		attr("custom:tenant", "acme"),
		attr("cognito:user_status", "CONFIRMED"),
		{Value: aws.String("no name")},
	}
	want := []types.AttributeType{
		attr("email", "user@example.com"),
		attr("email_verified", "true"),
		attr("custom:tenant", "acme"),
	}
	if got := writableAttributes(in); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", names(got), names(want))
	}
}

func TestRestoreUsername(t *testing.T) {
	tests := []struct {
		name    string
		user    types.UserType
		want    string
		wantErr bool
	}{
		{name: "plain username", user: user("alice", attr("sub", testSub), attr("email", "alice@example.com")), want: "alice"},
		{name: "no sub", user: user("alice"), want: "alice"},
		{name: "sub username uses email", user: user(testSub, attr("sub", testSub), attr("email", "bob@example.com"), attr("phone_number", "+15555550100")), want: "bob@example.com"},
		{name: "sub username uses phone", user: user(testSub, attr("sub", testSub), attr("phone_number", "+15555550100")), want: "+15555550100"},
		{name: "sub username without email or phone", user: user(testSub, attr("sub", testSub)), wantErr: true},
		{name: "no username", user: user("", attr("sub", testSub)), wantErr: true},
	}
	for _, tt := range tests {
		got, err := restoreUsername(tt.user)
		if tt.wantErr {
			if err == nil {
				t.Errorf("%s: want error, got %q", tt.name, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("%s: got %q, %v; want %q", tt.name, got, err, tt.want)
		}
	}
}

func TestCreateUserInput(t *testing.T) {
	in, err := createUserInput("us-east-1_EXAMPLE", user("alice", attr("sub", testSub), attr("email", "alice@example.com")))
	if err != nil {
		t.Fatal(err)
	}

	if in.MessageAction != types.MessageActionTypeSuppress {
		t.Errorf("MessageAction = %q, want SUPPRESS", in.MessageAction)
	}
	if aws.ToString(in.UserPoolId) != "us-east-1_EXAMPLE" || aws.ToString(in.Username) != "alice" {
		t.Errorf("pool, username = %q, %q", aws.ToString(in.UserPoolId), aws.ToString(in.Username))
	}
	if got := names(in.UserAttributes); !reflect.DeepEqual(got, []string{"email"}) {
		t.Errorf("attributes = %v, want [email]", got)
	}
}

type fakeCreator struct {
	created []string
	fail    map[string]bool
}

func (f *fakeCreator) AdminCreateUser(_ context.Context, in *cognitoidentityprovider.AdminCreateUserInput, _ ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminCreateUserOutput, error) {
	name := aws.ToString(in.Username)
	if f.fail[name] {
		return nil, errors.New("username exists")
	}
	f.created = append(f.created, name)
	return &cognitoidentityprovider.AdminCreateUserOutput{}, nil
}

func TestRestoreUsers(t *testing.T) {
	federated := user("google_123", attr("sub", testSub))
	federated.UserStatus = types.UserStatusTypeExternalProvider

	users := []types.UserType{
		user("alice", attr("sub", "1"), attr("email", "alice@example.com")),
		user(testSub, attr("sub", testSub), attr("email", "bob@example.com")),
		federated,
		user(""),
		user("carol", attr("sub", "2")),
		user(testSub, attr("sub", testSub)),
	}
	client := &fakeCreator{fail: map[string]bool{"carol": true}}

	err := restoreUsers(context.Background(), client, "us-east-1_EXAMPLE", users)
	if err == nil || !strings.Contains(err.Error(), "failed to restore 3 user(s)") {
		t.Errorf("err = %v, want 3 failures", err)
	}
	if want := []string{"alice", "bob@example.com"}; !reflect.DeepEqual(client.created, want) {
		t.Errorf("created %v, want %v", client.created, want)
	}
}

func TestRestoreUsersSkipsFederated(t *testing.T) {
	federated := user("google_123")
	federated.UserStatus = types.UserStatusTypeExternalProvider

	client := &fakeCreator{}
	if err := restoreUsers(context.Background(), client, "us-east-1_EXAMPLE", []types.UserType{federated, user("alice")}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"alice"}; !reflect.DeepEqual(client.created, want) {
		t.Errorf("created %v, want %v", client.created, want)
	}
}

func names(attrs []types.AttributeType) []string {
	var out []string
	for _, a := range attrs {
		out = append(out, aws.ToString(a.Name))
	}
	return out
}
