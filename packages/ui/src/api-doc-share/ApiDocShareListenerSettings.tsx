import { useEffect, useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import type {
  ApiDocShareResult,
  ApiDocShareServerSettings,
  ApiDocShareStateView,
} from "@zcode/services";
import { Button } from "@/components/ui/button.js";
import { Input } from "@/components/ui/input.js";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { toast } from "@/components/ui/toast.js";

interface ApiDocShareListenerSettingsProps {
  settings: ApiDocShareServerSettings;
  busy: boolean;
  onSave: (
    input: Partial<ApiDocShareServerSettings>,
  ) => Promise<ApiDocShareResult<ApiDocShareStateView>>;
}

/** 监听参数设置面板（host / port / token），展开状态由父级互斥面板控制，不再自带 details。 */
export function ApiDocShareListenerSettings({
  settings,
  busy,
  onSave,
}: ApiDocShareListenerSettingsProps) {
  const { intl } = useZCodeIntl();
  const t = (id: string) => intl.formatMessage({ id });
  const [host, setHost] = useState(settings.host === "127.0.0.1" ? "127.0.0.1" : "0.0.0.0");
  const [portText, setPortText] = useState(String(settings.port));
  const [token, setToken] = useState(settings.token);
  const [showToken, setShowToken] = useState(false);

  useEffect(() => {
    setHost(settings.host === "127.0.0.1" ? "127.0.0.1" : "0.0.0.0");
    setPortText(String(settings.port));
    setToken(settings.token);
  }, [settings.host, settings.port, settings.token]);

  const dirty =
    host !== settings.host ||
    portText.trim() !== String(settings.port) ||
    token.trim() !== settings.token;

  const handleSave = async () => {
    const port = /^\d+$/.test(portText.trim()) ? Number.parseInt(portText.trim(), 10) : NaN;
    if (!Number.isInteger(port) || port < 0 || port > 65535) {
      toast(t("settings.apiDocShare.server.invalidPort"));
      return;
    }
    const result = await onSave({ host, port, token: token.trim() });
    toast(result.ok ? t("settings.apiDocShare.server.saved") : result.message);
  };

  return (
    <div className="space-y-2.5 rounded-lg border border-border bg-background-alt/40 p-2.5 motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-150">
      <div className="grid grid-cols-2 gap-2">
        <div className="space-y-1">
          <span className="text-ui-xs text-foreground-subtle">
            {t("settings.apiDocShare.server.hostLabel")}
          </span>
          <Select value={host} onValueChange={setHost}>
            <SelectTrigger size="sm" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="0.0.0.0">{t("settings.apiDocShare.server.hostLan")}</SelectItem>
              <SelectItem value="127.0.0.1">
                {t("settings.apiDocShare.server.hostLocal")}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-1">
          <span className="text-ui-xs text-foreground-subtle">
            {t("settings.apiDocShare.server.portLabel")}
          </span>
          <Input
            value={portText}
            onChange={(e) => setPortText(e.target.value)}
            placeholder="7321"
            className="h-7 text-ui-xs"
          />
        </div>
      </div>
      <div className="space-y-1">
        <span className="text-ui-xs text-foreground-subtle">
          {t("settings.apiDocShare.server.tokenLabel")}
        </span>
        <div className="relative">
          <Input
            type={showToken ? "text" : "password"}
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder={t("settings.apiDocShare.server.tokenPlaceholder")}
            className="h-7 pr-8 text-ui-xs"
          />
          <button
            type="button"
            className="absolute right-2 top-1/2 -translate-y-1/2 text-foreground-subtle hover:text-foreground"
            onClick={() => setShowToken((v) => !v)}
            aria-label={showToken ? "hide token" : "show token"}
          >
            {showToken ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
          </button>
        </div>
      </div>
      <div className="flex items-center justify-between gap-2">
        <p className="text-ui-xs text-foreground-subtle">
          {t("workspace.apiDocShare.entry.restartHint")}
        </p>
        <Button
          size="sm"
          variant="outline"
          disabled={busy || !dirty}
          onClick={() => void handleSave()}
        >
          {t("settings.apiDocShare.server.save")}
        </Button>
      </div>
    </div>
  );
}
