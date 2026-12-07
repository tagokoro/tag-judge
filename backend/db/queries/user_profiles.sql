-- Every profile query returns the same columns, so their generated rows
-- convert to one another.

-- name: CreateUserProfile :one
INSERT INTO user_profiles (user_id, handle)
VALUES (((sqlc.arg(user_id)::text)::uuid), sqlc.arg(handle))
RETURNING user_id::text AS user_id, handle, avatar_id, atcoder_username, x_username, github_username, created_at, updated_at;

-- name: GetUserProfileByUserID :one
SELECT user_id::text AS user_id, handle, avatar_id, atcoder_username, x_username, github_username, created_at, updated_at
FROM user_profiles
WHERE user_id = ((sqlc.arg(user_id)::text)::uuid);

-- name: GetUserProfileByHandle :one
SELECT user_id::text AS user_id, handle, avatar_id, atcoder_username, x_username, github_username, created_at, updated_at
FROM user_profiles
WHERE handle = sqlc.arg(handle);

-- name: SetUserProfileAvatar :one
UPDATE user_profiles
SET avatar_id = sqlc.narg(avatar_id), updated_at = now()
WHERE user_id = ((sqlc.arg(user_id)::text)::uuid)
RETURNING user_id::text AS user_id, handle, avatar_id, atcoder_username, x_username, github_username, created_at, updated_at;

-- Each set_* flag says whether to change that link; a changed link takes the
-- given value, where NULL removes it. Links left out keep their value.
-- name: UpdateUserProfileLinks :one
UPDATE user_profiles
SET atcoder_username = CASE WHEN sqlc.arg(set_atcoder)::boolean THEN sqlc.narg(atcoder_username)::text ELSE atcoder_username END,
    x_username = CASE WHEN sqlc.arg(set_x)::boolean THEN sqlc.narg(x_username)::text ELSE x_username END,
    github_username = CASE WHEN sqlc.arg(set_github)::boolean THEN sqlc.narg(github_username)::text ELSE github_username END,
    updated_at = now()
WHERE user_id = ((sqlc.arg(user_id)::text)::uuid)
RETURNING user_id::text AS user_id, handle, avatar_id, atcoder_username, x_username, github_username, created_at, updated_at;
