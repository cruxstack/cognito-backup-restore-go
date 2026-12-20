# cognito-backup-restore-go

A command-line tool, `cbr`, that backs up the users of an Amazon Cognito user
pool to a JSON file and restores them into a pool.

## Features

- Back up every user in a user pool, with their attributes, to one JSON file
- Restore users from a backup into the same pool or another one
- List the user pools in an account to find a pool ID
- Split a large backup into shards that run in parallel with no coordination
- Uses the standard AWS credential chain: environment, profiles, SSO or a role
- Prebuilt binaries for Linux, macOS and Windows

## How it works

`backup` pages through `ListUsers` and writes each user record (username,
attributes, status and dates) to a JSON array. `restore` reads that array
and calls `AdminCreateUser` with each user's username and attributes, minus
the ones Cognito sets itself (`sub`, `identities`). A user that can't be
created, such as one that already exists, is logged, and the command exits
non-zero after trying the rest. In pools that use email or phone as the
username, where `ListUsers` returns the `sub` instead, the user's email, or
else phone number, becomes the username. Federated users are skipped: Cognito
adds them back when they next sign in through their provider.

Only usernames and attributes are restored. Passwords, which Cognito doesn't
export, statuses, groups and MFA settings aren't. Cognito gives restored users
a new `sub` and a temporary password, and sends no invitation message: set
their passwords or resend invitations afterward.

With `--shard i/n`, `backup` fetches only the users whose `sub` starts with
the hex prefixes assigned to shard `i`, so `n` runners can each back up part
of a pool. Each shard writes its own file, with the shard index added to the
name: `backup.json` becomes `backup-2.json`. A shard with no users writes
`[]`.

## Usage

Download the binary for your platform from the
[latest release](https://github.com/cruxstack/cognito-backup-restore-go/releases/latest),
for example with the GitHub CLI:

```sh
gh release download -R cruxstack/cognito-backup-restore-go -p '*_linux_amd64' -O cbr
chmod +x cbr
```

Or build it from source with `go build -o cbr .`. It needs AWS credentials
and a region, from the environment or a profile.

```sh
# list user pools
cbr list

# back up a pool
cbr backup --pool-id us-east-1_EXAMPLE --out backup.json

# back up in 3 parallel jobs: backup-1.json, backup-2.json and backup-3.json
cbr backup --pool-id us-east-1_EXAMPLE --shard 1/3 --out backup.json
cbr backup --pool-id us-east-1_EXAMPLE --shard 2/3 --out backup.json
cbr backup --pool-id us-east-1_EXAMPLE --shard 3/3 --out backup.json

# restore a backup, one file per shard
cbr restore --pool-id us-east-1_EXAMPLE --in backup.json
```

## Configuration

`backup` flags:

| Flag              | Description                           | Default       |
| ----------------- | ------------------------------------- | ------------- |
| `--pool-id`, `-p` | User pool ID.                         | required      |
| `--out`, `-o`     | Output file.                          | `backup.json` |
| `--shard`         | Shard index and total, such as `1/3`. | unset         |

`restore` flags:

| Flag              | Description   | Default       |
| ----------------- | ------------- | ------------- |
| `--pool-id`, `-p` | User pool ID. | required      |
| `--in`, `-i`      | Backup file.  | `backup.json` |

`list` takes no flags. AWS settings come from the usual variables, such as
`AWS_PROFILE` and `AWS_REGION`.

## Permissions

| Command   | IAM action                    |
| --------- | ----------------------------- |
| `list`    | `cognito-idp:ListUserPools`   |
| `backup`  | `cognito-idp:ListUsers`       |
| `restore` | `cognito-idp:AdminCreateUser` |

## Development

You need Go (the version in `go.mod`).

```sh
go build -o cbr .            # local build
./build/build.sh v1.0.0      # release binaries for every platform, in dist/
go vet ./... && gofmt -l .   # checks CI runs
```

Pull request titles follow
[Conventional Commits](https://www.conventionalcommits.org/). Each merge to
`main` is tagged and released with binaries for every platform.

## License

Apache-2.0. See [LICENSE](LICENSE).
