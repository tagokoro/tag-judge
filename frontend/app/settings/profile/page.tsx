"use client";

import { redirect } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { useAuth } from "@/components/AuthProvider";
import { LoginRequired } from "@/components/LoginRequired";
import { useAsyncAction } from "@/components/useAsyncAction";
import { useMe } from "@/components/useMe";
import { useResource } from "@/components/useResource";
import { Avatar, Button, Card, ErrorNote, Field, LoadState } from "@/components/ui";
import { isApiRequestError } from "@/lib/api";
import { draftOf, linksPatch, serviceOfError, SERVICES, type LinkDraft } from "@/lib/profileLinks";
import { SIGNUP_PATH } from "@/lib/routes";
import type { ExternalService } from "@/lib/types";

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
      {handle ? <ProfileSettings handle={handle} /> : <LoadState loading={me.loading} error={me.error} notFound="" />}
    </div>
  );
}

/** Loads the saved profile; the form waits for it. */
function ProfileSettings({ handle }: { handle: string }) {
  const profile = useResource(`user:${handle}`, (api) => api.getUser(handle));
  if (!profile.data) {
    return <LoadState loading={profile.loading} error={profile.error} notFound="" />;
  }
  const { avatar_url, external_links } = profile.data;
  return (
    // Keyed by what is saved, so a save that comes back starts a clean form
    // showing what the server stored (links without a leading "@", say).
    <SettingsForm
      key={JSON.stringify([avatar_url, external_links])}
      handle={handle}
      savedAvatar={avatar_url}
      savedLinks={draftOf(external_links)}
      onSaved={profile.reload}
    />
  );
}

/**
 * The picture and the links, edited together. Choosing or removing a picture
 * and typing links are drafts until the one 「更新」 saves them all;
 * 「取り消す」 drops every draft. The server crops a picture's center to a
 * square and stores it as a 256px PNG, so any shape is accepted.
 */
function SettingsForm({
  handle,
  savedAvatar,
  savedLinks,
  onSaved,
}: {
  handle: string;
  savedAvatar: string | null;
  savedLinks: LinkDraft;
  onSaved: () => void;
}) {
  const { client, refresh } = useAuth();
  const { busy, error, setError, run } = useAsyncAction();
  const [avatar, setAvatar] = useState<AvatarDraft>(null);
  const [links, setLinks] = useState<LinkDraft>(savedLinks);
  const [invalid, setInvalid] = useState<ExternalService | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const preview = avatar === "remove" ? null : (avatar?.preview ?? savedAvatar);
  const patch = linksPatch(savedLinks, links);
  const changed = avatar !== null || Object.keys(patch).length > 0;

  // A preview's object URL lives until the draft is replaced or saved.
  useEffect(() => {
    if (avatar === null || avatar === "remove") {
      return;
    }
    return () => URL.revokeObjectURL(avatar.preview);
  }, [avatar]);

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
    setAvatar({ file: chosen, preview: URL.createObjectURL(chosen) });
  };

  const removeAvatar = () => {
    setError(null);
    // Dropping a chosen picture when nothing is saved leaves nothing to remove.
    setAvatar(savedAvatar ? "remove" : null);
    resetInput();
  };

  const discard = () => {
    setError(null);
    setInvalid(null);
    setAvatar(null);
    setLinks(savedLinks);
    resetInput();
  };

  // Links go first: a mistyped username is the likelier rejection, and it
  // stops the save before the picture changes.
  const save = () =>
    run(async (signal) => {
      const api = client.withSignal(signal);
      setInvalid(null);
      try {
        if (Object.keys(patch).length > 0) {
          await api.updateProfileLinks(patch);
        }
        if (avatar === "remove") {
          await api.deleteAvatar();
        } else if (avatar) {
          await api.uploadAvatar(avatar.file);
        }
      } catch (caught) {
        const code = isApiRequestError(caught) ? caught.code : "";
        const service = serviceOfError(code);
        if (service) {
          const info = SERVICES.find((item) => item.service === service);
          setInvalid(service);
          setError(`${info?.label} のユーザー名が正しくありません。${info?.rule}で入力してください。`);
          return;
        }
        if (code === "INVALID_AVATAR_IMAGE") {
          setError(`画像として読み込めませんでした。${AVATAR_RULE}`);
          return;
        }
        if (code === "AVATAR_TOO_LARGE") {
          setError(`画像が大きすぎます。${AVATAR_RULE}（縦横 4096 ピクセルまで）`);
          return;
        }
        throw caught;
      }
      // The header shows the picture, so the signed-in user reloads too.
      await refresh();
      onSaved();
    });

  return (
    <>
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
        {preview ? (
          <div className="row">
            <Button variant="danger" onClick={removeAvatar} disabled={busy}>
              画像を削除
            </Button>
          </div>
        ) : null}
      </Card>
      <Card title="外部リンク">
        <div className="link-fields">
          {SERVICES.map((info) => (
            <Field key={info.service} label={info.label} hint={info.rule}>
              <span className="prefixed-input">
                <span aria-hidden="true">{info.prefix}</span>
                <input
                  value={links[info.service]}
                  onChange={(event) => setLinks({ ...links, [info.service]: event.target.value })}
                  aria-invalid={invalid === info.service || undefined}
                  placeholder="ユーザー名"
                  spellCheck={false}
                  autoCapitalize="none"
                  autoComplete="off"
                  disabled={busy}
                />
              </span>
            </Field>
          ))}
        </div>
      </Card>
      <div className="row">
        <Button variant="primary" onClick={save} disabled={busy || !changed}>
          更新
        </Button>
        {changed ? (
          <Button variant="ghost" onClick={discard} disabled={busy}>
            取り消す
          </Button>
        ) : null}
      </div>
      <ErrorNote error={error} />
    </>
  );
}

/** An unsaved picture change: a chosen file with its preview, or removing the saved one. */
type AvatarDraft = { file: File; preview: string } | "remove" | null;
