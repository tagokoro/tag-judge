-- Links to the user's accounts on other services. Only the username is
-- stored; the API builds each URL, so no arbitrary URL (such as javascript:)
-- is ever accepted. NULL means not set. The domain validates first; these
-- checks are the last line of defense.
ALTER TABLE user_profiles
    ADD COLUMN atcoder_username text,
    ADD COLUMN x_username text,
    ADD COLUMN github_username text,
    ADD CONSTRAINT user_profiles_atcoder_username_check CHECK (atcoder_username ~ '^[A-Za-z0-9_]{3,16}$'),
    ADD CONSTRAINT user_profiles_x_username_check CHECK (x_username ~ '^[A-Za-z0-9_]{1,15}$'),
    ADD CONSTRAINT user_profiles_github_username_check CHECK (github_username ~ '^[A-Za-z0-9](?:-?[A-Za-z0-9]){0,38}$');
