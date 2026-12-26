import * as m from "@compozy/i18n/messages/web_routes";
import { useLocale } from "@compozy/i18n/react";
import { Input } from "@compozy/ui";
import type { Dispatch, SetStateAction } from "react";
import { SettingRow, SettingsGroup, type SettingsGeneralSection } from "@/systems/settings";

type GeneralConfig = SettingsGeneralSection["config"];
type SpeechConfig = NonNullable<GeneralConfig["speech"]>;
const DEFAULT_SPEECH: SpeechConfig = { endpoint: "", model: "", voice: "", timeout: "30s" };

export function SpeechEndpointSection({
  draft,
  setDraft,
  disabled = false,
}: {
  draft: GeneralConfig;
  setDraft: Dispatch<SetStateAction<GeneralConfig | null>>;
  disabled?: boolean;
}) {
  const locale = useLocale();
  const speech = draft.speech ?? DEFAULT_SPEECH;
  const update = (key: keyof SpeechConfig, value: string) =>
    setDraft(previous => {
      const current = previous ?? draft;
      return { ...current, speech: { ...(current.speech ?? DEFAULT_SPEECH), [key]: value } };
    });
  const rows = [
    {
      key: "endpoint",
      label: m.web_routes_speech_endpoint_url({}, { locale }),
      placeholder: "http://127.0.0.1:8080/v1/audio/speech",
    },
    { key: "model", label: m.web_routes_model({}, { locale }), placeholder: "tts-1" },
    {
      key: "voice",
      label: m.web_routes_speech_endpoint_voice({}, { locale }),
      placeholder: "alloy",
    },
    {
      key: "timeout",
      label: m.web_routes_speech_endpoint_timeout({}, { locale }),
      placeholder: "30s",
    },
  ] as const;
  return (
    <SettingsGroup
      className="@container/speech"
      title={m.web_routes_speech_endpoint_title({}, { locale })}
      description={m.web_routes_speech_endpoint_description({}, { locale })}
      data-testid="settings-page-general-speech"
    >
      {rows.map(({ key, label, placeholder }) => (
        <SettingRow
          key={key}
          label={label}
          className={
            key === "endpoint"
              ? "@max-xl/speech:flex-col @max-xl/speech:items-stretch [&>div:last-child]:max-w-full"
              : undefined
          }
          control={
            <Input
              aria-label={label}
              className={
                key === "endpoint"
                  ? "w-80 max-w-full font-mono @max-xl/speech:w-full"
                  : "w-52 font-mono"
              }
              disabled={disabled}
              placeholder={placeholder}
              data-testid={`settings-page-general-speech-${key}-input`}
              value={speech[key]}
              onChange={event => update(key, event.target.value)}
            />
          }
        />
      ))}
    </SettingsGroup>
  );
}
