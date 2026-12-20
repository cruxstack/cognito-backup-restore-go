package cognito

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

func TestParseShard(t *testing.T) {
	tests := []struct {
		in           string
		index, total int
		wantErr      bool
	}{
		{in: "1/3", index: 1, total: 3},
		{in: "17/17", index: 17, total: 17},
		{in: "1/1000", index: 1, total: 1000},
		{in: "0/3", wantErr: true},
		{in: "4/3", wantErr: true},
		{in: "1/0", wantErr: true},
		{in: "1/4294967297", wantErr: true},
		{in: "1", wantErr: true},
		{in: "a/3", wantErr: true},
	}
	for _, tt := range tests {
		index, total, err := parseShard(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseShard(%q): want error, got %d/%d", tt.in, index, total)
			}
			continue
		}
		if err != nil || index != tt.index || total != tt.total {
			t.Errorf("parseShard(%q) = %d, %d, %v; want %d, %d", tt.in, index, total, err, tt.index, tt.total)
		}
	}
}

func TestGetHexPrefixesForShard(t *testing.T) {
	got := getHexPrefixesForShard(1, 3)
	want := []string{"0", "3", "6", "9", "c", "f"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("shard 1/3 = %v, want %v", got, want)
	}

	for _, tc := range []struct{ total, width int }{
		{1, 1}, {3, 1}, {16, 1}, {17, 2}, {100, 2}, {256, 2}, {257, 3}, {4097, 4},
	} {
		seen := map[string]int{}
		for i := 1; i <= tc.total; i++ {
			prefixes := getHexPrefixesForShard(i, tc.total)
			if len(prefixes) == 0 {
				t.Fatalf("shard %d/%d has no prefixes", i, tc.total)
			}
			for _, p := range prefixes {
				if len(p) != tc.width {
					t.Fatalf("shard %d/%d prefix %q: want width %d", i, tc.total, p, tc.width)
				}
				if prev, ok := seen[p]; ok {
					t.Fatalf("prefix %q in shards %d and %d of %d", p, prev, i, tc.total)
				}
				seen[p] = i
			}
		}
		if want := 1 << (4 * tc.width); len(seen) != want {
			t.Errorf("%d shards cover %d prefixes, want %d", tc.total, len(seen), want)
		}
	}
}

func TestWriteUsersEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := writeUsers(path, nil); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[]" {
		t.Errorf("got %q, want []", data)
	}

	var users []types.UserType
	if err := json.Unmarshal(data, &users); err != nil || len(users) != 0 {
		t.Errorf("unmarshal = %v, %v; want no users", users, err)
	}
}
