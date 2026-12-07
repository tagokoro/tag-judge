"use client";

import { redirect } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { useAuth } from "@/components/AuthProvider";
import { LoginRequired } from "@/components/LoginRequired";
import { useAsyncAction } from "@/components/useAsyncAction";
import { useMe } from "@/components/useMe";
import { Avatar, Button, Card, ErrorNote, Field, LoadState } from "@/components/ui";
import { isApiRequestError } from "@/lib/api";
import { SIGNUP_PATH } from "@/lib/routes";

const AVATAR_TYPES = ["image/png", "image/jpeg", "image/webp"];
const AVATAR_MAX_BYTES = 1024 * 1024;
const AVATAR_RULE = "PNG・JPEG・WebP の画像で、1 MB までです。";

/** The profile settings for a registered user; anyone without a handle registers first. */
export default function ProfileSettingsPage() {
  const { actor } = useAuth();
  const me = useMe();

  if (me.data && !me.data.handle) {
    redirect(SIGNUP_PATH);
  }
  if (!actor) {
    return <LoginRequired title="プロフィール" />;
  }
  const handle = me.data?.handle;
  return (
    <div className="page">
      <h1>プロフィール</h1>
      {handle ? (
        <AvatarCard handle={handle} />
      ) : (
        <LoadState loading={me.loading} error={me.error} notFound="" />
      )}
    </div>
  );
}

/**
 * Upload or remove the profile picture. A chosen picture, or a removal, is a
 * draft shown in the preview until 「更新」 saves it. The server crops the
 * center to a square and stores it as a 256px PNG, so any shape is accepted.
 */
function AvatarCard({ handle }: { handle: string }) {
  const { actor, client, refresh } = useAuth();
  const { busy, error, setError, run } = useAsyncAction();
  const [draft, setDraft] = useState<AvatarDraft>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const avatarUrl = actor?.avatarUrl ?? null;
  const preview = draft === "remove" ? null : (draft?.preview ?? avatarUrl);

  // A preview's object URL lives until the draft is replaced or saved.
  useEffect(() => {
    if (draft === null || draft === "remove") {
      return;
    }
    return () => URL.revokeObjectURL(draft.preview);
  }, [draft]);

  const resetInput = () => {
    if (inputRef.current) {
      inputRef.current.value = "";
    }
  };

  const choose = (chosen: File | undefined) => {
    setError(null);
    if (!chosen) {
      return;
    }
    if (!AVATAR_TYPES.includes(chosen.type)) {
      setError(`この形式の画像は使えません。${AVATAR_RULE}`);
      resetInput();
      return;
    }
    if (chosen.size > AVATAR_MAX_BYTES) {
      setError(`画像が大きすぎます。${AVATAR_RULE}`);
      resetInput();
      return;
    }
    setDraft({ file: chosen, preview: URL.createObjectURL(chosen) });
  };

  const discard = () => {
    setError(null);
    setDraft(null);
    resetInput();
  };

  const remove = () => {
    setError(null);
    // Dropping a chosen picture when nothing is saved leaves nothing to remove.
    setDraft(avatarUrl ? "remove" : null);
    resetInput();
  };

  const save = (pending: Exclude<AvatarDraft, null>) =>
    run(async (signal) => {
      const api = client.withSignal(signal);
      try {
        if (pending === "remove") {
          await api.deleteAvatar();
        } else {
          await api.uploadAvatar(pending.file);
        }
      } catch (caught) {
        if (isApiRequestError(caught) && caught.code === "INVALID_AVATAR_IMAGE") {
          setError(`画像として読み込めませんでした。${AVATAR_RULE}`);
          return;
        }
        if (isApiRequestError(caught) && caught.code === "AVATAR_TOO_LARGE") {
          setError(`画像が大きすぎます。${AVATAR_RULE}（縦横 4096 ピクセルまで）`);
          return;
        }
        throw caught;
      }
      await refresh();
      setDraft(null);
      resetInput();
    });

  return (
    <Card title="プロフィール画像">
      <div className="avatar-settings">
        <Avatar name={handle} src={preview} large />
        <Field label="画像を選ぶ" hint={AVATAR_RULE}>
          <input
            ref={inputRef}
            type="file"
            accept={AVATAR_TYPES.join(",")}
            onChange={(event) => choose(event.target.files?.[0])}
            disabled={busy}
          />
        </Field>
      </div>
      <div className="row">
        <Button variant="primary" onClick={() => draft && save(draft)} disabled={busy || !draft}>
          更新
        </Button>
        {draft ? (
          <Button variant="ghost" onClick={discard} disabled={busy}>
            取り消す
          </Button>
        ) : null}
        {preview ? (
          <Button variant="danger" onClick={remove} disabled={busy}>
            画像を削除
          </Button>
        ) : null}
      </div>
      <ErrorNote error={error} />
    </Card>
  );
}

/** An unsaved change: a chosen picture with its preview, or removing the current one. */
type AvatarDraft = { file: File; preview: string } | "remove" | null;
