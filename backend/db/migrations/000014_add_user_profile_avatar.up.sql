-- A profile picture is stored as avatars/{avatar_id}.png. Every upload gets a
-- new random id, so its URL changes with the picture and can be cached
-- forever. NULL means the user shows the first letter of their handle.
ALTER TABLE user_profiles
    ADD COLUMN avatar_id text,
    ADD CONSTRAINT user_profiles_avatar_id_check CHECK (avatar_id ~ '^[0-9a-f]{32}$');
